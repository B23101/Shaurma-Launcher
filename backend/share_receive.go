// Поділитися збіркою / сервером (фаза J плану): повне копіювання друзям через P2P.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/p2p"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/share"
	"shaurma-launcher-backend/internal/social"
	"shaurma-launcher-backend/internal/sysinfo"
	"strconv"
	"strings"
	"time"
)

func parseShareCard(encoded string) (ShareCard, error) {
	encoded = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(encoded), shareCardPrefix))
	if len(encoded) == 0 || len(encoded) > 4096 {
		return ShareCard{}, errors.New("некоректна картка передачі")
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ShareCard{}, errors.New("некоректна картка передачі")
	}
	var c ShareCard
	if json.Unmarshal(raw, &c) != nil || c.V != 1 {
		return ShareCard{}, errors.New("картку створено новішою версією лаунчера — оновіть лаунчер")
	}
	c.Addr = strings.ToLower(strings.TrimSpace(c.Addr))
	if (c.Kind != share.KindBuild && c.Kind != share.KindServer) || !shareKeyRe.MatchString(c.Key) ||
		!shareKeyRe.MatchString(c.MID) || !shareKeyRe.MatchString(c.SID) || !shareAddrRe.MatchString(c.Addr) ||
		len(c.Name) == 0 || len(c.Name) > 200 || c.Bytes < 0 || c.Bytes > share.MaxTotalBytes ||
		c.Files < 0 || c.Files > share.MaxFiles {
		return ShareCard{}, errors.New("некоректна картка передачі")
	}
	return c, nil
}

func shareDomain(addr string) string {
	if strings.HasSuffix(addr, "."+p2p.PlaySuffix) {
		return addr
	}
	return addr + "." + p2p.PlaySuffix
}

func (a *App) emitShareIn(i *shareIn) {
	i.mu.Lock()
	v := i.view
	i.mu.Unlock()
	a.emit("share:in", v)
}

func shareInFinal(phase string) bool {
	return phase == "done" || phase == "declined" || phase == "cancelled" || phase == "error"
}

// setShareInPhase — зміна фази прийому.
func (a *App) setShareInPhase(in *shareIn, phase, errText, reason string, force bool) {
	in.mu.Lock()
	cur := in.view.Phase
	if !force && (cur == "declined" || cur == "cancelled" || cur == "done") {
		in.mu.Unlock()
		return
	}
	in.view.Phase, in.view.Error, in.view.Reason = phase, errText, reason
	in.view.UpdatedAt = nowMs()
	v := in.view
	in.mu.Unlock()
	a.emit("share:in", v)
	if shareInFinal(phase) || cur == "" || (phase == "installing" && cur != phase) {
		_ = a.shareHist().Put("in", v.ID, v)
	}
}

