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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/p2p"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/share"
	"shaurma-launcher-backend/internal/social"
)

// shareInclude — фільтр файлів для передачі: пропускає логи, крашдампи й службову теку лаунчера.
func shareInclude(kind string) func(rel string, isDir bool) bool {
	return func(rel string, isDir bool) bool {
		top := rel
		if i := strings.IndexByte(rel, '/'); i >= 0 {
			top = rel[:i]
		}
		switch strings.ToLower(top) {
		case "logs", "crash-reports", ".shaurma":
			return false
		}
		return true
	}
}

// shareCheckFriends — лише друзі, без повторів, не більше ліміту.
func shareCheckFriends(svc *social.Service, ids []string) ([]string, map[string]string, error) {
	friends := shareFriendSet(svc)
	seen := map[string]bool{}
	var out []string
	names := map[string]string{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		nick, ok := friends[id]
		if !ok {
			return nil, nil, errShareNotFriend
		}
		out = append(out, id)
		names[id] = nick
	}
	if len(out) == 0 || len(out) > share.MaxRecipients {
		return nil, nil, fmt.Errorf("оберіть від 1 до %d друзів", share.MaxRecipients)
	}
	return out, names, nil
}

// ShareStart — «Поділитися»: готує маніфест і відкриває доступ друзям.
func (a *App) ShareStart(req ShareStartRequest) (ShareOutView, error) {
	if a.p2pDisabled() {
		return ShareOutView{}, errP2PDisabled()
	}
	group := req.GroupID != ""
	if group && (len(req.FriendIDs) != 0 || !social.ValidGroupID(req.GroupID)) {
		return ShareOutView{}, errors.New("некоректна передача для групи")
	}
	if !group && (len(req.FriendIDs) == 0 || len(req.FriendIDs) > share.MaxRecipients) {
		return ShareOutView{}, fmt.Errorf("оберіть від 1 до %d друзів", share.MaxRecipients)
	}
	if err := a.shareLockErr(req.Kind, req.RefID); err != nil {
		return ShareOutView{}, err
	}
	accountID, _, err := a.p2pAccountCheck()
	if err != nil {
		return ShareOutView{}, err
	}
	svc := a.socialService()
	if svc == nil {
		return ShareOutView{}, social.ErrNotLoggedIn
	}
	var friendIDs []string
	var names map[string]string
	if !group {
		if friendIDs, names, err = shareCheckFriends(svc, req.FriendIDs); err != nil {
			return ShareOutView{}, err
		}
	}

	var root, name string
	var meta map[string]string
	var extra map[string]string
	var filter func(string, bool) bool
	switch req.Kind {
	case share.KindBuild:
		b, berr := a.resolveLaunchBuild(req.RefID)
		if berr != nil {
			return ShareOutView{}, berr
		}
		if b.IsShaurma {
			return ShareOutView{}, errors.New("офіційні збірки Shaurma передавати не можна — друг завантажить їх із каталогу")
		}
		root = a.packRootDir(req.RefID)
		if root == "" {
			return ShareOutView{}, errors.New("теку збірки не знайдено")
		}
		// Друг отримує готову плоску збірку: спершу дотягуємо успадковане.
		// Моди з джерел перечитуються, інакше друг отримав би старі. Файли запущеної збірки не змінюються.
		if !a.multiBusy(req.RefID) {
			if serr := a.syncSourceChain(req.RefID, map[string]bool{}, nil); serr != nil {
				return ShareOutView{}, serr
			}
		}
		if _, aerr := a.assembleVariant(req.RefID, nil); aerr != nil {
			return ShareOutView{}, aerr
		}
		name = b.Name
		meta = map[string]string{"mc": b.MCVersion, "loader": b.Loader, "loaderVersion": b.LoaderVersion}
		if b.UseCustomRAM {
			meta["minRam"], meta["maxRam"] = strconv.Itoa(b.MinRAMMB), strconv.Itoa(b.MaxRAMMB)
		}
		extra = a.shareBuildLook(req.RefID, meta)
		inc := shareInclude(req.Kind)
		pf := newSharePathFilter(req.Included, req.Excluded)
		filter = func(rel string, isDir bool) bool { return inc(rel, isDir) && (isDir || pf(rel)) }
	case share.KindServer:
		sv, serr := a.srvAPI.GetServer(req.RefID)
		if serr != nil {
			return ShareOutView{}, serr
		}
		if err := a.shareServerStoppedErr(req.RefID); err != nil {
			return ShareOutView{}, err
		}
		root, name = sv.Dir, sv.Name
		eula, _ := os.ReadFile(filepath.Join(root, "eula.txt"))
		if !strings.Contains(string(eula), "eula=true") {
			return ShareOutView{}, errors.New("у сервері не прийнято EULA (eula.txt) — друг не зможе його додати")
		}
		meta = map[string]string{"core": sv.Core, "mc": sv.MCVersion, "ram": strconv.Itoa(sv.RAMMB)}
		inc := shareInclude(req.Kind)
		pf := newSharePathFilter(req.Included, req.Excluded)
		required := shareServerRequired(root)
		filter = func(rel string, isDir bool) bool {
			if !inc(rel, isDir) {
				return false
			}
			return isDir || shareRequiredHit(required, rel) || pf(rel)
		}
	default:
		return ShareOutView{}, errors.New("невідомий тип передачі")
	}

	ctx, cancel := context.WithCancel(context.Background())
	o := &shareOut{cancel: cancel, keys: map[string]string{}, groupID: req.GroupID}
	o.view = ShareOutView{ID: newShareID(), Kind: req.Kind, RefID: req.RefID, Name: name, Phase: "preparing",
		Names: names, CreatedAt: nowMs(), UpdatedAt: nowMs()}
	shareMu.Lock()
	if err := shareLockErrLocked(req.Kind, req.RefID); err != nil {
		shareMu.Unlock()
		cancel()
		return ShareOutView{}, err
	}
	shareOuts[o.view.ID] = o
	shareMu.Unlock()

	go func() {
		defer crashguard.Recover("shareStart")
		defer func() {
			o.mu.Lock()
			stuck := o.view.Phase == "preparing"
			o.mu.Unlock()
			if stuck && ctx.Err() == nil {
				o.mu.Lock()
				o.view.Phase, o.view.Error, o.view.Reason = "error", "внутрішня помилка підготовки передачі", share.ReasonError
				o.mu.Unlock()
				a.finishShareOut(o)
			}
		}()
		if err := a.runShareOut(ctx, o, svc, accountID, root, meta, extra, filter, friendIDs); err != nil {
			o.mu.Lock()
			if errors.Is(err, context.Canceled) {
				o.view.Phase = "closed"
				if o.closeReason == "" {
					o.closeReason = share.ReasonCancelledSender
				}
			} else {
				o.view.Phase, o.view.Error, o.view.Reason = "error", err.Error(), share.ReasonError
			}
			o.mu.Unlock()
			a.finishShareOut(o)
		}
	}()
	return o.snapshot(), nil
}

