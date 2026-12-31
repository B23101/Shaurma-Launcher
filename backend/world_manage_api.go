package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldedit"
	"shaurma-launcher-backend/internal/worldparts"
)

// WorldDeleteRequest — видалення світу. Копії робляться до видалення; якщо котрась не вдалася, світ лишається.
type WorldDeleteRequest struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	World string `json:"world"`
	// KeepLocal — лишити копію на ПК; Account — Google-акаунт для копії в хмарі ("" — не відправляти).
	KeepLocal bool   `json:"keepLocal"`
	Account   string `json:"account"`
}

// DeleteWorld видаляє світ збірки чи сервера.
func (a *App) DeleteWorld(q WorldDeleteRequest) error {
	t, w, err := a.worldFor(q.Kind, q.ID, q.World)
	if err != nil {
		return err
	}
	if err := a.worldFree(q.Kind, q.ID, w); err != nil {
		return err
	}
	defer a.worldJob(q.Kind, q.ID, q.World, "done", 1, 1)
	if q.KeepLocal || q.Account != "" {
		last := -1
		copied, err := t.Backup(q.World, worldbackup.KindManual, func(done, total int) {
			if pct := done * 100 / max(total, 1); pct != last {
				last = pct
				a.worldJob(q.Kind, q.ID, q.World, "backup", pct, 100)
			}
		})
		if err != nil {
			return fmt.Errorf("копію не зроблено, тому світ не видалено: %w", err)
		}
		if q.Account != "" {
			a.worldJob(q.Kind, q.ID, q.World, "upload", 0, 0)
			if err := a.CloudWorldSetAccount(q.Kind, q.ID, q.World, q.Account); err != nil {
				return err
			}
			if err := a.pushWorldCopy(q.Kind, q.ID, q.World, true); err != nil {
				return fmt.Errorf("копію не відправлено в хмару, тому світ не видалено: %w", cloudErr(err))
			}
			if !q.KeepLocal {
				defer func() { _ = t.Delete(q.World, copied.ID) }()
			}
		}
	}
	// Копія могла тривати хвилини: гру за цей час могли запустити.
	if err := a.worldFree(q.Kind, q.ID, w); err != nil {
		return err
	}
	a.worldJob(q.Kind, q.ID, q.World, "delete", 0, 0)
	defer t.Lock(q.World)()
	trash := filepath.Join(t.Settings, ".shaurma", "world-trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return err
	}
	// Спершу перейменування: якщо файл зайнятий, світ лишиться цілим, а не видаленим наполовину.
	gone := filepath.Join(trash, strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.MkdirAll(gone, 0o755); err != nil {
		return err
	}
	parts := append([]string{q.World}, worldparts.Companions(t.Root, q.World)...)
	for i, part := range parts {
		if err := os.Rename(filepath.Join(t.Root, part), filepath.Join(gone, part)); err != nil {
			for _, back := range parts[:i] {
				if rerr := os.Rename(filepath.Join(gone, back), filepath.Join(t.Root, back)); rerr != nil {
					return fmt.Errorf("світ зайнятий, а частина його файлів лишилась у %s: %w", gone, rerr)
				}
			}
			return fmt.Errorf("світ зайнятий іншою програмою, його не видалено: %w", err)
		}
	}
	_ = safedel.RemoveAll(undoRootFor(t, q.World))
	if err := safedel.RemoveAll(trash); err != nil {
		return fmt.Errorf("світ прибрано зі списку, але частина файлів лишилась у %s: %w", trash, err)
	}
	a.emit("world:edited", map[string]any{"kind": q.Kind, "id": q.ID, "world": q.World})
	return nil
}

// DeletedWorld — світ, якого вже немає, але копії лишились.
type DeletedWorld struct {
	Name   string    `json:"name"`
	Title  string    `json:"title,omitempty"`
	Icon   string    `json:"icon,omitempty"`
	Count  int       `json:"count"`
	SizeMB float64   `json:"sizeMB"`
	Last   time.Time `json:"last"`
	CopyID string    `json:"copyId"`
}

// ListDeletedWorlds — видалені світи, які можна повернути з локальних копій.
func (a *App) ListDeletedWorlds(kind, id string) ([]DeletedWorld, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	owner := filepath.Dir(worldbackup.TargetDir(t.Base, t.Owner, "x"))
	entries, _ := os.ReadDir(owner)
	dirs := []string{t.Legacy}
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(owner, e.Name()))
		}
	}
	if f, err := worldbackup.Load(t.Settings); err == nil {
		for name := range f.Worlds {
			names[name] = true
		}
	}
	for _, b := range worldbackup.List("", dirs...) {
		names[b.World] = true
	}
	out := []DeletedWorld{}
	for name := range names {
		if worldbackup.CheckName(name) != nil {
			continue
		}
		if _, err := os.Lstat(filepath.Join(t.Root, name)); err == nil {
			continue
		}
		list := t.List(name)
		if len(list) == 0 {
			continue
		}
		d := DeletedWorld{Name: name, Count: len(list), Last: list[0].Created, CopyID: list[0].ID}
		for _, b := range list {
			d.SizeMB += b.SizeMB
		}
		if p, err := worldbackup.Inspect(list[0].Path); err == nil {
			d.Title, d.Icon = p.LevelName, p.Icon
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(x, y DeletedWorld) int { return y.Last.Compare(x.Last) })
	return out, nil
}

