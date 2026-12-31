package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldparts"
)

// Прив'язка збірки чи сервера до хмари лежить у <тека>/.shaurma/cloud.json.

type cloudKnown struct {
	Hash string `json:"h"`
	Size int64  `json:"s,omitempty"`
	Mod  int64  `json:"m,omitempty"`
}

type cloudUpdate struct {
	Snapshot   string    `json:"snapshot"`
	DeviceName string    `json:"deviceName"`
	At         time.Time `json:"at"`
}

type cloudLink struct {
	V       int       `json:"v"`
	Email   string    `json:"email,omitempty"`
	Account string    `json:"account"`
	CloudID string    `json:"cloudId"`
	Base    string    `json:"base"`
	SentAt  time.Time `json:"sentAt"`
	// SyncedAt — коли збірка востаннє отримала стан із хмари.
	SyncedAt time.Time `json:"syncedAt,omitzero"`
	// CloudName і LocalName — назва копії та назва тутешньої збірки, коли її взяли з хмари. Друга збірка з тієї
	// самої копії зветься «… (2)», але саму копію через це не перейменовує.
	CloudName string          `json:"cloudName,omitempty"`
	LocalName string          `json:"localName,omitempty"`
	Selection cloud.Selection `json:"selection"`
	Look      bool            `json:"look"`
	Settings  bool            `json:"settings"`
	// Group — хмарний ID головної збірки, якщо копія є варіантом її хмарної мультизбірки.
	Group string `json:"group,omitempty"`
	// Branch — гілка, у яку відправляє ця збірка. Дві збірки одного ПК з тієї самої копії мають різні гілки.
	Branch string `json:"branch,omitempty"`
	// Line — усі версії, які вже входять у Base. Merged — злиті версії інших гілок, які підуть із наступним відправленням.
	Line   []string `json:"line,omitempty"`
	Merged []string `json:"merged,omitempty"`
	// Meta — відбиток опису останньої копії (версія гри, правила варіанта).
	Meta string `json:"meta,omitempty"`
	// Files — стан останньої згоди з хмарою: від нього рахуються зміни.
	Files  map[string]cloudKnown `json:"files"`
	Update *cloudUpdate          `json:"update,omitempty"`
}

var cloudJobs struct {
	mu     sync.Mutex
	cancel map[string]context.CancelFunc // kind/id
	ids    sync.Map                      // встановлення: cloudID -> struct{}
}

func (a *App) linkPath(kind, id string) (string, error) {
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".shaurma", "cloud.json"), nil
}

