// Поділитися збіркою / сервером (фаза J плану): повне копіювання друзям через P2P.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/share"
	"shaurma-launcher-backend/internal/social"
	"sync"
	"time"
)

const (
	shareCardPrefix   = "shaurma-share:v1:"
	shareMaxLife      = 12 * time.Hour
	shareGuestGateway = "127.0.0.2:25565"
	shareStageMaxAge  = 30 * 24 * time.Hour
	shareRevokeGrace  = 3 * time.Second
)

var (
	shareKeyRe  = regexp.MustCompile(`^[a-f0-9]{32}$`)
	shareAddrRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{2,120}$`)
)

// ShareCard — те, що їде в чаті (і що фронтенд розбирає з повідомлення).
type ShareCard struct {
	V     int               `json:"v"`
	Kind  string            `json:"k"`
	Name  string            `json:"n"`
	Addr  string            `json:"a"`
	Key   string            `json:"key"`
	MID   string            `json:"mid"`
	SID   string            `json:"sid"`
	Files int               `json:"f"`
	Bytes int64             `json:"b"`
	Meta  map[string]string `json:"m,omitempty"`
	Dev   string            `json:"d,omitempty"`
}

// ShareOutView — стан передачі для відправника.
type ShareOutView struct {
	ID         string                 `json:"id"`
	Kind       string                 `json:"kind"`
	RefID      string                 `json:"refId"`
	Name       string                 `json:"name"`
	Phase      string                 `json:"phase"`
	Hashed     int                    `json:"hashed"`
	HashTotal  int                    `json:"hashTotal"`
	Files      int                    `json:"files"`
	TotalBytes int64                  `json:"totalBytes"`
	Skipped    []string               `json:"skipped,omitempty"`
	Recipients []share.RecipientState `json:"recipients"`
	Resolving  bool                   `json:"resolving,omitempty"`
	CDNFiles   int                    `json:"cdnFiles,omitempty"`
	CDNBytes   int64                  `json:"cdnBytes,omitempty"`
	Names      map[string]string      `json:"names,omitempty"`
	Error      string                 `json:"error,omitempty"`
	Reason     string                 `json:"reason,omitempty"`
	CreatedAt  int64                  `json:"createdAt"`
	UpdatedAt  int64                  `json:"updatedAt"`
}

// ShareInView — стан приймання для одержувача.
type ShareInView struct {
	ID          string         `json:"id"`
	MID         string         `json:"mid"`
	Kind        string         `json:"kind"`
	Name        string         `json:"name"`
	From        string         `json:"from"`
	FromAccount string         `json:"fromAccount,omitempty"`
	Files       int            `json:"files"`
	Bytes       int64          `json:"bytes"`
	Phase       string         `json:"phase"`
	Progress    share.Progress `json:"progress"`
	Error       string         `json:"error,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	ResultID    string         `json:"resultId,omitempty"`
	CreatedAt   int64          `json:"createdAt"`
	UpdatedAt   int64          `json:"updatedAt"`
}

// ShareStartRequest — запит «Поділитися».
type ShareStartRequest struct {
	Kind      string   `json:"kind"`
	RefID     string   `json:"refId"`
	FriendIDs []string `json:"friendIds"`
	Included  []string `json:"included"`
	Excluded  []string `json:"excluded"`
	GroupID   string   `json:"groupId,omitempty"`
}

type shareOut struct {
	mu          sync.Mutex
	view        ShareOutView
	host        *share.Host
	cancel      context.CancelFunc
	addr        string
	sub         string
	invID       string
	keys        map[string]string
	cardFn      func(key string) ShareCard
	closeReason string
	groupID     string
}

type shareIn struct {
	mu      sync.Mutex
	view    ShareInView
	dl      *share.Downloader
	cancel  context.CancelFunc
	card    ShareCard
	stage   string
	fromAcc string
	done    chan struct{}
}

var (
	shareMu   sync.Mutex
	shareOuts = map[string]*shareOut{}
	shareIns  = map[string]*shareIn{}

	shareHistMu   sync.Mutex
	shareHistInst *share.History
	shareBootOnce sync.Once
	shareQuitting bool
)