// ── Перенесення світів ──────────────────────────────────────

// WorldSource — світ іншої збірки чи сервера.
type WorldSource struct {
	Kind   string         `json:"kind"`
	ID     string         `json:"id"`
	Owner  string         `json:"owner"`
	MC     string         `json:"mc"`
	Loader string         `json:"loader,omitempty"`
	World  string         `json:"world"`
	Icon   string         `json:"icon,omitempty"`
	Info   worldedit.Info `json:"info"`
	Busy   bool           `json:"busy"`
}

// ListWorldSources — світи всіх збірок і серверів, нещодавні першими.
func (a *App) ListWorldSources(exceptKind, exceptID string) []WorldSource {
	type owner struct{ kind, id string }
	var owners []owner
	for _, b := range a.GetBuilds() {
		owners = append(owners, owner{worldKindPack, b.Build.ID})
	}
	if list, err := a.srvAPI.ListServers(); err == nil {
		for _, s := range list {
			owners = append(owners, owner{worldKindServer, s.ID})
		}
	}
	out := []WorldSource{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, o := range owners {
		if o.kind == exceptKind && o.id == exceptID {
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			t, err := a.worldTargetFor(o.kind, o.id)
			if err != nil {
				return
			}
			entries, _ := os.ReadDir(t.Root)
			busy := a.worldsRunning(o.kind, o.id)
			for _, e := range entries {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || worldparts.Owner(t.Root, e.Name()) != "" {
					continue
				}
				w := worldedit.World{Dir: filepath.Join(t.Root, e.Name())}
				info, err := w.ReadInfo()
				if err != nil {
					continue
				}
				s := WorldSource{Kind: o.kind, ID: o.id, World: e.Name(), Info: info, Busy: busy}
				s.Owner, s.MC, s.Loader, _ = a.worldOwner(o.kind, o.id)
				if icon, err := os.ReadFile(filepath.Join(w.Dir, "icon.png")); err == nil && len(icon) < 256<<10 {
					s.Icon = pngDataURL(icon)
				}
				mu.Lock()
				out = append(out, s)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.SortFunc(out, func(x, y WorldSource) int { return cmp.Compare(y.Info.LastPlayed, x.Info.LastPlayed) })
	return out
}

// WorldMod — мод, від якого може залежати світ.
type WorldMod struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Blocks — мод додає блоки: без нього вони зникнуть зі світу.
	Blocks bool `json:"blocks"`
}

// worldMods — моди, що можуть впливати на світ: суто клієнтські відкидаються.
func (a *App) worldMods(kind, id string) []WorldMod {
	dir := ""
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return nil
		}
		dir = filepath.Join(srv.Dir, "mods")
	} else {
		dir = a.instanceModsDir(id)
	}
	list, err := a.modMgr.ScanModsFull(dir)
	if err != nil {
		return nil
	}
	var out []WorldMod
	seen := map[string]bool{}
	for _, m := range list {
		if !m.Enabled || m.ID == "" || m.Environment == "client" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		x := WorldMod{ID: m.ID, Name: cmp.Or(m.Name, m.ID)}
		if path := a.modMgr.ResolveJarPath(dir, m.FileName); path != "" {
			x.Blocks = blockinfo.AddsBlocks(path)
		}
		out = append(out, x)
	}
	return out
}

// WorldCheck — чи підійде світ цілі, до самого копіювання.
type WorldCheck struct {
	From WorldSide `json:"from"`
	To   WorldSide `json:"to"`
	// Version: "" — та сама, "older" — світ оновиться, "newer" — світ новіший за гру (може не відкритись), "unknown".
	Version string `json:"version"`
	// Loader — світ із модами, а ціль на іншому лоадері.
	Loader  bool       `json:"loader"`
	Missing []WorldMod `json:"missing"` // моди джерела, яких немає в цілі
	Extra   int        `json:"extra"`   // модів, які є лише в цілі
	Shared  int        `json:"shared"`
	// Name — вільна назва теки для копії.
	Name string `json:"name"`
}

// WorldSide — звідки або куди.
type WorldSide struct {
	Name   string `json:"name"`
	MC     string `json:"mc"`
	Loader string `json:"loader,omitempty"`
}

// compareMC порівнює версії гри за числами: 1.9 < 1.20.1 < 26.3. ok=false — снапшот або невідомий запис.
func compareMC(x, y string) (int, bool) {
	parse := func(s string) ([]int, bool) {
		var out []int
		for _, p := range strings.Split(s, ".") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil, false
			}
			out = append(out, n)
		}
		return out, len(out) >= 2
	}
	a, okA := parse(x)
	b, okB := parse(y)
	if !okA || !okB {
		return 0, false
	}
	for len(a) < len(b) {
		a = append(a, 0)
	}
	for len(b) < len(a) {
		b = append(b, 0)
	}
	return slices.Compare(a, b), true
}