// ShareServerTree — дерево файлів сервера для вибору «що передати».
type ShareServerTree struct {
	Items    []export.ExportCandidate `json:"items"`
	Required []string                 `json:"required"`
}

func shareServerRequired(dir string) []string {
	var out []string
	add := func(rel string) {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			out = append(out, rel)
		}
	}
	add("eula.txt")
	add("server.properties")
	if res, err := servers.DetectCore(dir); err == nil {
		if j := res.ServerJar; j != "" && !strings.ContainsAny(j, "/\\") {
			add(j)
		}
		switch strings.ToLower(res.Core) {
		case "forge", "neoforge":
			add("libraries")
			add("user_jvm_args.txt")
		}
	}
	return out
}

func shareRequiredHit(required []string, rel string) bool {
	for _, r := range required {
		if rel == r || strings.HasPrefix(rel, r+"/") {
			return true
		}
	}
	return false
}

// shareServerShallow — теки, що показуються одним вузлом (без тисяч файлів усередині).
func shareServerShallow(dir string) func(rel string) bool {
	return func(rel string) bool {
		if strings.Contains(rel, "/") {
			return false
		}
		switch strings.ToLower(rel) {
		case "libraries", "versions", "cache", "backups", "bundler", ".fabric", ".quilt":
			return true
		}
		_, err := os.Stat(filepath.Join(dir, rel, "level.dat"))
		return err == nil
	}
}