func (a *App) loadLink(kind, id string) (*cloudLink, error) {
	path, err := a.linkPath(kind, id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var l cloudLink
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	if l.Files == nil {
		l.Files = map[string]cloudKnown{}
	}
	return &l, nil
}

func (a *App) saveLink(kind, id string, l *cloudLink) error {
	path, err := a.linkPath(kind, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(path, l)
}

// cloudErr — людський текст замість мережевих помилок.
func cloudErr(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{cloud.ErrQuota, cloud.ErrRevoked, cloud.ErrNotFound, cloud.ErrNewerFormat} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("скасовано")
	}
	// Помилки файлів цього ПК теж мають Timeout(), але до мережі не стосуються.
	var fileErr *fs.PathError
	if errors.As(err, &fileErr) {
		return err
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) {
		log.Printf("[cloud] мережа: %v", err)
		return errors.New("немає з'єднання з Google Диском")
	}
	return err
}

func (a *App) cloudDevice() (id, name string) {
	id, err := a.cfg.DeviceID()
	if err != nil || id == "" {
		id = "device"
	}
	// Копія системи має той самий DeviceID, але інше ім'я ПК — і власну голову.
	name = worldDeviceName()
	return cloud.HashBytes([]byte(id + "\x00" + name))[:16], name
}

// startJob — не більше однієї хмарної дії на збірку.
func startJob(key string) (context.Context, func(), error) {
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cloudJobs.cancel == nil {
		cloudJobs.cancel = map[string]context.CancelFunc{}
	}
	if cloudJobs.cancel[key] != nil {
		return nil, nil, errors.New("зачекайте, поки завершиться попередня дія")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cloudJobs.cancel[key] = cancel
	return ctx, sync.OnceFunc(func() {
		cancel()
		cloudJobs.mu.Lock()
		delete(cloudJobs.cancel, key)
		cloudJobs.mu.Unlock()
	}), nil
}

// CloudCancel перериває відправлення чи завантаження.
func (a *App) CloudCancel(kind, id string) {
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cancel := cloudJobs.cancel[kind+"/"+id]; cancel != nil {
		cancel()
	}
}

func (a *App) cloudProgress(kind, id, stage string, done, total int64) {
	a.cloudTaskProgress(kind, id, stage, done, total)
	a.emit("cloud:progress", map[string]any{"kind": kind, "id": id, "stage": stage, "done": done, "total": total})
}

// CloudPushRequest — вибір із вікна «Відправити».
type CloudPushRequest struct {
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`
	Account  string   `json:"account,omitempty"`
	Included []string `json:"included"`
	Excluded []string `json:"excluded"`
	Look     bool     `json:"look"`
	Settings bool     `json:"settings"`
	Force    bool     `json:"force"`
	// Together — варіант іде разом із головною збіркою й стає частиною її хмарної мультизбірки.
	Together bool `json:"together,omitempty"`
	// quick — швидка синхронізація: без змін нова копія не створюється.
	quick bool
}

// CloudPushResult — NeedsUpdate: інший пристрій відправив новіше, треба спершу переглянути.
type CloudPushResult struct {
	NeedsUpdate bool   `json:"needsUpdate"`
	DeviceName  string `json:"deviceName,omitempty"`
	Files       int    `json:"files"`
	Bytes       int64  `json:"bytes"`
	NewBytes    int64  `json:"newBytes"`
	Same        bool   `json:"same,omitempty"`
}

// cloudPushNow відправляє вибране й чекає на завершення.
func (a *App) cloudPushNow(q CloudPushRequest) (CloudPushResult, error) {
	ctx, done, err := startJob(q.Kind + "/" + q.ID)
	if err != nil {
		return CloudPushResult{}, err
	}
	defer done()
	return a.cloudPush(ctx, q)
}

// cloudPush — саме відправлення; роботу за збіркою вже закріпив викликач.
func (a *App) cloudPush(ctx context.Context, q CloudPushRequest) (res CloudPushResult, err error) {
	if q.Kind != worldKindPack && q.Kind != worldKindServer {
		return res, errors.New("невідомий тип")
	}
	if len(q.Included) == 0 && !q.Look && !q.Settings {
		return res, errors.New("нічого не вибрано")
	}
	if a.cloudTargetRunning(q.Kind, q.ID) {
		return res, errors.New("зупиніть гру чи сервер перед відправленням")
	}
	finish := a.beginCloudTask(q.Kind, q.ID, actCloudUp, a.cloudTargetName(q.Kind, q.ID))
	defer func() { finish(err, res.NeedsUpdate) }()
	if err := ctx.Err(); err != nil {
		return res, cloudErr(err)
	}
	link, err := a.loadLink(q.Kind, q.ID)
	if err != nil {
		return res, err
	}
	account := q.Account
	if account == "" && link != nil {
		account = link.Account
	}
	repo, account, err := a.cloudRepo(ctx, account)
	if err != nil {
		return res, cloudErr(err)
	}
	if link == nil || link.Account != account {
		link = &cloudLink{V: 1, Account: account, CloudID: cloud.NewCloudID(), Files: map[string]cloudKnown{}}
	}
	link.Email = a.cloudEmail(account)
	if q.Kind == worldKindPack && q.Together {
		if err := a.joinCloudGroup(q.ID, link); err != nil {
			return res, err
		}
	}
	if q.Kind == worldKindPack { // успадковане має бути свіжим: інший ПК отримає саме ці файли
		// Моди з джерел перечитуються перед відправленням, інакше в копію потрапили б старі.
		if err := a.syncSourceChain(q.ID, map[string]bool{}, nil); err != nil {
			return res, err
		}
		if _, err := a.assembleVariant(q.ID, nil); err != nil {
			return res, err
		}
	}
	defer cloudHold(q.Kind, q.ID)()
	_, deviceName := a.cloudDevice()
	link.Branch = a.cloudBranch(q.Kind, q.ID, link)
	head, err := repo.Latest(ctx, link.CloudID)
	if err != nil {
		return res, cloudErr(err)
	}
	if head != nil && !link.includes(head.Snapshot) && !q.Force {
		link.Update = &cloudUpdate{Snapshot: head.Snapshot, DeviceName: head.DeviceName, At: head.At}
		if link.Base != "" {
			if err := a.saveLink(q.Kind, q.ID, link); err != nil {
				return res, err
			}
			a.emit("cloud:changed", nil)
		}
		return CloudPushResult{NeedsUpdate: true, DeviceName: head.DeviceName}, nil
	}
	link.Selection = cloud.Selection{Included: q.Included, Excluded: q.Excluded}
	link.Look, link.Settings = q.Look, q.Settings

	a.cloudProgress(q.Kind, q.ID, "scan", 0, 0)
	items, err := a.collectItems(ctx, q.Kind, q.ID, link)
	if err != nil {
		return res, cloudErr(err)
	}
	name, meta, metaHash, err := a.linkCard(q.Kind, q.ID, link)
	if err != nil {
		return res, err
	}
	if q.quick && head != nil && link.Meta == metaHash && len(link.Merged) == 0 && len(localChanges(items, link)) == 0 {
		return CloudPushResult{Same: true, Files: len(items)}, nil
	}
	a.resolveSources(ctx, items)
	nameMods(items)
	_, newBytes, err := repo.Missing(ctx, items)
	if err != nil {
		return res, cloudErr(err)
	}
	var carry []cloud.File
	if head != nil {
		prev, err := repo.Snapshot(ctx, link.CloudID, head.Snapshot)
		if err != nil {
			return res, cloudErr(err)
		}
		carry = notSent(prev, link, items)
	}
	snap, err := repo.Push(ctx, cloud.PushRequest{CloudID: link.CloudID, Kind: cloudKind(q.Kind), Name: name, Parent: link.Base, Merged: link.Merged,
		Device: link.Branch, DeviceName: deviceName, Build: a.cloudTargetName(q.Kind, q.ID), Meta: meta, Selection: withCarried(link.Selection, carry), Items: items, Carry: carry},
		func(d, t int64) { a.cloudProgress(q.Kind, q.ID, "upload", d, t) })
	if err != nil {
		return res, cloudErr(err)
	}
	link.Base, link.SentAt, link.Update, link.Meta = snap.ID, snap.At, nil, metaHash
	link.Line, link.Merged = snap.Line, nil
	before := link.Files
	link.Files = map[string]cloudKnown{}
	// Для невибраного пам'ятаємо те, що цей ПК справді має, а не те, що лежить у хмарі.
	for _, f := range carry {
		if k, ok := before[f.Path]; ok {
			link.Files[f.Path] = k
		}
	}
	for _, it := range items {
		k := cloudKnown{Hash: it.Hash, Size: it.Size}
		if it.Abs != "" {
			if st, err := os.Stat(it.Abs); err == nil && st.Size() == it.Size {
				k.Mod = st.ModTime().UnixNano()
			}
		}
		link.Files[it.Path] = k
	}
	if err := a.saveLink(q.Kind, q.ID, link); err != nil {
		return res, err
	}
	a.emit("cloud:changed", nil)
	a.cloudGC(repo, account)
	return CloudPushResult{Files: len(items), Bytes: snap.Size(), NewBytes: newBytes}, nil
}

// notSent — файли попередньої копії, яких гравець цього разу не вибирав.
func notSent(prev *cloud.Snapshot, link *cloudLink, items []cloud.Item) []cloud.File {
	sent := map[string]bool{}
	for _, it := range items {
		sent[it.Path] = true
	}
	var out []cloud.File
	for _, f := range prev.Files {
		if sent[f.Path] {
			continue
		}
		var keep bool
		switch {
		case f.Path == "@settings.json":
			keep = !link.Settings
		case strings.HasPrefix(f.Path, "@"):
			keep = !link.Look
		default:
			keep = len(link.Selection.Included) == 0 || !link.Selection.Has(f.Path)
		}
		if keep {
			out = append(out, f)
		}
	}
	return out
}

// withCarried додає перенесені файли у вибір копії, щоб інший ПК порівнював і їх.
func withCarried(sel cloud.Selection, carry []cloud.File) cloud.Selection {
	out := cloud.Selection{Included: append([]string{}, sel.Included...)}
	kept := map[string]bool{}
	for _, f := range carry {
		if !strings.HasPrefix(f.Path, "@") {
			out.Included = append(out.Included, f.Path)
			kept[f.Path] = true
		}
	}
	for _, p := range sel.Excluded {
		if !kept[p] {
			out.Excluded = append(out.Excluded, p)
		}
	}
	return out
}

// linkCard — опис збірки для її копії та його відбиток.
func (a *App) linkCard(kind, id string, link *cloudLink) (string, map[string]string, string, error) {
	name, meta, err := a.cloudCard(kind, id, link)
	if err != nil {
		return "", nil, "", err
	}
	name = link.nameInCloud(name)
	data, _ := json.Marshal(struct {
		Name string
		Meta map[string]string
	}{name, meta})
	return name, meta, cloud.HashBytes(data), nil
}

// linkSynced — збірка щойно стала такою, як копія: без нових змін відправляти нема чого.
func (a *App) linkSynced(kind, id string, link *cloudLink, snap *cloud.Snapshot) {
	link.SyncedAt = time.Now()
	if name, _, err := a.cloudCard(kind, id, link); err == nil {
		link.CloudName, link.LocalName = snap.Name, name
	}
	if _, _, hash, err := a.linkCard(kind, id, link); err == nil {
		link.Meta = hash
	}
}

func cloudKind(kind string) string {
	if kind == worldKindServer {
		return cloud.KindServer
	}
	return cloud.KindBuild
}

// cloudCard — що показувати у списку «У хмарі».
func (a *App) cloudCard(kind, id string, link *cloudLink) (string, map[string]string, error) {
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return "", nil, err
		}
		return srv.Name, map[string]string{"mc": srv.MCVersion, "core": string(srv.Core), "loaderVersion": srv.LoaderVer,
			"ram": fmt.Sprint(srv.RAMMB), "port": fmt.Sprint(srv.Port)}, nil
	}
	pack, ok := a.customPacks.Get(id)
	if !ok {
		return "", nil, errors.New("збірку не знайдено")
	}
	meta := map[string]string{"mc": pack.MCVersion, "loader": string(pack.Loader),
		"loaderVersion": pack.LoaderVersion, "color": pack.Color}
	a.addCloudArt(meta, pack)
	for k, v := range a.cloudVariantMeta(pack, link) {
		meta[k] = v
	}
	return pack.Name, meta, nil
}

// cloudGC — раз на тиждень прибирає старі копії.
func (a *App) cloudGC(repo *cloud.Repo, account string) {
	if last := a.loadCloudAccounts().LastGC[account]; time.Since(last) < 7*24*time.Hour {
		return
	}
	_ = a.updateCloudAccounts(func(f *cloudAccountsFile) {
		if f.LastGC == nil {
			f.LastGC = map[string]time.Time{}
		}
		f.LastGC[account] = time.Now()
	})
	go func() {
		defer crashguard.Recover("cloudGC")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		if err := repo.GC(ctx, time.Now()); err != nil {
			log.Printf("[cloud] прибирання: %v", err)
		}
	}()
}

// CloudState — стан хмарної копії збірки.
type CloudState struct {
	Gone      bool             `json:"gone,omitempty"`
	LostEmail string           `json:"lostEmail,omitempty"`
	Linked    bool             `json:"linked"`
	Grouped   bool             `json:"grouped,omitempty"`
	Account   string           `json:"account,omitempty"`
	Email     string           `json:"email,omitempty"`
	CloudID   string           `json:"cloudId,omitempty"`
	Base      string           `json:"base,omitempty"` // версія, на якій стоїть збірка
	SentAt    *time.Time       `json:"sentAt,omitempty"`
	SyncedAt  *time.Time       `json:"syncedAt,omitempty"`
	Unsent    bool             `json:"unsent"`
	Update    *cloudUpdate     `json:"update,omitempty"`
	Included  []string         `json:"included"`
	Excluded  []string         `json:"excluded"`
	Look      bool             `json:"look"`
	Settings  bool             `json:"settings"`
	Error     string           `json:"error,omitempty"`
	UndoPoint *cloud.UndoPoint `json:"undo,omitempty"`
	// Parts — вміст копії за верхніми теками та файлами збірки.
	Parts []CloudPart `json:"parts"`
	// Changes — перші невідправлені зміни цього ПК, More — скільки ще не ввійшло в список.
	Changes []CloudLocalChange `json:"changes"`
	More    int                `json:"more,omitempty"`
}

// CloudPart — кількість і розмір файлів під одним верхнім шляхом.
type CloudPart struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// CloudLocalChange — відмінність цього ПК від копії: add, update або delete.
type CloudLocalChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Size   int64  `json:"size"`
}

// cloudParts зводить файли копії за верхнім шляхом; службові записи (@…) не рахуються.
func cloudParts(files map[string]cloudKnown) []CloudPart {
	sum := map[string]CloudPart{}
	for path, f := range files {
		if strings.HasPrefix(path, "@") {
			continue
		}
		top, _, _ := strings.Cut(path, "/")
		p := sum[top]
		p.Path, p.Files, p.Bytes = top, p.Files+1, p.Bytes+f.Size
		sum[top] = p
	}
	out := []CloudPart{}
	for _, p := range sum {
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y CloudPart) int { return strings.Compare(x.Path, y.Path) })
	return out
}

func (a *App) undoDir(kind, id string) (string, error) {
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".shaurma", "cloud-undo"), nil
}

// CloudCheck — стан збірки. online=false повертає лише збережене й відповідає одразу; online=true також
// звіряє файли цього ПК та питає Диск про новішу копію.
func (a *App) CloudCheck(kind, id string, online bool) (CloudState, error) {
	st := CloudState{Included: []string{}, Excluded: []string{}, Look: true, Settings: true, Parts: []CloudPart{}, Changes: []CloudLocalChange{}}
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return st, err
	}
	undo, _ := a.undoDir(kind, id)
	// Обірване вимкненням ПК застосування відкочується до цілого стану.
	if err := cloud.Recover(root, undo); err != nil {
		log.Printf("[cloud] відкат обірваного оновлення: %v", err)
	}
	link, err := a.loadLink(kind, id)
	if err != nil || link == nil {
		return st, err
	}
	f := a.loadCloudAccounts()
	i := slices.IndexFunc(f.Accounts, func(x storedCloudAccount) bool { return x.ID == link.Account })
	if i < 0 {
		// Акаунт від'єднано: прив'язка жива, але гравець має знати, куди вона веде.
		st.LostEmail = link.Email
		return st, nil
	}
	st.Linked, st.Account, st.Email, st.CloudID = true, link.Account, f.Accounts[i].Email, link.CloudID
	st.Base = link.Base
	st.Look, st.Settings, st.Update = link.Look, link.Settings, link.Update
	st.Grouped = link.Group != ""
	st.Included = append(st.Included, link.Selection.Included...)
	st.Excluded = append(st.Excluded, link.Selection.Excluded...)
	if !link.SentAt.IsZero() {
		st.SentAt = &link.SentAt
	}
	if !link.SyncedAt.IsZero() {
		st.SyncedAt = &link.SyncedAt
	}
	if points := cloud.UndoPoints(undo); len(points) > 0 {
		st.UndoPoint = &points[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	st.Parts = cloudParts(link.Files)
	if !online {
		return st, nil
	}
	// Файли звіряються, поки відповідає Диск.
	scanned := make(chan []CloudLocalChange, 1)
	local := *link // cloudRemoteCheck змінює link.Update
	go func() {
		var changes []CloudLocalChange
		defer func() { scanned <- changes }()
		defer crashguard.Recover("CloudCheck")
		changes = a.cloudChanges(ctx, kind, id, &local)
	}()
	update, gone, err := a.cloudRemoteCheck(ctx, kind, id, link)
	changes := <-scanned
	st.Unsent = len(changes) > 0
	const listed = 100
	st.Changes = append(st.Changes, changes[:min(len(changes), listed)]...)
	st.More = len(changes) - len(st.Changes)
	st.Gone = gone
	if err != nil {
		st.Error = cloudErr(err).Error()
		return st, nil
	}
	st.Update = update
	return st, nil
}

func (a *App) cloudChanges(ctx context.Context, kind, id string, link *cloudLink) []CloudLocalChange {
	items, err := a.collectItems(ctx, kind, id, link)
	if err != nil {
		return nil
	}
	return localChanges(items, link)
}

// localChanges — чим те, що є на цьому ПК, відрізняється від останньої відправленої копії.
func localChanges(items []cloud.Item, link *cloudLink) []CloudLocalChange {
	var out []CloudLocalChange
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.Path] = true
		if known, ok := link.Files[it.Path]; !ok {
			out = append(out, CloudLocalChange{Path: it.Path, Action: "add", Size: it.Size})
		} else if known.Hash != it.Hash {
			out = append(out, CloudLocalChange{Path: it.Path, Action: "update", Size: it.Size})
		}
	}
	for path, known := range link.Files {
		if !seen[path] && path[0] != '@' && len(link.Selection.Included) > 0 && link.Selection.Has(path) {
			out = append(out, CloudLocalChange{Path: path, Action: "delete", Size: known.Size})
		}
	}
	slices.SortFunc(out, func(x, y CloudLocalChange) int { return strings.Compare(x.Path, y.Path) })
	return out
}

// cloudRemoteCheck: gone — копію прибрали з Диска з іншого пристрою.
func (a *App) cloudRemoteCheck(ctx context.Context, kind, id string, link *cloudLink) (*cloudUpdate, bool, error) {
	repo, _, err := a.cloudRepo(ctx, link.Account)
	if err != nil {
		return nil, false, err
	}
	head, err := repo.Latest(ctx, link.CloudID)
	if err != nil {
		return nil, false, err
	}
	gone := head == nil && link.Base != ""
	var update *cloudUpdate
	if head != nil && !link.includes(head.Snapshot) {
		update = &cloudUpdate{Snapshot: head.Snapshot, DeviceName: head.DeviceName, At: head.At}
	}
	changed := (update == nil) != (link.Update == nil) || (update != nil && update.Snapshot != link.Update.Snapshot)
	if changed {
		link.Update = update
		if err := a.saveLink(kind, id, link); err != nil {
			return nil, false, err
		}
		a.emit("cloud:changed", nil)
	}
	return update, gone, nil
}

// CloudNewer — перед запуском гри: назва пристрою з новішою копією або "".
func (a *App) CloudNewer(kind, id string) string {
	link, err := a.loadLink(kind, id)
	if err != nil || link == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	update, _, err := a.cloudRemoteCheck(ctx, kind, id, link)
	if err != nil || update == nil {
		return ""
	}
	return update.DeviceName
}

// linkedTargets — усі прив'язані збірки й сервери.
func (a *App) linkedTargets() map[[2]string]*cloudLink {
	out := map[[2]string]*cloudLink{}
	if a.customPacks != nil {
		for _, p := range a.customPacks.List() {
			if l, err := a.loadLink(worldKindPack, p.ID); err == nil && l != nil {
				out[[2]string{worldKindPack, p.ID}] = l
			}
		}
	}
	if a.srvAPI != nil {
		for id := range a.srvAPI.Store().LoadAll() {
			if l, err := a.loadLink(worldKindServer, id); err == nil && l != nil {
				out[[2]string{worldKindServer, id}] = l
			}
		}
	}
	return out
}

// CloudBadge — стан хмари для плитки й банера збірки.
type CloudBadge struct {
	State string    `json:"state"` // linked | update — у хмарі є новіше
	At    time.Time `json:"at"`    // остання синхронізація в будь-який бік
	// From і Since — з якого пристрою новіша копія та коли її зроблено.
	From  string    `json:"from,omitempty"`
	Since time.Time `json:"since,omitzero"`
}

// CloudBadges — значки збірок і серверів з останньої перевірки.
func (a *App) CloudBadges() map[string]CloudBadge {
	out := map[string]CloudBadge{}
	accounts := a.loadCloudAccounts().Accounts
	if len(accounts) == 0 {
		return out
	}
	for key, l := range a.linkedTargets() {
		b := CloudBadge{State: "linked", At: l.SentAt}
		if l.SyncedAt.After(b.At) {
			b.At = l.SyncedAt
		}
		if l.Update != nil {
			b.State, b.From, b.Since = "update", l.Update.DeviceName, l.Update.At
		}
		out[key[1]] = b
	}
	return out
}

// startCloudWatch — раз на 5 хвилин перевіряє, чи не відправив щось інший пристрій.
func (a *App) startCloudWatch() {
	go func() {
		defer crashguard.Recover("startCloudWatch")
		wait := 20 * time.Second
		for {
			time.Sleep(wait)
			wait = 5 * time.Minute
			if len(a.loadCloudAccounts().Accounts) == 0 {
				continue
			}
			for key, link := range a.linkedTargets() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				if _, _, err := a.cloudRemoteCheck(ctx, key[0], key[1], link); err != nil {
					log.Printf("[cloud] перевірка: %v", err)
				}
				cancel()
			}
		}
	}()
}

// CloudUnlink забуває прив'язку; копії на Диску лишаються.
func (a *App) CloudUnlink(kind, id string) error {
	path, err := a.linkPath(kind, id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	a.emit("cloud:changed", nil)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// acceptSnapshot переносить базу на копію, яка нічим не відрізняється від того, що є на цьому ПК.
func acceptSnapshot(link *cloudLink, snap *cloud.Snapshot) {
	files := snap.Index()
	for _, f := range snap.Files {
		if link.Files[f.Path].Hash != f.Hash {
			link.Files[f.Path] = cloudKnown{Hash: f.Hash, Size: f.Size}
		}
	}
	for p := range link.Files {
		if _, ok := files[p]; !ok && p[0] != '@' && len(snap.Selection.Included) > 0 && snap.Selection.Has(p) {
			delete(link.Files, p)
		}
	}
	link.moveBase(snap)
}

// backupTouchedWorlds — світ не міняється без локальної копії.
func (a *App) backupTouchedWorlds(kind, id string, changes []cloud.Change) error {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, c := range changes {
		parts := strings.Split(c.Path, "/")
		var world string
		switch {
		case kind == worldKindPack && len(parts) > 2 && parts[0] == "saves":
			world = parts[1]
		case kind == worldKindServer && len(parts) > 1:
			world = parts[0]
		default:
			continue
		}
		if owner := worldparts.Owner(t.Root, world); owner != "" {
			world = owner // Незер чи Край Paper: копія робиться з усього світу
		}
		if done[world] {
			continue
		}
		done[world] = true
		if _, err := os.Stat(filepath.Join(t.Root, world, "level.dat")); err != nil {
			continue
		}
		if _, err := t.Backup(world, worldbackup.KindPreRestore, nil); err != nil {
			return fmt.Errorf("копія світу «%s» перед оновленням: %w", world, err)
		}
	}
	return nil
}

// CloudUndo повертає стан до останнього оновлення.
func (a *App) CloudUndo(kind, id, undoID string) error {
	if a.worldsRunning(kind, id) {
		return errors.New("зупиніть гру чи сервер")
	}
	_, done, err := startJob(kind + "/" + id)
	if err != nil {
		return err
	}
	defer done()
	root, err := a.cloudRoot(kind, id)
	if err != nil {
		return err
	}
	undoRoot, _ := a.undoDir(kind, id)
	meta := map[string][]byte{}
	var before linkUndo
	if undoID == filepath.Base(undoID) && undoID != ".." {
		for _, name := range metaNames {
			if data, err := os.ReadFile(filepath.Join(undoRoot, undoID, name)); err == nil {
				meta[name] = data
			}
		}
		if data, err := os.ReadFile(filepath.Join(undoRoot, undoID, undoLinkFile)); err == nil {
			_ = json.Unmarshal(data, &before)
		}
	}
	if err := cloud.Undo(root, undoRoot, undoID); err != nil {
		return err
	}
	if err := a.applyMeta(kind, id, meta); err != nil {
		return err
	}
	if err := a.undoLink(kind, id, before); err != nil {
		return err
	}
	a.emit("cloud:changed", nil)
	a.emit("builds:changed", id)
	return nil
}

// CloudEntry — рядок вкладки «У хмарі».
type CloudEntry struct {
	cloud.BuildInfo
	LocalID string `json:"localId,omitempty"`
	// Locals — скільки збірок чи серверів цього ПК уже прив'язано до цієї копії.
	Locals int `json:"locals"`
	// Busy — ПК, який зараз відправляє цю копію: доки він не закінчить, брати її не можна.
	Busy string `json:"busy,omitempty"`
}

// CloudList — збірки й сервери акаунта.
func (a *App) CloudList(accountID string) ([]CloudEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	repo, account, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return nil, cloudErr(err)
	}
	builds, err := repo.Builds(ctx)
	if err != nil {
		return nil, cloudErr(err)
	}
	local, count := a.cloudLocals(account)
	busy := a.markBusyEntries(ctx, repo, builds)
	out := []CloudEntry{}
	for _, b := range builds {
		if b.Kind == cloud.KindBuild || b.Kind == cloud.KindServer {
			out = append(out, CloudEntry{BuildInfo: b, LocalID: local[b.ID], Locals: count[b.ID], Busy: busy[b.ID]})
		}
	}
	return out, nil
}

// CloudDelete прибирає копію з Диска (30 днів лежить у кошику Диска).
func (a *App) CloudDelete(accountID, cloudID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, account, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return cloudErr(err)
	}
	if a.sendingHere()[cloudID] {
		return errCloudBusy
	}
	if err := cmp.Or(installingErr(cloudID), a.copyBusyErr(ctx, repo, cloudID, nil)); err != nil {
		return err
	}
	if err := repo.Delete(ctx, cloudID); err != nil {
		return cloudErr(err)
	}
	for key, l := range a.linkedTargets() {
		if l.Account == account && l.CloudID == cloudID {
			_ = a.CloudUnlink(key[0], key[1])
		}
	}
	return nil
}

// cloudLocals — що на цьому ПК прив'язано до кожної копії: найстаріша збірка й загальна кількість.
func (a *App) cloudLocals(account string) (first map[string]string, count map[string]int) {
	first, count = map[string]string{}, map[string]int{}
	links := a.linkedTargets()
	add := func(kind, id string) {
		if l := links[[2]string{kind, id}]; l != nil && l.Account == account {
			if count[l.CloudID]++; first[l.CloudID] == "" {
				first[l.CloudID] = id
			}
		}
	}
	if a.customPacks != nil {
		for _, p := range a.customPacks.List() { // за датою створення
			add(worldKindPack, p.ID)
		}
	}
	if a.srvAPI != nil {
		for _, id := range slices.Sorted(maps.Keys(a.srvAPI.Store().LoadAll())) {
			add(worldKindServer, id)
		}
	}
	return first, count
}

// copyTree переносить скачане на місце нової збірки.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if os.Rename(path, dst) == nil {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return atomicfile.WriteFile(dst, data, 0o644)
	})
}

// freeName додає « (2)», щоб дві збірки чи два сервери на ПК не називались однаково.
func (a *App) freeName(kind, except, name string) string {
	taken := map[string]bool{}
	if kind == worldKindServer {
		for id, s := range a.srvAPI.Store().LoadAll() {
			taken[strings.ToLower(s.Name)] = taken[strings.ToLower(s.Name)] || id != except
		}
	} else {
		for _, p := range a.customPacks.List() {
			taken[strings.ToLower(p.Name)] = taken[strings.ToLower(p.Name)] || p.ID != except
		}
	}
	out := name
	for n := 2; taken[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s (%d)", name, n)
	}
	return out
}

func (a *App) cloudEmail(account string) string {
	for _, x := range a.loadCloudAccounts().Accounts {
		if x.ID == account {
			return x.Email
		}
	}
	return ""
}

func (a *App) createFromSnapshot(snap *cloud.Snapshot, files, account string, places map[string]string) (kind, id string, err error) {
	switch snap.Kind {
	case cloud.KindBuild:
		here := func(cloudID string) string { return cmp.Or(places[cloudID], a.cloudLocal(account, cloudID)) }
		if root := here(snap.Meta[metaVariantOf]); root != "" {
			id, err := a.createCloudVariant(snap, files, root, here(snap.Meta[metaVariantParent]))
			return worldKindPack, id, err
		}
		pack, err := a.CreateCustomPack(CustomPackFormParams{Name: a.freeName(worldKindPack, "", snap.Name), MCVersion: snap.Meta["mc"],
			Loader: snap.Meta["loader"], LoaderVersion: snap.Meta["loaderVersion"], Color: snap.Meta["color"]})
		if err != nil {
			return "", "", err
		}
		if name := snap.Meta[metaOrigin]; name != "" {
			if err := a.setOrigin(pack.ID, name, snap.Meta[metaOriginVariant]); err != nil {
				return "", "", err
			}
		}
		return worldKindPack, pack.ID, copyTree(files, a.gameDir(pack.ID))
	case cloud.KindServer:
		name := a.freeName(worldKindServer, "", snap.Name)
		dir := a.srvAPI.NewServerDir(name)
		if err := copyTree(files, dir); err != nil {
			return "", "", err
		}
		// Паролі в копії замінені маркерами: тут вони генеруються заново.
		for _, name := range []string{"server.properties", "config/paper-global.yml", "velocity.toml", "paper.yml"} {
			path := filepath.Join(dir, filepath.FromSlash(name))
			if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), secretMarker) {
				if err := os.WriteFile(path, restoreSecrets(name, data, nil), 0o600); err != nil {
					return "", "", err
				}
			}
		}
		var ram, port int
		_, _ = fmt.Sscan(snap.Meta["ram"], &ram)
		_, _ = fmt.Sscan(snap.Meta["port"], &port)
		srv, err := a.srvAPI.Adopt(servers.Server{Name: name, Dir: dir, Core: snap.Meta["core"],
			MCVersion: snap.Meta["mc"], LoaderVer: snap.Meta["loaderVersion"], RAMMB: ram, Port: port})
		return worldKindServer, srv.ID, err
	}
	return "", "", errors.New("цю копію не можна встановити як збірку")
}