func plainLoader(l string) string {
	switch l = strings.ToLower(l); l {
	case "", "vanilla", "paper", "purpur", "spigot", "bukkit", "folia", "pufferfish":
		return ""
	case "quilt":
		return "fabric"
	}
	return l
}

func (a *App) checkWorld(from WorldSide, worldVersion string, mods []WorldMod, kind, id string) (WorldCheck, error) {
	c := WorldCheck{From: from, Missing: []WorldMod{}}
	if _, err := a.worldTargetFor(kind, id); err != nil {
		return c, err
	}
	c.To.Name, c.To.MC, c.To.Loader, _ = a.worldOwner(kind, id)
	if n, ok := compareMC(cmp.Or(worldVersion, from.MC), c.To.MC); !ok {
		if cmp.Or(worldVersion, from.MC) != c.To.MC {
			c.Version = "unknown"
		}
	} else if n < 0 {
		c.Version = "older"
	} else if n > 0 {
		c.Version = "newer"
	}
	have := map[string]bool{}
	for _, m := range a.worldMods(kind, id) {
		have[m.ID] = true
	}
	for _, m := range mods {
		if have[m.ID] {
			c.Shared++
			delete(have, m.ID)
		} else {
			c.Missing = append(c.Missing, m)
		}
	}
	c.Extra = len(have)
	slices.SortStableFunc(c.Missing, func(x, y WorldMod) int {
		if x.Blocks != y.Blocks {
			if x.Blocks {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	c.Loader = len(mods) > 0 && plainLoader(from.Loader) != plainLoader(c.To.Loader)
	return c, nil
}

// CheckWorldCopy порівнює версії й моди перед копіюванням світу.
func (a *App) CheckWorldCopy(fromKind, fromID, world, kind, id string) (WorldCheck, error) {
	_, w, err := a.worldFor(fromKind, fromID, world)
	if err != nil {
		return WorldCheck{}, err
	}
	info, err := w.ReadInfo()
	if err != nil {
		return WorldCheck{}, fmt.Errorf("level.dat не читається: %w", err)
	}
	var side WorldSide
	side.Name, side.MC, side.Loader, _ = a.worldOwner(fromKind, fromID)
	c, err := a.checkWorld(side, info.Version, a.worldMods(fromKind, fromID), kind, id)
	if err == nil {
		c.Name = a.freeWorldName(kind, id, cmp.Or(info.LevelName, world))
	}
	return c, err
}

var translit = strings.NewReplacer("а", "a", "б", "b", "в", "v", "г", "h", "ґ", "g", "д", "d", "е", "e", "є", "ie", "ж", "zh", "з", "z", "и", "y", "і", "i",
	"ї", "i", "й", "i", "к", "k", "л", "l", "м", "m", "н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u", "ф", "f", "х", "kh", "ц", "ts",
	"ч", "ch", "ш", "sh", "щ", "shch", "ь", "", "ю", "iu", "я", "ia", "'", "", "’", "", "ы", "y", "э", "e", "ё", "e", "ъ", "")

// freeWorldName — назва теки латиницею, якої ще немає (сервери не розуміють кирилиці в level-name).
func (a *App) freeWorldName(kind, id, title string) string {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, r := range title {
		low := strings.ToLower(string(r))
		s := translit.Replace(low)
		if low != string(r) && s != "" {
			s = strings.ToUpper(s[:1]) + s[1:]
		}
		b.WriteString(s)
	}
	return servers.FreeWorldName(t.Root, b.String())
}

// CopyWorldTo копіює світ в іншу збірку чи сервер. Оригінал лише читається.
func (a *App) CopyWorldTo(fromKind, fromID, world, kind, id, name string) (servers.WorldInfo, error) {
	_, w, err := a.worldFor(fromKind, fromID, world)
	if err != nil {
		return servers.WorldInfo{}, err
	}
	if err := a.worldFree(fromKind, fromID, w); err != nil {
		return servers.WorldInfo{}, fmt.Errorf("світ зараз використовується, копія вийшла б пошкодженою: %w", err)
	}
	return a.importWorldDir(kind, id, w.Dir, name)
}

func (a *App) importWorldDir(kind, id, dir, name string) (servers.WorldInfo, error) {
	if kind == worldKindServer {
		return a.srvAPI.ImportWorld(id, dir, name)
	}
	return a.ImportPackWorld(id, dir, name)
}

// ── Хмара: огляд і відновлення ──────────────────────────────

// CloudOverviewItem — копія збірки, сервера чи світу.
type CloudOverviewItem struct {
	cloud.BuildInfo
	LocalID string `json:"localId,omitempty"` // та сама збірка чи сервер на цьому ПК
	Locals  int    `json:"locals"`            // скільки їх тут прив'язано до цієї копії
	// OwnerID — збірка чи сервер, звідки світ, якщо вони ще є на цьому ПК.
	OwnerID string `json:"ownerId,omitempty"`
	// Busy — ПК, який зараз відправляє цю копію.
	Busy string `json:"busy,omitempty"`
}

// CloudOverview — усе, що лаунчер тримає на Диску акаунта.
type CloudOverview struct {
	Account string              `json:"account"`
	Limit   int64               `json:"limit"`
	Used    int64               `json:"used"`
	Ours    int64               `json:"ours"`
	Items   []CloudOverviewItem `json:"items"`
}

// GetCloudOverview читає місце на Диску і всі копії одним запитом.
func (a *App) GetCloudOverview(accountID string) (CloudOverview, error) {
	v := CloudOverview{Items: []CloudOverviewItem{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	repo, account, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return v, cloudErr(err)
	}
	v.Account = account
	var wg sync.WaitGroup
	var quotaErr, useErr error
	var builds []cloud.BuildInfo
	wg.Go(func() {
		q, err := repo.Quota(ctx)
		v.Limit, v.Used, quotaErr = q.Limit, q.Used, err
	})
	wg.Go(func() { v.Ours, builds, useErr = repo.Usage(ctx) })
	wg.Wait()
	if err := errors.Join(quotaErr, useErr); err != nil {
		return v, cloudErr(cmp.Or(useErr, quotaErr))
	}
	local, count := a.cloudLocals(account)
	sent := a.sentWorldOwners()
	busy := a.markBusyEntries(ctx, repo, builds)
	for _, b := range builds {
		it := CloudOverviewItem{BuildInfo: b, LocalID: local[b.ID], Locals: count[b.ID], Busy: busy[b.ID]}
		if b.Kind == cloud.KindWorld {
			owner := b.Meta["owner"]
			if name, _, _, _ := a.worldOwner(b.Meta["ownerKind"], owner); owner != "" && name != "" {
				it.OwnerID = owner
			} else {
				it.OwnerID = local[b.Meta["ownerCloud"]]
			}
			// Старі копії могли не мати назви власника: цей ПК сам пам'ятає, звідки відправляв світ.
			if from, ok := sent[b.ID]; ok {
				it.OwnerID = from[1]
				meta := maps.Clone(b.Meta)
				if meta == nil {
					meta = map[string]string{}
				}
				meta["ownerKind"] = from[0]
				meta["ownerName"], _, _, _ = a.worldOwner(from[0], from[1])
				it.Meta = meta
			}
		}
		v.Items = append(v.Items, it)
	}
	return v, nil
}

// sentWorldOwners — з якої збірки чи сервера цього ПК відправлена кожна копія світу: cloudId -> {kind, id}.
func (a *App) sentWorldOwners() map[string][2]string {
	out := map[string][2]string{}
	add := func(kind, id string) {
		t, err := a.worldTargetFor(kind, id)
		if err != nil {
			return
		}
		for _, w := range loadCloudWorlds(t.Settings) {
			for _, past := range w.Past {
				out[past.CloudID] = [2]string{kind, id}
			}
			out[w.CloudID] = [2]string{kind, id}
		}
	}
	if a.customPacks != nil {
		for _, p := range a.customPacks.List() {
			add(worldKindPack, p.ID)
		}
	}
	if a.srvAPI != nil {
		for id := range a.srvAPI.Store().LoadAll() {
			add(worldKindServer, id)
		}
	}
	delete(out, "")
	return out
}

// CloudItemHistory — усі збережені стани копії, нові першими.
func (a *App) CloudItemHistory(accountID, cloudID string) ([]cloud.HistoryEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return nil, cloudErr(err)
	}
	h, err := repo.History(ctx, cloudID)
	if err != nil {
		return nil, cloudErr(err)
	}
	return append([]cloud.HistoryEntry{}, h...), nil
}

// CloudDeleteVersion прибирає один стан копії; останній — разом із копією.
func (a *App) CloudDeleteVersion(accountID, cloudID, snapshot string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return cloudErr(err)
	}
	_, err = repo.DeleteSnapshot(ctx, cloudID, snapshot)
	a.emit("cloud:changed", nil)
	return cloudErr(err)
}

func (a *App) cloudWorldItem(ctx context.Context, accountID, cloudID, snapshot string) (*cloud.Repo, *cloud.Snapshot, error) {
	repo, _, err := a.cloudRepo(ctx, accountID)
	if err != nil {
		return nil, nil, cloudErr(err)
	}
	if snapshot == "" {
		head, err := repo.Latest(ctx, cloudID)
		if err != nil {
			return nil, nil, cloudErr(err)
		}
		if head == nil {
			return nil, nil, cloud.ErrNotFound
		}
		snapshot = head.Snapshot
	}
	snap, err := repo.Snapshot(ctx, cloudID, snapshot)
	if err != nil {
		return nil, nil, cloudErr(err)
	}
	if snap.Kind != cloud.KindWorld {
		return nil, nil, errors.New("це не копія світу")
	}
	return repo, snap, nil
}

// CheckCloudWorld порівнює світ із хмари з ціллю.
func (a *App) CheckCloudWorld(accountID, cloudID, snapshot, kind, id string) (WorldCheck, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, snap, err := a.cloudWorldItem(ctx, accountID, cloudID, snapshot)
	if err != nil {
		return WorldCheck{}, err
	}
	var mods []WorldMod
	for _, m := range strings.Split(snap.Meta["mods"], ",") {
		if m != "" {
			mods = append(mods, WorldMod{ID: m, Name: m})
		}
	}
	c, err := a.checkWorld(WorldSide{snap.Meta["ownerName"], snap.Meta["mc"], snap.Meta["loader"]}, snap.Meta["gameVersion"], mods, kind, id)
	if err == nil {
		c.Name = a.freeWorldName(kind, id, cmp.Or(snap.Meta["levelName"], snap.Name))
	}
	return c, err
}

// ImportCloudWorld скачує світ із хмари в будь-яку збірку чи сервер.
func (a *App) ImportCloudWorld(accountID, cloudID, snapshot, kind, id, name string) (servers.WorldInfo, error) {
	var none servers.WorldInfo
	if _, err := a.worldTargetFor(kind, id); err != nil {
		return none, err
	}
	ctx, done, err := startJob("install/" + cloudID)
	if err != nil {
		return none, err
	}
	defer done()
	repo, snap, err := a.cloudWorldItem(ctx, accountID, cloudID, snapshot)
	if err != nil {
		return none, err
	}
	// Скачане лишається після обриву: повтор продовжить з того самого місця.
	tmp := filepath.Join(a.cloudDir(), "world-import", snap.ID)
	total, got := snap.Size(), int64(0)
	for _, f := range snap.Files {
		if strings.HasPrefix(f.Path, "@") {
			continue
		}
		if err := repo.Fetch(ctx, f, filepath.Join(tmp, filepath.FromSlash(f.Path))); err != nil {
			return none, cloudErr(err)
		}
		got += f.Size
		a.cloudProgress("install", cloudID, "download", got, total)
	}
	info, err := a.importWorldDir(kind, id, tmp, name)
	if err != nil {
		return none, err
	}
	_ = safedel.RemoveAll(tmp)
	a.cloudProgress("install", cloudID, "done", 1, 1)
	return info, nil
}
