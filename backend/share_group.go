package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/share"
	"shaurma-launcher-backend/internal/social"
)

type groupWantEntry struct {
	sender string
	groups string
	exp    time.Time
}

// groupWant — мої виданні заявки «Отримати»: claimId → від кого очікую картку.
var groupWant = struct {
	mu    sync.Mutex
	want  map[string]groupWantEntry
	early map[string]social.GroupEvent
}{want: map[string]groupWantEntry{}, early: map[string]social.GroupEvent{}}

const groupWantTTL = 3 * time.Minute

type groupCardIn struct {
	ClaimID string `json:"claimId"`
	GroupID string `json:"groupId"`
	From    string `json:"from"`
	Card    string `json:"card"`
}

// shareGroupPost публікує в групі картку збірки (kind=build_offer).
func (a *App) shareGroupPost(o *shareOut, svc *social.Service) error {
	o.mu.Lock()
	gid, kind, name, sid := o.groupID, o.view.Kind, o.view.Name, o.view.ID
	files, total := o.view.Files, o.view.TotalBytes
	cardFn := o.cardFn
	o.mu.Unlock()
	if cardFn == nil {
		return errors.New("передача ще готується")
	}
	meta := cardFn("").Meta
	body, err := json.Marshal(map[string]any{"k": kind, "n": name, "f": files, "b": total, "sid": sid, "m": meta})
	if err != nil {
		return err
	}
	_, err = svc.GroupOp("send", map[string]any{
		"groupId": gid, "kind": "build_offer", "body": string(body), "clientMessageId": sid,
	})
	if err != nil {
		return errors.New("не вдалося надіслати картку в групу: " + err.Error())
	}
	return nil
}

// shareGroupOnSocial — події груп, що стосуються передач.
func (a *App) shareGroupOnSocial(event string, payload any) bool {
	switch event {
	case "group:share_claim":
		if c, ok := payload.(social.GroupShareClaim); ok {
			go func() {
				defer crashguard.Recover("shareGroupClaim")
				a.shareGroupClaim(c)
			}()
		}
		return false
	case "group:event":
		if ev, ok := payload.(social.GroupEvent); ok && ev.Type == "group_share_card_in" {
			go func() {
				defer crashguard.Recover("shareGroupCardIn")
				a.shareGroupCardIn(ev)
			}()
		}
	}
	return false
}

// shareGroupClaim — я відправник: учасник групи просить мою збірку.
func (a *App) shareGroupClaim(c social.GroupShareClaim) {
	svc := currentSocialService()
	if svc == nil {
		return
	}
	deny := func(reason string) { _ = svc.GroupShareDeny(c.ClaimID, reason) }

	shareMu.Lock()
	o := shareOuts[c.SID]
	shareMu.Unlock()
	if o == nil {
		deny("unavailable")
		return
	}
	o.mu.Lock()
	host, invID, cardFn, phase, gid := o.host, o.invID, o.cardFn, o.view.Phase, o.groupID
	o.mu.Unlock()
	if gid == "" || gid != c.GroupID || phase != "ready" || host == nil || cardFn == nil {
		deny("unavailable")
		return
	}
	nick, isFriend := shareFriendSet(svc)[c.From]
	if !isFriend {
		deny("declined")
		return
	}
	for _, rs := range host.Snapshot() {
		if share.IsFinalState(rs.State) {
			host.Forget(rs.ID)
		}
	}
	key, err := host.AddRecipient(c.From)
	if err != nil {
		if errors.Is(err, share.ErrTooManyRecipients) {
			deny("busy")
		} else {
			deny("unavailable")
		}
		return
	}
	undo := func() {
		host.Revoke(c.From)
		host.Forget(c.From)
	}
	if err := svc.TempInviteAddGuests(invID, []string{c.From}); err != nil {
		undo()
		deny("unavailable")
		return
	}
	o.mu.Lock()
	o.keys[c.From] = key
	if o.view.Names == nil {
		o.view.Names = map[string]string{}
	}
	o.view.Names[c.From] = nick
	o.mu.Unlock()

	raw, _ := json.Marshal(cardFn(key))
	if err := svc.GroupShareCard(c.ClaimID, base64.RawURLEncoding.EncodeToString(raw)); err != nil {
		undo()
		deny("unavailable")
		return
	}
	a.emit("tinvite:invited", c.From)
}

// GroupShareClaim — «Отримати збірку» з картки в групі.
func (a *App) GroupShareClaim(groupID string, messageID int64, senderID string) (string, error) {
	if !social.ValidGroupID(groupID) || messageID <= 0 || !social.ValidAccountID(senderID) {
		return "", social.ErrBadInput
	}
	if a.p2pDisabled() {
		return "", errP2PDisabled()
	}
	svc := a.socialService()
	if svc == nil {
		return "", social.ErrNotLoggedIn
	}
	if _, ok := shareFriendSet(svc)[senderID]; !ok {
		return "", errShareNotFriend
	}
	raw, err := svc.GroupOp("share_claim", map[string]any{"groupId": groupID, "messageId": messageID})
	if err != nil {
		return "", err
	}
	var r struct {
		ClaimID string `json:"claimId"`
	}
	if json.Unmarshal(raw, &r) != nil || r.ClaimID == "" {
		return "", errors.New("сервер не прийняв заявку")
	}
	groupWant.mu.Lock()
	groupSweepLocked()
	groupWant.want[r.ClaimID] = groupWantEntry{sender: senderID, groups: groupID, exp: time.Now().Add(groupWantTTL)}
	early, ok := groupWant.early[r.ClaimID]
	delete(groupWant.early, r.ClaimID)
	groupWant.mu.Unlock()
	if ok {
		go a.shareGroupCardIn(early)
	}
	return r.ClaimID, nil
}

func groupSweepLocked() {
	now := time.Now()
	for k, w := range groupWant.want {
		if now.After(w.exp) {
			delete(groupWant.want, k)
		}
	}
	for k := range groupWant.early {
		if len(groupWant.early) > 8 {
			delete(groupWant.early, k)
		}
	}
}

// shareGroupCardIn — мені прийшла картка з особистим ключем: приймаємо лише відповідь на мою заявку.
func (a *App) shareGroupCardIn(ev social.GroupEvent) {
	var c groupCardIn
	if json.Unmarshal(ev.Data, &c) != nil || c.ClaimID == "" || c.Card == "" {
		return
	}
	groupWant.mu.Lock()
	groupSweepLocked()
	w, ok := groupWant.want[c.ClaimID]
	if !ok {
		groupWant.early[c.ClaimID] = ev
		groupWant.mu.Unlock()
		return
	}
	delete(groupWant.want, c.ClaimID)
	groupWant.mu.Unlock()
	if c.From != w.sender || c.GroupID != w.groups {
		return
	}
	view, err := a.ShareAccept(c.Card, c.From, "")
	if err != nil {
		a.emit("group:share_error", map[string]string{"claimId": c.ClaimID, "error": err.Error()})
		return
	}
	a.emit("group:share_started", map[string]any{"claimId": c.ClaimID, "view": view})
}