// shareServerStoppedErr — сервер має бути зупинений.
func (a *App) shareServerStoppedErr(id string) error {
	switch a.srvAPI.ServerStatus(id).Status {
	case "", "stopped", "crashed", "error":
		return nil
	}
	return errors.New("зупиніть сервер перед передачею — під час роботи його файли змінюються")
}

// GetShareServerTree — що можна передати з сервера (усе, крім логів, вибрано; бекапи й кеш — ні).
func (a *App) GetShareServerTree(serverID string) (ShareServerTree, error) {
	sv, err := a.srvAPI.GetServer(serverID)
	if err != nil {
		return ShareServerTree{}, err
	}
	if err := a.shareServerStoppedErr(serverID); err != nil {
		return ShareServerTree{}, err
	}
	items, err := export.ScanCandidatesShallow(sv.Dir, shareServerShallow(sv.Dir))
	if err != nil {
		return ShareServerTree{}, err
	}
	required := shareServerRequired(sv.Dir)
	keep := items[:0]
	for _, c := range items {
		top := strings.ToLower(strings.SplitN(c.Path, "/", 2)[0])
		if top == ".shaurma" {
			continue
		}
		c.DefaultSelected = top != "backups" && top != "cache" || shareRequiredHit(required, c.Path)
		keep = append(keep, c)
	}
	return ShareServerTree{Items: keep, Required: required}, nil
}

// newSharePathFilter — той самий вибір «що копіювати», що в дублюванні збірки.
func newSharePathFilter(included, excluded []string) func(rel string) bool {
	if len(included) > 0 {
		pf := export.NewPathFilter(included, excluded)
		return pf.Includes
	}
	return func(rel string) bool {
		for _, ex := range excluded {
			ex = strings.Trim(strings.ReplaceAll(ex, "\\", "/"), "/")
			if ex != "" && (rel == ex || strings.HasPrefix(rel, ex+"/")) {
				return false
			}
		}
		return true
	}
}