func (a *App) shareRoot() string { return filepath.Join(a.cfg.Dir(), "share") }

func (a *App) shareStageDir(mid string) string { return filepath.Join(a.shareRoot(), "in", mid) }

func (a *App) shareHist() *share.History {
	shareHistMu.Lock()
	defer shareHistMu.Unlock()
	if shareHistInst == nil {
		shareHistInst = share.NewHistory(filepath.Join(a.shareRoot(), "history.json"), 80)
	}
	return shareHistInst
}

func nowMs() int64 { return time.Now().UnixMilli() }

// shareDeviceTag — коротка анонімна мітка цього пристрою (sha256 від DeviceID, не сам ID).
func (a *App) shareDeviceTag() string {
	id, err := a.cfg.DeviceID()
	if err != nil || id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("shaurma-share-dev:" + id))
	return hex.EncodeToString(sum[:8])
}

// ShareDeviceTag — для UI: чи картка надіслана з цього самого пристрою.
func (a *App) ShareDeviceTag() string { return a.shareDeviceTag() }

func errShareSelf() error {
	return errors.New("це передача з цього самого лаунчера (інший акаунт на цьому ПК) — прийняти її тут не можна; увійдіть на іншому пристрої")
}

var errShareNotFriend = errors.New("передавати збірки можна лише друзям — додайте цю людину в друзі")

func newShareID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// shareFriendSet — accountId → нік поточних друзів (порожньо, якщо соцсистема не працює).
func shareFriendSet(svc *social.Service) map[string]string {
	out := map[string]string{}
	if svc == nil {
		return out
	}
	for _, f := range svc.Snapshot().Friends {
		out[f.AccountID] = cleanNotifyText(f.Nickname)
	}
	return out
}

// shareSendControl — службове повідомлення в чат (best-effort, у фоні).
func (a *App) shareSendControl(to string, c share.Control, human string) {
	if to == "" {
		return
	}
	go func() {
		defer crashguard.Recover("shareControl")
		for i := 0; i < 24; i++ {
			if svc := currentSocialService(); svc != nil {
				if _, err := svc.SendChatMessage(to, share.EncodeControl(c, human)); err == nil {
					return
				}
			}
			time.Sleep(5 * time.Second)
		}
	}()
}

// shareIsControlText — службове повідомлення передачі (тост «нове повідомлення» не потрібен).
func shareIsControlText(text string) bool {
	_, ok := share.ParseControl(text)
	return ok
}

// shareLockErr — помилка, якщо збірка/сервер зараз віддається друзям або синхронізується з хмарою.
func (a *App) shareLockErr(kind, refID string) error {
	if err := cloudLockErr(kind, refID); err != nil {
		return err
	}
	if err := variantJobErr(refID); err != nil {
		return err
	}
	shareMu.Lock()
	defer shareMu.Unlock()
	return shareLockErrLocked(kind, refID)
}

func shareLockErrLocked(kind, refID string) error {
	for _, o := range shareOuts {
		o.mu.Lock()
		hit := o.view.Kind == kind && o.view.RefID == refID && o.view.Phase != "closed" && o.view.Phase != "error"
		o.mu.Unlock()
		if hit {
			return errors.New("збірку зараз передають друзям — дочекайтесь завершення або закрийте передачу")
		}
	}
	return nil
}

func shareInActive(phase string) bool {
	switch phase {
	case "connecting", "verifying", "downloading", "paused", "installing":
		return true
	}
	return false
}

// shareBusy — чи є активні передачі (для попередження при закритті лаунчера).
func (a *App) shareBusy() bool {
	shareMu.Lock()
	defer shareMu.Unlock()
	for _, o := range shareOuts {
		o.mu.Lock()
		p := o.view.Phase
		o.mu.Unlock()
		if p == "preparing" || p == "ready" {
			return true
		}
	}
	for _, i := range shareIns {
		i.mu.Lock()
		p := i.view.Phase
		i.mu.Unlock()
		if shareInActive(p) {
			return true
		}
	}
	return false
}