// ShareAccept — прийняти передачу з картки.
func (a *App) ShareAccept(encoded, fromAccountID, fromName string) (ShareInView, error) {
	card, err := parseShareCard(encoded)
	if err != nil {
		return ShareInView{}, err
	}
	if a.p2pDisabled() {
		return ShareInView{}, errP2PDisabled()
	}
	if tag := a.shareDeviceTag(); tag != "" && card.Dev == tag {
		return ShareInView{}, errShareSelf()
	}
	friends := shareFriendSet(a.socialService())
	nick, ok := friends[fromAccountID]
	if !ok {
		return ShareInView{}, errShareNotFriend
	}
	if nick != "" {
		fromName = nick
	}
	info, _ := share.ReadStage(a.shareStageDir(card.MID))
	var hist ShareInView
	if !(info.Complete && info.ManifestID == card.MID) && a.shareHist().Get("in", card.SID, &hist) && hist.Phase == "cancelled" &&
		(hist.Reason == share.ReasonCancelledSender || hist.Reason == share.ReasonTimeout) {
		return hist, errors.New("відправник скасував цю передачу — попросіть надіслати збірку ще раз (прийняте раніше не пропаде)")
	}
	shareMu.Lock()
	prev := shareIns[card.SID]
	if prev != nil {
		prev.mu.Lock()
		v := prev.view
		prev.mu.Unlock()
		if shareInActive(v.Phase) {
			shareMu.Unlock()
			return v, nil
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	in := &shareIn{cancel: cancel, card: card, stage: a.shareStageDir(card.MID), fromAcc: fromAccountID, done: make(chan struct{})}
	in.view = ShareInView{ID: card.SID, MID: card.MID, Kind: card.Kind, Name: card.Name, From: fromName, FromAccount: fromAccountID,
		Files: card.Files, Bytes: card.Bytes, CreatedAt: nowMs(), UpdatedAt: nowMs()}
	shareIns[card.SID] = in
	shareMu.Unlock()

	if prev != nil && prev.done != nil {
		select {
		case <-prev.done:
		case <-time.After(5 * time.Second):
		}
	}
	a.setShareInPhase(in, "connecting", "", "", true)

	_ = os.MkdirAll(in.stage, 0o755)
	if raw, e := json.Marshal(map[string]any{"card": encoded, "from": fromName, "fromAccount": fromAccountID}); e == nil {
		_ = os.WriteFile(filepath.Join(in.stage, "card.json"), raw, 0o644)
	}
	go func() {
		defer close(in.done)
		defer crashguard.Recover("shareAccept")
		defer func() {
			in.mu.Lock()
			p := in.view.Phase
			in.mu.Unlock()
			if shareInActive(p) {
				a.setShareInPhase(in, "error", "внутрішня помилка приймання", share.ReasonError, false)
			}
		}()
		a.runShareIn(ctx, in)
	}()
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.view, nil
}

const shareConnectTimeout = 45 * time.Second

// shareDialer готує підключення.
func (a *App) shareDialer(ctx context.Context, card ShareCard) (func(ctx context.Context) (net.Conn, error), error) {
	res := make(chan error, 1)
	go func() {
		defer crashguard.Recover("shareDialerPrep")
		if err := a.JoinTempInvite(card.Addr); err != nil {
			res <- errors.New("відправник уже закрив доступ або недоступний")
			return
		}
		res <- a.p2pAPI.EnsureP2PGuestService()
	}()
	select {
	case err := <-res:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(shareConnectTimeout):
		return nil, errors.New("відправник не відповідає — можливо, він закрив доступ")
	}
	domain := shareDomain(card.Addr)
	return func(ctx context.Context) (net.Conn, error) {
		return share.DialMC(ctx, shareGuestGateway, domain, 1)
	}, nil
}

// shareFreeSpace — вільне місце на диску теки (байти), -1 — невідомо.
func shareFreeSpace(dir string) int64 {
	mb := sysinfo.Collect(dir).FreeDiskMB
	if mb <= 0 {
		return -1
	}
	return mb << 20
}

// shareSenderOffline — присутність каже, що відправник офлайн (не «невідомо»).
func shareSenderOffline(accountID string) bool {
	svc := currentSocialService()
	if svc == nil || accountID == "" {
		return false
	}
	for _, f := range svc.Snapshot().Friends {
		if f.AccountID == accountID {
			return f.Presence.Status == social.StatusOffline
		}
	}
	return false
}

func shareReportsToSender(reason string) bool {
	switch reason {
	case share.ReasonDiskFull, share.ReasonIntegrity, share.ReasonChanged:
		return true
	}
	return false
}

func (a *App) runShareIn(ctx context.Context, in *shareIn) {
	fail := func(err error) {
		reason := share.ReasonOf(err)
		switch {
		case ctx.Err() != nil || errors.Is(err, context.Canceled):
			r := share.ReasonCancelledReceiver
			if shareQuittingNow() {
				r = share.ReasonInterrupted
			}
			a.setShareInPhase(in, "cancelled", "", r, false)
			return
		case errors.Is(err, context.DeadlineExceeded):
			reason = share.ReasonSenderOffline
		}
		a.setShareInPhase(in, "error", err.Error(), reason, false)
		if shareReportsToSender(reason) {
			a.shareSendControl(in.fromAcc, share.Control{SID: in.card.SID, Event: share.CtlFailed, Reason: reason, Name: in.card.Name},
				shareCtlHuman(share.CtlFailed, reason, in.card.Name))
		}
	}
	if m, done, err := share.RecoverInstall(in.stage, a.shareInstallRegistered); err != nil {
		fail(fmt.Errorf("не вдалося відновити перерване встановлення: %w", err))
		return
	} else if done {
		_ = safedel.RemoveAll(in.stage)
		in.mu.Lock()
		in.view.ResultID = a.shareResultIDFor(m)
		in.mu.Unlock()
		a.setShareInPhase(in, "done", "", "", false)
		return
	}
	if info, ok := share.ReadStage(in.stage); ok && info.Complete && info.ManifestID == in.card.MID {
		if m, err := share.LoadStageManifest(in.stage); err == nil && m.ID() == in.card.MID {
			a.finalizeShareIn(in, m)
			return
		}
	}
	dial, err := a.shareDialer(ctx, in.card)
	if err != nil {
		if ctx.Err() == nil {
			err = fmt.Errorf("%w: %v", share.ErrSenderOffline, err)
		}
		fail(err)
		return
	}
	var lastEmit time.Time
	from := in.fromAcc
	dl := share.NewDownloader(share.Options{
		Dial: dial, Key: in.card.Key, StageDir: in.stage, ExpectManifestID: in.card.MID,
		ExpectBytes: in.card.Bytes, ExpectFiles: in.card.Files,
		FreeSpace:  shareFreeSpace,
		SenderGone: func() bool { return shareSenderOffline(from) },
		OnProgress: func(p share.Progress) {
			in.mu.Lock()
			if shareInFinal(in.view.Phase) {
				in.mu.Unlock()
				return
			}
			in.view.Progress = p
			switch p.State {
			case share.ProgDownloading:
				in.view.Phase = "downloading"
			case share.ProgPaused:
				in.view.Phase = "paused"
			case share.ProgConnecting:
				in.view.Phase = "connecting"
			case share.ProgVerifying:
				in.view.Phase = "verifying"
			}
			in.view.UpdatedAt = nowMs()
			in.mu.Unlock()
			if time.Since(lastEmit) > 250*time.Millisecond || p.State == share.ProgDone {
				lastEmit = time.Now()
				a.emitShareIn(in)
			}
		},
	})
	in.mu.Lock()
	in.dl = dl
	in.mu.Unlock()

	mctx, mcancel := context.WithTimeout(ctx, shareConnectTimeout)
	_, merr := dl.Manifest(mctx)
	mcancel()
	if merr != nil {
		if errors.Is(merr, context.DeadlineExceeded) && ctx.Err() == nil {
			merr = fmt.Errorf("%w: відправник не відповідає — можливо, він закрив доступ", share.ErrSenderOffline)
		}
		fail(merr)
		return
	}

	if err := dl.Run(ctx); err != nil {
		fail(err)
		return
	}
	m, err := dl.Manifest(ctx)
	if err != nil {
		fail(err)
		return
	}
	a.finalizeShareIn(in, m)
}

func shareQuittingNow() bool {
	shareMu.Lock()
	defer shareMu.Unlock()
	return shareQuitting
}

// shareInstallRegistered — чи лаунчер уже знає збірку/сервер із маркера встановлення.
func (a *App) shareInstallRegistered(m share.InstallMarker) bool {
	if m.ResultID != "" {
		if _, ok := a.customPacks.Get(m.ResultID); ok {
			return true
		}
	}
	return a.shareServerIDByDir(m.Dst) != ""
}

func (a *App) shareServerIDByDir(dir string) string {
	if a.srvAPI == nil || dir == "" {
		return ""
	}
	list, err := a.srvAPI.ListServers()
	if err != nil {
		return ""
	}
	want := strings.ToLower(filepath.Clean(dir))
	for _, s := range list {
		if strings.ToLower(filepath.Clean(s.Dir)) == want {
			return s.ID
		}
	}
	return ""
}

func (a *App) shareResultIDFor(m share.InstallMarker) string {
	if m.ResultID != "" {
		return m.ResultID
	}
	return a.shareServerIDByDir(m.Dst)
}

// finalizeShareIn переносить прийняті файли на місце й реєструє збірку/сервер.
func (a *App) finalizeShareIn(in *shareIn, m *share.Manifest) {
	a.setShareInPhase(in, "installing", "", "", false)
	files := share.FilesDir(in.stage)
	var resultID string
	var err error
	switch m.Kind {
	case share.KindBuild:
		resultID, err = a.installSharedBuild(in, m, files)
	case share.KindServer:
		resultID, err = a.installSharedServer(in, m, files)
	default:
		err = errors.New("невідомий тип передачі")
	}
	if err != nil {
		a.setShareInPhase(in, "error", err.Error(), share.ReasonError, false)
		return
	}
	_ = safedel.RemoveAll(in.stage)
	in.mu.Lock()
	in.view.ResultID = resultID
	in.mu.Unlock()
	a.setShareInPhase(in, "done", "", "", false)
	if m.Kind == share.KindBuild {
		go func() {
			defer crashguard.Recover("warnUnknownAfterShare")
			a.warnUnknownAfterShare(resultID, in.view.From)
		}()
	}
}

func (a *App) installSharedBuild(in *shareIn, m *share.Manifest, files string) (string, error) {
	newID, newName := a.customPacks.UniqueIDAndName(m.Name)
	for i := 2; a.packIDExists(newID) || dirExists(a.packDir(newID, "")); i++ {
		newID = fmt.Sprintf("%s-%d", newID, i)
	}
	dst := filepath.Join(a.packDir(newID, ""), ".minecraft")
	marker := share.InstallMarker{Dst: dst, ResultID: newID}
	if err := share.BeginInstall(in.stage, marker); err != nil {
		return "", fmt.Errorf("не вдалося почати встановлення: %w", err)
	}
	if err := share.MoveTree(files, dst); err != nil {
		share.ClearInstall(in.stage)
		return "", fmt.Errorf("не вдалося встановити збірку: %w", err)
	}
	pack := custompack.Pack{
		ID: newID, Name: newName,
		MCVersion: m.Meta["mc"], Loader: m.Meta["loader"], LoaderVersion: m.Meta["loaderVersion"],
		Source: "manual", SharedFrom: in.view.From,
	}
	applySharedLook(&pack, m, dst)
	if mx, e := strconv.Atoi(m.Meta["maxRam"]); e == nil && mx > 0 {
		mn, _ := strconv.Atoi(m.Meta["minRam"])
		pack.UseCustomRAM, pack.MinRAMMB, pack.MaxRAMMB = true, mn, mx
	}
	if err := a.customPacks.Save(pack); err != nil {
		_ = share.MoveTree(dst, files)
		_ = safedel.RemoveAll(a.packDir(newID, ""))
		share.ClearInstall(in.stage)
		return "", fmt.Errorf("не вдалося зберегти збірку: %w", err)
	}
	_ = share.MarkInstalled(in.stage, marker)
	a.buildsReg.SetInstalled(newID, builds.KindCustom, "")
	a.emit("builds:changed", newID)
	return newID, nil
}

func (a *App) installSharedServer(in *shareIn, m *share.Manifest, files string) (string, error) {
	folder := servers.SanitizeServerFolder(m.Name)
	if folder == "" {
		folder = "server"
	}
	base := folder
	for i := 2; !a.srvAPI.CheckServerFolder(folder).Free || dirExists(filepath.Join(a.cfg.Dir(), "servers", folder)); i++ {
		folder = fmt.Sprintf("%s-%d", base, i)
	}
	dst := filepath.Join(a.cfg.Dir(), "servers", folder)
	_ = safedel.RemoveAll(filepath.Join(files, ".shaurma"))
	marker := share.InstallMarker{Dst: dst}
	if err := share.BeginInstall(in.stage, marker); err != nil {
		return "", fmt.Errorf("не вдалося почати встановлення: %w", err)
	}
	if err := share.MoveTree(files, dst); err != nil {
		share.ClearInstall(in.stage)
		return "", fmt.Errorf("не вдалося встановити сервер: %w", err)
	}
	ram, _ := strconv.Atoi(m.Meta["ram"])
	view, err := a.srvAPI.AddServerFromFolder(dst, m.Name, ram, false)
	if err != nil {
		_ = share.MoveTree(dst, files)
		share.ClearInstall(in.stage)
		return "", fmt.Errorf("не вдалося додати сервер: %w", err)
	}
	marker.ResultID = view.ID
	_ = share.MarkInstalled(in.stage, marker)
	a.emit("servers:changed", view.ID)
	return view.ID, nil
}

// sharedIconRel — шлях іконки збірки в маніфесті ("" — іконки немає).
func sharedIconRel(m *share.Manifest) string {
	prefix := share.SharedIconDir + "/icon"
	for _, f := range m.Files {
		if strings.HasPrefix(f.Path, prefix) && shareIconExts[strings.ToLower(filepath.Ext(f.Path))] && f.Size <= shareIconMaxBytes {
			return f.Path
		}
	}
	return ""
}

// applySharedLook ставить прийнятій збірці колір, пресет і файл іконки відправника.
func applySharedLook(pack *custompack.Pack, m *share.Manifest, gameDir string) {
	if c := m.Meta["color"]; shareColorRe.MatchString(c) {
		pack.Color = c
	}
	if ic := m.Meta["icon"]; shareIconRe.MatchString(ic) {
		pack.Icon = ic
	}
	if rel := sharedIconRel(m); rel != "" {
		name := "icon" + strings.ToLower(filepath.Ext(rel))
		if os.Rename(filepath.Join(gameDir, filepath.FromSlash(rel)), filepath.Join(filepath.Dir(gameDir), name)) == nil {
			pack.IconPath = name
		}
	}
	_ = safedel.RemoveAll(filepath.Join(gameDir, share.SharedIconDir))
}

func (a *App) getShareIn(sid string) *shareIn {
	shareMu.Lock()
	defer shareMu.Unlock()
	return shareIns[sid]
}

// SharePause / ShareResume — пауза одержувача.
func (a *App) shareDownloader(sid string) *share.Downloader {
	in := a.getShareIn(sid)
	if in == nil {
		return nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.dl
}

func (a *App) SharePause(sid string) error {
	dl := a.shareDownloader(sid)
	if dl == nil {
		return errors.New("передачу не знайдено")
	}
	dl.Pause()
	return nil
}

func (a *App) ShareResume(sid string) error {
	dl := a.shareDownloader(sid)
	if dl == nil {
		return errors.New("передачу не знайдено")
	}
	dl.Resume()
	return nil
}

// ShareCancelIn — зупинити прийом; прийняте лишається на диску (можна продовжити).
func (a *App) ShareCancelIn(sid string) error {
	in := a.getShareIn(sid)
	if in == nil {
		return nil
	}
	in.mu.Lock()
	p := in.view.Phase
	dl, from, name := in.dl, in.fromAcc, in.card.Name
	in.mu.Unlock()
	if !shareInActive(p) || p == "installing" {
		return nil
	}
	in.cancel()
	a.setShareInPhase(in, "cancelled", "", share.ReasonCancelledReceiver, true)
	go func() {
		defer crashguard.Recover("shareCancelReport")
		if dl != nil {
			dl.ReportCancelled(context.Background())
		}
	}()
	a.shareSendControl(from, share.Control{SID: sid, Event: share.CtlCancelled, Reason: share.ReasonCancelledReceiver, Name: name},
		shareCtlHuman(share.CtlCancelled, share.ReasonCancelledReceiver, name))
	return nil
}

// ShareDiscard — відмовитись остаточно й стерти прийняте.
func (a *App) ShareDiscard(sid, encoded, fromAccountID string) error {
	card, err := parseShareCard(encoded)
	if err != nil {
		return err
	}
	prev := a.getShareIn(card.SID)
	if prev != nil {
		prev.cancel()
		prev.mu.Lock()
		if prev.fromAcc != "" {
			fromAccountID = prev.fromAcc
		}
		prev.mu.Unlock()
	}
	go func() {
		defer crashguard.Recover("shareDecline")
		dctx, dcancel := context.WithTimeout(context.Background(), shareConnectTimeout)
		defer dcancel()
		dial, derr := a.shareDialer(dctx, card)
		if derr != nil {
			return
		}
		dl := share.NewDownloader(share.Options{Dial: dial, Key: card.Key, StageDir: a.shareStageDir(card.MID)})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = dl.Decline(ctx)
	}()
	if a.socialNickname(fromAccountID) != "" {
		a.shareSendControl(fromAccountID, share.Control{SID: card.SID, Event: share.CtlDeclined, Name: card.Name},
			shareCtlHuman(share.CtlDeclined, "", card.Name))
	}
	if prev != nil {
		a.setShareInPhase(prev, "declined", "", share.ReasonDeclined, true)
	} else {
		v := ShareInView{ID: card.SID, MID: card.MID, Kind: card.Kind, Name: card.Name, From: a.socialNickname(fromAccountID),
			FromAccount: fromAccountID, Files: card.Files, Bytes: card.Bytes, Phase: "declined", Reason: share.ReasonDeclined,
			CreatedAt: nowMs(), UpdatedAt: nowMs()}
		_ = a.shareHist().Put("in", v.ID, v)
		a.emit("share:in", v)
	}
	if prev != nil && prev.done != nil {
		select {
		case <-prev.done:
		case <-time.After(3 * time.Second):
		}
	}
	return safedel.RemoveAll(a.shareStageDir(card.MID))
}

// ListShareIn — активні прийоми цього сеансу + недавні підсумки (з історії).
func (a *App) ListShareIn() []ShareInView {
	a.shareBoot()
	shareMu.Lock()
	out := make([]ShareInView, 0, len(shareIns))
	live := map[string]bool{}
	for _, i := range shareIns {
		i.mu.Lock()
		out = append(out, i.view)
		live[i.view.ID] = true
		i.mu.Unlock()
	}
	shareMu.Unlock()
	for _, raw := range a.shareHist().List("in") {
		var v ShareInView
		if json.Unmarshal(raw, &v) == nil && v.ID != "" && !live[v.ID] {
			out = append(out, v)
		}
	}
	return out
}