func (a *App) runShareOut(ctx context.Context, o *shareOut, svc *social.Service, accountID, root string, meta, extra map[string]string, filter func(string, bool) bool, friends []string) error {
	var lastEmit time.Time
	var sha1Mu sync.Mutex
	sha1s := map[string]string{}
	m, skipped, err := share.BuildManifest(ctx, root, o.view.Kind, o.view.Name, meta, share.BuildOptions{
		Include:  filter,
		Extra:    extra,
		WantSHA1: shareWantSHA1,
		OnSHA1: func(rel, sum string) {
			sha1Mu.Lock()
			sha1s[rel] = sum
			sha1Mu.Unlock()
		},
		OnProgress: func(done, total int) {
			o.mu.Lock()
			o.view.Hashed, o.view.HashTotal = done, total
			o.mu.Unlock()
			if time.Since(lastEmit) > 200*time.Millisecond {
				lastEmit = time.Now()
				a.emitShareOut(o)
			}
		},
	})
	if err != nil {
		return err
	}
	if len(m.Files) == 0 {
		return errors.New("у вибраному немає жодного файлу")
	}
	o.mu.Lock()
	o.view.Resolving = true
	o.mu.Unlock()
	a.emitShareOut(o)
	cdnFiles, cdnBytes := a.shareResolveModrinth(ctx, m, sha1s)
	if err := ctx.Err(); err != nil {
		return err
	}
	o.mu.Lock()
	o.view.Resolving, o.view.CDNFiles, o.view.CDNBytes = false, cdnFiles, cdnBytes
	o.mu.Unlock()
	host, err := share.NewHost(root, m, func(rs share.RecipientState) {
		o.mu.Lock()
		replaced, changed := false, true
		for i := range o.view.Recipients {
			if o.view.Recipients[i].ID == rs.ID {
				prev := o.view.Recipients[i]
				changed = prev.State != rs.State || prev.Offline != rs.Offline
				o.view.Recipients[i], replaced = rs, true
			}
		}
		if !replaced {
			o.view.Recipients = append(o.view.Recipients, rs)
		}
		o.view.UpdatedAt = nowMs()
		o.mu.Unlock()
		a.emitShareOut(o)
		if changed {
			a.saveShareOut(o)
		}
	})
	if err != nil {
		return err
	}
	host.SetExtraFiles(extra)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := l.Addr().(*net.TCPAddr).Port
	go func() {
		defer crashguard.Recover("shareServe")
		_ = host.Serve(l, true)
	}()

	sub, addr, err := a.freeTempAddress(accountID)
	if err != nil {
		host.Close()
		return err
	}
	st, herr := a.StartP2PHost(strconv.Itoa(port), sub, 0)
	if herr != nil || !st.Active {
		_ = a.p2pAPI.ReleaseTempAddress(sub)
		host.Close()
		return fmt.Errorf("не вдалося відкрити P2P-доступ: %v %s", herr, st.Error)
	}
	if st.Subdomain != "" && st.Subdomain != sub {
		sub = st.Subdomain
		if st.Address != "" {
			addr = st.Address
		}
	}
	invID, err := svc.TempInviteCreate(social.TempInviteMeta{Address: addr, Port: port, Kind: "", Motd: o.view.Name})
	if err != nil {
		_ = a.p2pAPI.StopP2PHost(sub)
		_ = a.p2pAPI.ReleaseTempAddress(sub)
		host.Close()
		var ae *social.APIError
		if errors.As(err, &ae) && ae.Status == 429 {
			return errors.New("уже відкрито 3 тимчасові доступи (світи/передачі) — закрийте один")
		}
		return err
	}
	a.p2pAPI.SetHostGate(sub, &p2p.HostGate{InviteID: invID, Admit: svc.TempInviteAdmit})

	o.mu.Lock()
	o.host, o.addr, o.sub, o.invID = host, addr, sub, invID
	o.view.Files, o.view.TotalBytes, o.view.Skipped = len(m.Files), m.TotalBytes, skipped
	o.view.Phase = "ready"
	o.view.UpdatedAt = nowMs()
	kind, name, sid := o.view.Kind, o.view.Name, o.view.ID
	o.cardFn = func(key string) ShareCard {
		return ShareCard{V: 1, Kind: kind, Name: name, Addr: addr, Key: key, MID: m.ID(), SID: sid,
			Files: len(m.Files), Bytes: m.TotalBytes, Meta: shareCardMeta(meta), Dev: a.shareDeviceTag()}
	}
	o.mu.Unlock()
	a.emitShareOut(o)
	a.saveShareOut(o)

	if o.groupID != "" {
		if err := a.shareGroupPost(o, svc); err != nil {
			return err
		}
	} else if err := a.shareInvite(o, svc, friends); err != nil {
		o.mu.Lock()
		o.view.Error = "не всі повідомлення надіслано: " + err.Error()
		o.mu.Unlock()
		a.emitShareOut(o)
	}
	go func() {
		defer crashguard.Recover("shareWatch")
		a.watchShareOut(ctx, o, svc)
	}()
	return nil
}

// shareContentDirs — теки вмісту, файли з яких шукаємо на Modrinth і показуємо списком.
var shareContentDirs = map[string]bool{"mods": true, "resourcepacks": true, "shaderpacks": true, "plugins": true, "datapacks": true}

var (
	shareColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	shareIconRe  = regexp.MustCompile(`^ti-[a-z0-9-]{1,48}$`)
)

// shareIconMaxBytes — більші іконки не передаємо: збірка прийде з пресетом.
const shareIconMaxBytes = 4 << 20