// shareShutdown — при виході: зупиняємо передачі (журнал одержувача вже на диску).
func (a *App) shareShutdown() {
	shareMu.Lock()
	shareQuitting = true
	outs := make([]*shareOut, 0, len(shareOuts))
	for _, o := range shareOuts {
		outs = append(outs, o)
	}
	ins := make([]*shareIn, 0, len(shareIns))
	for _, i := range shareIns {
		ins = append(ins, i)
	}
	shareMu.Unlock()
	for _, o := range outs {
		o.mu.Lock()
		o.closeReason = share.ReasonSenderOffline
		o.mu.Unlock()
		o.cancel()
	}
	for _, i := range ins {
		i.cancel()
	}
}

func (o *shareOut) snapshot() ShareOutView {
	o.mu.Lock()
	defer o.mu.Unlock()
	v := o.view
	v.Recipients = append([]share.RecipientState{}, o.view.Recipients...)
	if o.view.Names != nil {
		v.Names = make(map[string]string, len(o.view.Names))
		for k, n := range o.view.Names {
			v.Names[k] = n
		}
	}
	return v
}

// shareOnSocial — хук на події соцсистеми: службові повідомлення передач.
func (a *App) shareOnSocial(event string, payload any) {
	if a.shareGroupOnSocial(event, payload) {
		return
	}
	if event != "chat:message" {
		return
	}
	ev, ok := payload.(social.ChatEvent)
	if !ok || ev.Mine || ev.DecryptFailed || ev.From == "" || (ev.BodyType != "" && ev.BodyType != "text") {
		return
	}
	c, ok := share.ParseControl(ev.Plaintext)
	if !ok {
		return
	}
	nick := a.socialNickname(ev.From)
	if nick == "" {
		return
	}
	go func() {
		defer crashguard.Recover("shareControlIn")
		a.applyShareControl(c, ev.From, nick)
	}()
}

func (a *App) applyShareControl(c share.Control, from, nick string) {
	shareMu.Lock()
	o := shareOuts[c.SID]
	shareMu.Unlock()
	if o != nil {
		o.mu.Lock()
		host := o.host
		o.mu.Unlock()
		if host != nil {
			host.ApplyControl(from, c.Event, c.Reason)
		}
		return
	}
	var hv ShareOutView
	if a.shareHist().Get("out", c.SID, &hv) {
		for i := range hv.Recipients {
			r := &hv.Recipients[i]
			if r.ID != from || share.IsFinalState(r.State) && r.State != share.StateRevoked && r.State != share.StateTimeout {
				continue
			}
			switch c.Event {
			case share.CtlDeclined:
				r.State, r.Reason = share.StateDeclined, share.ReasonDeclined
			case share.CtlCancelled:
				r.State, r.Reason = share.StateCancelled, share.ReasonCancelledReceiver
			case share.CtlFailed:
				r.State, r.Reason = share.StateFailed, share.CleanReason(c.Reason)
			}
			hv.UpdatedAt = nowMs()
			_ = a.shareHist().Put("out", hv.ID, hv)
			a.emit("share:out", hv)
		}
		return
	}
	if c.Event != share.CtlCancelled {
		return
	}
	reason := c.Reason
	if reason != share.ReasonTimeout && reason != share.ReasonSenderOffline {
		reason = share.ReasonCancelledSender
	}
	if in := a.getShareIn(c.SID); in != nil {
		in.mu.Lock()
		own := in.fromAcc == "" || in.fromAcc == from
		final := in.view.Phase == "done" || in.view.Phase == "declined"
		in.mu.Unlock()
		if !own || final {
			return
		}
		in.cancel()
		a.setShareInPhase(in, "cancelled", "", reason, true)
		return
	}
	var prev ShareInView
	if a.shareHist().Get("in", c.SID, &prev) && (prev.Phase == "done" || prev.Phase == "declined") {
		return
	}
	v := ShareInView{ID: c.SID, Name: c.Name, From: nick, FromAccount: from, Phase: "cancelled", Reason: reason,
		CreatedAt: nowMs(), UpdatedAt: nowMs()}
	if prev.ID != "" {
		v = prev
		v.Phase, v.Reason, v.UpdatedAt = "cancelled", reason, nowMs()
	}
	_ = a.shareHist().Put("in", v.ID, v)
	a.emit("share:in", v)
}