var shareIconExts = map[string]bool{".png": true, ".gif": true, ".webp": true, ".jpg": true, ".jpeg": true}

// shareBuildLook дописує в meta колір і пресет іконки збірки та повертає її файл іконки.
func (a *App) shareBuildLook(packID string, meta map[string]string) map[string]string {
	cp, ok := a.customPacks.Get(packID)
	if !ok {
		return nil
	}
	if shareColorRe.MatchString(cp.Color) {
		meta["color"] = cp.Color
	}
	if shareIconRe.MatchString(cp.Icon) {
		meta["icon"] = cp.Icon
	}
	if cp.IconPath == "" {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(cp.IconPath))
	if !shareIconExts[ext] {
		return nil
	}
	abs := cp.IconPath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(a.packDir(packID, string(builds.KindCustom)), cp.IconPath)
	}
	if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() || st.Size() > shareIconMaxBytes {
		return nil
	}
	return map[string]string{share.SharedIconDir + "/icon" + ext: abs}
}

func shareTopDir(rel string) string {
	if i := strings.IndexByte(rel, '/'); i > 0 {
		return strings.ToLower(rel[:i])
	}
	return ""
}

func shareContentFile(rel string) bool {
	l := strings.ToLower(rel)
	return strings.HasSuffix(l, ".jar") || strings.HasSuffix(l, ".zip") || strings.HasSuffix(l, ".jar.disabled")
}

// shareWantSHA1 — для яких файлів рахувати sha1 (Modrinth шукає лише за sha1/sha512).
func shareWantSHA1(rel string) bool {
	return shareContentDirs[shareTopDir(rel)] && shareContentFile(rel) && !strings.HasSuffix(strings.ToLower(rel), ".disabled")
}

func (a *App) shareResolveModrinth(ctx context.Context, m *share.Manifest, sha1s map[string]string) (int, int64) {
	if a.modrinth == nil || len(sha1s) == 0 {
		return 0, 0
	}
	seen := map[string]bool{}
	var list []string
	for _, s := range sha1s {
		if !seen[s] {
			seen[s] = true
			list = append(list, s)
		}
	}
	type res struct {
		v   map[string]*api.FullVersion
		err error
	}
	ch := make(chan res, 1)
	go func() {
		defer crashguard.Recover("shareResolveModrinth")
		v, err := a.modrinth.GetVersionsByHashes(list)
		ch <- res{v, err}
	}()
	var found map[string]*api.FullVersion
	select {
	case r := <-ch:
		if r.err != nil {
			return 0, 0
		}
		found = r.v
	case <-ctx.Done():
		return 0, 0
	case <-time.After(25 * time.Second):
		return 0, 0
	}
	files, bytes := 0, int64(0)
	for i := range m.Files {
		fe := &m.Files[i]
		sum := sha1s[fe.Path]
		v := found[sum]
		if sum == "" || v == nil {
			continue
		}
		var url string
		for _, f := range v.Files {
			if (f.Sha1 != "" && strings.EqualFold(f.Sha1, sum)) || (f.Sha1 == "" && f.Primary) {
				url = f.URL
				break
			}
		}
		if url == "" && len(v.Files) == 1 {
			url = v.Files[0].URL
		}
		src := &share.FileSource{Modrinth: v.ProjectID, Version: v.ID, URL: url}
		fe.Src = src
		if !src.Valid() {
			fe.Src = nil
			continue
		}
		files++
		bytes += fe.Size
	}
	return files, bytes
}

func shareCardMeta(m map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"mc", "loader", "core", "color", "icon"} {
		if v := m[k]; v != "" && len(v) <= 32 {
			out[k] = v
		}
	}
	return out
}

// shareInvite видає ключі й шле картки.
func (a *App) shareInvite(o *shareOut, svc *social.Service, friends []string) error {
	o.mu.Lock()
	host, invID, cardFn, name := o.host, o.invID, o.cardFn, o.view.Name
	o.mu.Unlock()
	if host == nil || cardFn == nil {
		return errors.New("передача ще готується")
	}
	if err := svc.TempInviteAddGuests(invID, friends); err != nil {
		return err
	}
	var sendErr error
	for _, f := range friends {
		key, err := host.AddRecipient(f)
		if err != nil {
			return err
		}
		o.mu.Lock()
		o.keys[f] = key
		o.mu.Unlock()
		raw, _ := json.Marshal(cardFn(key))
		text := fmt.Sprintf("📦 «%s» — збірка/сервер для вас. Відкрийте цей чат у лаунчері Shaurma (оновленому), щоб прийняти.\n%s%s",
			name, shareCardPrefix, base64.RawURLEncoding.EncodeToString(raw))
		if _, err := svc.SendChatMessage(f, text); err != nil {
			sendErr = err
			host.Revoke(f)
		} else {
			a.emit("tinvite:invited", f)
		}
	}
	return sendErr
}

// ShareInviteMore — додати ще друзів у вже відкриту передачу (до 3 разом).
func (a *App) ShareInviteMore(id string, friendIDs []string) error {
	shareMu.Lock()
	o := shareOuts[id]
	shareMu.Unlock()
	if o == nil {
		return errors.New("передачу вже закрито")
	}
	svc := a.socialService()
	if svc == nil {
		return social.ErrNotLoggedIn
	}
	ids, names, err := shareCheckFriends(svc, friendIDs)
	if err != nil {
		return err
	}
	o.mu.Lock()
	if o.view.Names == nil {
		o.view.Names = map[string]string{}
	}
	for k, n := range names {
		o.view.Names[k] = n
	}
	o.mu.Unlock()
	return a.shareInvite(o, svc, ids)
}

func (a *App) watchShareOut(ctx context.Context, o *shareOut, svc *social.Service) {
	reason := ""
	defer func() {
		o.mu.Lock()
		if o.closeReason == "" {
			o.closeReason = reason
		}
		o.mu.Unlock()
		a.finishShareOut(o)
	}()
	deadline := time.After(shareMaxLife)
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	n := 0
	settledAt := time.Time{}
	for {
		select {
		case <-ctx.Done():
			reason = share.ReasonCancelledSender
			return
		case <-deadline:
			reason = share.ReasonTimeout
			return
		case <-tick.C:
		}
		o.mu.Lock()
		host, invID := o.host, o.invID
		o.mu.Unlock()
		host.Sweep(time.Now())
		if n++; n%3 == 0 {
			if alive, err := svc.TempInviteBeat(invID, 0); err == nil && !alive {
				reason = share.ReasonAccess
				return
			}
		}
		if host.AllSettled() && o.groupID == "" {
			if settledAt.IsZero() {
				settledAt = time.Now()
			} else if time.Since(settledAt) > 4*time.Second {
				return
			}
		} else {
			settledAt = time.Time{}
		}
	}
}

// shareCtlHuman — людський рядок службового повідомлення для лаунчерів, які не показують картку передачі.
func shareCtlHuman(event, reason, name string) string {
	switch event {
	case share.CtlDeclined:
		return fmt.Sprintf("✖ Відмова від «%s»", name)
	case share.CtlFailed:
		return fmt.Sprintf("⚠ Не вдалося прийняти «%s»", name)
	}
	if reason == share.ReasonCancelledReceiver {
		return fmt.Sprintf("⏹ Прийом «%s» зупинено", name)
	}
	return fmt.Sprintf("⏹ Передачу «%s» скасовано", name)
}

func (a *App) finishShareOut(o *shareOut) {
	o.mu.Lock()
	host, sub, invID, reason, sid, name := o.host, o.sub, o.invID, o.closeReason, o.view.ID, o.view.Name
	o.mu.Unlock()
	var hit []string
	if host != nil {
		if reason == "" {
			reason = share.ReasonCancelledSender
		}
		hit = host.RevokeAll(reason)
	}
	o.mu.Lock()
	if o.view.Phase != "error" {
		o.view.Phase = "closed"
		if len(hit) > 0 {
			o.view.Reason = reason
		}
	}
	o.view.UpdatedAt = nowMs()
	o.mu.Unlock()
	a.emitShareOut(o)
	if host != nil {
		if len(hit) > 0 {
			time.Sleep(shareRevokeGrace)
		}
		host.Close()
	}
	for _, id := range hit {
		ctlReason := reason
		if ctlReason != share.ReasonTimeout && ctlReason != share.ReasonSenderOffline {
			ctlReason = share.ReasonCancelledSender
		}
		a.shareSendControl(id, share.Control{SID: sid, Event: share.CtlCancelled, Reason: ctlReason, Name: name},
			shareCtlHuman(share.CtlCancelled, ctlReason, name))
	}
	if sub != "" {
		if err := a.p2pAPI.ReleaseTempAddress(sub); err != nil {
			_ = a.p2pAPI.StopP2PHost(sub)
		}
	}
	if svc := a.socialService(); svc != nil && invID != "" {
		_ = svc.TempInviteClose(invID)
	}
	a.saveShareOut(o)
	shareMu.Lock()
	delete(shareOuts, sid)
	shareMu.Unlock()
	a.emit("share:out-closed", sid)
}

// ShareStop — відправник закриває передачу (усім одержувачам).
func (a *App) ShareStop(id string) error {
	shareMu.Lock()
	o := shareOuts[id]
	shareMu.Unlock()
	if o == nil {
		return nil
	}
	o.mu.Lock()
	if o.closeReason == "" {
		o.closeReason = share.ReasonCancelledSender
	}
	o.mu.Unlock()
	o.cancel()
	return nil
}

func (a *App) shareOutHost(id string) (*shareOut, *share.Host, error) {
	shareMu.Lock()
	o := shareOuts[id]
	shareMu.Unlock()
	if o == nil {
		return nil, nil, errors.New("передачу не знайдено")
	}
	o.mu.Lock()
	host := o.host
	o.mu.Unlock()
	if host == nil {
		return nil, nil, errors.New("передача ще готується")
	}
	return o, host, nil
}

// ShareSenderPause — пауза/відновлення з боку відправника для одного одержувача.
func (a *App) ShareSenderPause(id, accountID string, paused bool) error {
	_, host, err := a.shareOutHost(id)
	if err != nil {
		return err
	}
	host.SetPaused(accountID, paused)
	return nil
}

// ShareRevokeRecipient — скасувати передачу одному одержувачу.
func (a *App) ShareRevokeRecipient(id, accountID string) error {
	o, host, err := a.shareOutHost(id)
	if err != nil {
		return err
	}
	if host.Revoke(accountID) {
		o.mu.Lock()
		name := o.view.Name
		o.mu.Unlock()
		a.shareSendControl(accountID, share.Control{SID: id, Event: share.CtlCancelled, Reason: share.ReasonCancelledSender, Name: name},
			shareCtlHuman(share.CtlCancelled, share.ReasonCancelledSender, name))
	}
	return nil
}

// ListShareOut — активні передачі відправника + недавні підсумки (з історії).
func (a *App) ListShareOut() []ShareOutView {
	a.shareBoot()
	shareMu.Lock()
	out := make([]ShareOutView, 0, len(shareOuts))
	live := map[string]bool{}
	for _, o := range shareOuts {
		v := o.snapshot()
		live[v.ID] = true
		out = append(out, v)
	}
	shareMu.Unlock()
	for _, raw := range a.shareHist().List("out") {
		var v ShareOutView
		if json.Unmarshal(raw, &v) == nil && v.ID != "" && !live[v.ID] {
			out = append(out, v)
		}
	}
	return out
}

func (a *App) emitShareOut(o *shareOut) {
	a.emit("share:out", o.snapshot())
}

// saveShareOut — підсумок передачі в історію (без довгого списку пропущених файлів).
func (a *App) saveShareOut(o *shareOut) {
	v := o.snapshot()
	if len(v.Skipped) > 20 {
		v.Skipped = v.Skipped[:20]
	}
	_ = a.shareHist().Put("out", v.ID, v)
}
