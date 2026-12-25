package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/safedel"
	shsync "shaurma-launcher-backend/internal/sync"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldedit"
	"shaurma-launcher-backend/internal/worldparts"
)

// Редактор світу: кожна правка збирається окремо, застосовується разом із точкою скасування і лише тоді,
// коли світ ніхто не тримає відкритим.

// worldFor — тека світу збірки чи сервера.
func (a *App) worldFor(kind, id, world string) (worldbackup.Target, worldedit.World, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return t, worldedit.World{}, err
	}
	if err := worldbackup.CheckName(world); err != nil {
		return t, worldedit.World{}, err
	}
	dir, err := shsync.SafeJoin(t.Root, world)
	if err != nil {
		return t, worldedit.World{}, err
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return t, worldedit.World{}, fmt.Errorf("світ «%s» не знайдено", world)
	}
	return t, worldedit.World{Dir: dir}, nil
}

// worldFree — помилка, якщо світ зараз відкритий у грі.
func (a *App) worldFree(kind, id string, w worldedit.World) error {
	if a.worldsRunning(kind, id) {
		if kind == worldKindServer {
			return errors.New("сервер працює: зупиніть його, щоб змінювати світ")
		}
		return errors.New("гра запущена: закрийте її, щоб змінювати світ")
	}
	root := filepath.Dir(w.Dir)
	for _, part := range append(worldparts.Companions(root, filepath.Base(w.Dir)), filepath.Base(w.Dir)) {
		if worldedit.InUse(filepath.Join(root, part)) {
			return errors.New("світ відкритий в іншій програмі: закрийте її, щоб змінювати світ")
		}
	}
	return nil
}

// editRoot — відносно чого записуються правки: сам світ, а якщо Незер і Край лежать поруч (Paper) — їхня спільна тека.
func editRoot(w worldedit.World, split bool) string {
	if split {
		return filepath.Dir(w.Dir)
	}
	return w.Dir
}

func undoRootFor(t worldbackup.Target, world string) string {
	return filepath.Join(t.Settings, ".shaurma", "world-undo", worldbackup.SafeSegment(world))
}

// Скільки останніх правок одного світу можна скасувати.
const worldUndoKeep = 15

type fileStamp struct {
	Size int64 `json:"s"`
	Mod  int64 `json:"m"` // 0 — файлу немає
}

func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{st.Size(), st.ModTime().UnixNano()}
}

// worldEditNote — що зробила правка; лежить поруч із точкою скасування.
type worldEditNote struct {
	Op     string            `json:"op"`
	Args   map[string]string `json:"args,omitempty"`
	Chunks int               `json:"chunks,omitempty"`
	Blocks int64             `json:"blocks,omitempty"`
	// Split — шляхи рахуються від теки, де лежить світ, а не від самого світу.
	Split bool `json:"split,omitempty"`
	// Before і After — позначки файлів до й після правки: за ними видно, чи змінювала світ гра.
	Before map[string]fileStamp `json:"before"`
	After  map[string]fileStamp `json:"after"`
}

// WorldEditResult — підсумок правки.
type WorldEditResult struct {
	UndoID string `json:"undoId"`
	Chunks int    `json:"chunks"`
	Blocks int64  `json:"blocks"`
	Files  int    `json:"files"`
}

// recoverEdit завершує відкат правки, обірваної вимкненням ПК.
func recoverEdit(w worldedit.World, undoRoot string) error {
	// Нотатка пишеться після правки, тож у обірваної її немає: чи світ розділений, видно з самих тек.
	split := len(worldparts.Companions(filepath.Dir(w.Dir), filepath.Base(w.Dir))) > 0
	return cloud.Recover(editRoot(w, split), undoRoot)
}

func (a *App) worldJob(kind, id, world, stage string, done, total int) {
	a.emit("world:job", map[string]any{"kind": kind, "id": id, "world": world, "stage": stage, "done": done, "total": total})
}

// editWorld збирає правку, робить копію світу (якщо треба) і застосовує все разом.
func (a *App) editWorld(kind, id, world string, backup bool, note worldEditNote, build func(w worldedit.World, s *worldedit.Stage) error) (WorldEditResult, error) {
	var none WorldEditResult
	t, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return none, err
	}
	if err := a.worldFree(kind, id, w); err != nil {
		return none, err
	}
	defer a.worldJob(kind, id, world, "done", 1, 1)
	if backup {
		last := -1
		if _, err := t.Backup(world, worldbackup.KindManual, func(done, total int) {
			if pct := done * 100 / max(total, 1); pct != last {
				last = pct
				a.worldJob(kind, id, world, "backup", pct, 100)
			}
		}); err != nil {
			return none, fmt.Errorf("копію світу не зроблено, тому його не змінено: %w", err)
		}
	}
	defer t.Lock(world)()
	undoRoot := undoRootFor(t, world)
	if err := recoverEdit(w, undoRoot); err != nil {
		return none, fmt.Errorf("не вдалося завершити попередню правку: %w", err)
	}
	if err := os.MkdirAll(undoRoot, 0o755); err != nil {
		return none, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(undoRoot), ".stage-")
	if err != nil {
		return none, err
	}
	defer func() { _ = safedel.RemoveAll(dir) }()
	a.worldJob(kind, id, world, "prepare", 0, 0)
	stage := &worldedit.Stage{Dir: dir}
	if err := build(w, stage); err != nil {
		return none, err
	}
	if len(stage.Writes) == 0 {
		return none, errors.New("тут нічого змінювати")
	}
	note.Split = len(worldparts.Companions(filepath.Dir(w.Dir), filepath.Base(w.Dir))) > 0
	root := editRoot(w, note.Split)
	if note.Split {
		for i, x := range stage.Writes {
			stage.Writes[i].Path = path.Join(filepath.Base(w.Dir), x.Path)
		}
	}
	var need int64
	writes := make([]cloud.Write, len(stage.Writes))
	for i, x := range stage.Writes {
		writes[i] = cloud.Write{Path: x.Path, From: x.From}
		need += stampOf(filepath.Join(root, filepath.FromSlash(x.Path))).Size
		if x.From != "" {
			need += stampOf(x.From).Size
		}
	}
	if free := shareFreeSpace(undoRoot); free > 0 && free < need+(64<<20) {
		return none, errors.New("на диску замало місця, щоб безпечно змінити світ")
	}
	// Поки збиралась правка, гравець міг запустити гру.
	if err := a.worldFree(kind, id, w); err != nil {
		return none, err
	}
	a.worldJob(kind, id, world, "apply", 0, 0)
	note.Before = map[string]fileStamp{}
	for _, x := range stage.Writes {
		note.Before[x.Path] = stampOf(filepath.Join(root, filepath.FromSlash(x.Path)))
	}
	undoID, err := cloud.Apply(root, undoRoot, writes)
	if err != nil {
		return none, fmt.Errorf("світ не змінено: %w", err)
	}
	note.Chunks, note.Blocks, note.After = stage.Chunks, stage.Blocks, map[string]fileStamp{}
	for _, x := range stage.Writes {
		note.After[x.Path] = stampOf(filepath.Join(root, filepath.FromSlash(x.Path)))
	}
	_ = atomicfile.WriteJSONAtomic(filepath.Join(undoRoot, undoID, "edit.json"), note)
	for i, p := range cloud.UndoPoints(undoRoot) {
		if i >= worldUndoKeep {
			_ = safedel.RemoveAll(filepath.Join(undoRoot, p.ID))
		}
	}
	a.emit("world:edited", map[string]any{"kind": kind, "id": id, "world": world})
	return WorldEditResult{UndoID: undoID, Chunks: stage.Chunks, Blocks: stage.Blocks, Files: len(writes)}, nil
}

// WorldUndoPoint — правка, яку можна скасувати.
type WorldUndoPoint struct {
	ID     string            `json:"id"`
	At     time.Time         `json:"at"`
	Op     string            `json:"op"`
	Args   map[string]string `json:"args,omitempty"`
	Chunks int               `json:"chunks"`
	Blocks int64             `json:"blocks"`
	// Played — світ після правки змінювала гра: скасування поверне ці місця до стану перед правкою.
	Played bool `json:"played"`
}

func readEditNote(undoRoot, id string) worldEditNote {
	var n worldEditNote
	if data, err := os.ReadFile(filepath.Join(undoRoot, id, "edit.json")); err == nil {
		_ = json.Unmarshal(data, &n)
	}
	return n
}

// playedMarks — для кожної правки (нові першими): чи змінював її файли хтось, крім новіших правок лаунчера.
func playedMarks(w worldedit.World, notes []worldEditNote) []bool {
	out := make([]bool, len(notes))
	now := map[string]fileStamp{}
	for i, n := range notes {
		for p, want := range n.After {
			cur, ok := now[p]
			if !ok {
				cur = stampOf(filepath.Join(editRoot(w, n.Split), filepath.FromSlash(p)))
			}
			out[i] = out[i] || cur != want
			now[p] = n.Before[p]
		}
	}
	return out
}

func editNotes(root string, points []cloud.UndoPoint) []worldEditNote {
	out := make([]worldEditNote, len(points))
	for i, p := range points {
		out[i] = readEditNote(root, p.ID)
	}
	return out
}

// WorldUndoList — останні правки світу, нові першими.
func (a *App) WorldUndoList(kind, id, world string) ([]WorldUndoPoint, error) {
	t, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	root := undoRootFor(t, world)
	out := []WorldUndoPoint{}
	points := cloud.UndoPoints(root)
	notes := editNotes(root, points)
	played := playedMarks(w, notes)
	for i, p := range points {
		n := notes[i]
		if n.Op == "" {
			continue
		}
		out = append(out, WorldUndoPoint{ID: p.ID, At: p.At, Op: n.Op, Args: n.Args, Chunks: n.Chunks, Blocks: n.Blocks, Played: played[i]})
	}
	return out, nil
}

// WorldUndo скасовує останню правку. force — навіть якщо після неї у світі вже грали.
func (a *App) WorldUndo(kind, id, world, undoID string, force bool) error {
	t, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return err
	}
	if err := a.worldFree(kind, id, w); err != nil {
		return err
	}
	defer t.Lock(world)()
	root := undoRootFor(t, world)
	points := cloud.UndoPoints(root)
	// Правки накладаються одна на одну, тому скасовуються лише з кінця.
	if len(points) == 0 || points[0].ID != undoID {
		return errors.New("спершу скасуйте новіші правки")
	}
	notes := editNotes(root, points)
	if !force && playedMarks(w, notes)[0] {
		return errors.New("після цієї правки у світі вже грали")
	}
	if err := cloud.Undo(editRoot(w, notes[0].Split), root, undoID); err != nil {
		return err
	}
	// Повернені файли мають новий час: старіша правка, що лишила їх саме такими, має це знати.
	if len(points) > 1 {
		older := notes[1]
		for p := range older.After {
			if before, ok := notes[0].Before[p]; ok && before == older.After[p] {
				older.After[p] = stampOf(filepath.Join(editRoot(w, older.Split), filepath.FromSlash(p)))
			}
		}
		_ = atomicfile.WriteJSONAtomic(filepath.Join(root, points[1].ID, "edit.json"), older)
	}
	a.emit("world:edited", map[string]any{"kind": kind, "id": id, "world": world})
	return nil
}

// ── Довідник блоків ─────────────────────────────────────────

type catalogEntry struct {
	sign string
	cat  *blockinfo.Catalog
}

var worldCatalogs struct {
	mu sync.Mutex
	m  map[string]catalogEntry
}

func (a *App) worldOwner(kind, id string) (name, mc, loader, loaderVersion string) {
	if kind == worldKindServer {
		if srv, err := a.srvAPI.Store().Get(id); err == nil {
			return srv.Name, srv.MCVersion, string(srv.Core), srv.LoaderVer
		}
		return "", "", "", ""
	}
	return a.packDeepMeta(id)
}

// ownerMods — увімкнені моди збірки чи сервера.
func (a *App) ownerMods(kind, id string) []blockinfo.Mod {
	dir := ""
	mgr := a.modMgr
	if kind == worldKindServer {
		srv, err := a.srvAPI.Store().Get(id)
		if err != nil {
			return nil
		}
		dir = filepath.Join(srv.Dir, "mods")
	} else {
		dir = a.instanceModsDir(id)
	}
	list, err := mgr.ScanModsFull(dir)
	if err != nil {
		return nil
	}
	out := a.bakerMods(kind, id)
	for _, m := range list {
		if !m.Enabled {
			continue
		}
		if path := mgr.ResolveJarPath(dir, m.FileName); path != "" {
			out = append(out, blockinfo.Mod{Path: path, ID: m.ID, Name: m.Name})
		}
	}
	return out
}

type bakerEntry struct {
	at   time.Time
	mods []blockinfo.Mod
}

var bakerCache sync.Map // kind/id -> bakerEntry

func (a *App) worldGameDir(kind, id string) string {
	if kind == worldKindServer {
		if srv, err := a.srvAPI.Store().Get(id); err == nil {
			return srv.Dir
		}
		return ""
	}
	return a.gameDir(id)
}

// bakerMods — запечені карти Shaurma Baker: власні й ті, що потрібні світам, але лежать в іншій збірці.
// У сервера вигляду блоків немає ніколи, а варіант міг отримати світ без теки карти.
func (a *App) bakerMods(kind, id string) []blockinfo.Mod {
	key := kind + "/" + id
	if e, ok := bakerCache.Load(key); ok && time.Since(e.(bakerEntry).at) < 10*time.Second {
		return slices.Clone(e.(bakerEntry).mods)
	}
	zips := blockinfo.BakerZips(a.worldGameDir(kind, id))
	if t, err := a.worldTargetFor(kind, id); err == nil {
		entries, _ := os.ReadDir(t.Root)
		for _, e := range entries {
			name := ""
			if e.IsDir() {
				name = blockinfo.BakerWorld(filepath.Join(t.Root, e.Name()))
			}
			if name == "" || zips[name] != "" {
				continue
			}
			if dir := a.findBakerMap(name); dir != "" {
				zips[name] = filepath.Join(dir, "resources.zip")
			}
		}
	}
	var out []blockinfo.Mod
	for _, name := range slices.Sorted(maps.Keys(zips)) {
		out = append(out, blockinfo.BakerMod(name, zips[name]))
	}
	bakerCache.Store(key, bakerEntry{time.Now(), out})
	return slices.Clone(out)
}

// findBakerMap шукає теку карти серед збірок цього ПК.
func (a *App) findBakerMap(name string) string {
	if a.customPacks == nil {
		return ""
	}
	for _, p := range a.customPacks.List() {
		dir := blockinfo.BakerMapDir(a.gameDir(p.ID), name)
		if st, err := os.Stat(filepath.Join(dir, "resources.zip")); err == nil && st.Mode().IsRegular() {
			return dir
		}
	}
	return ""
}

// bringBakerMap кладе у збірку теку карти, без якої запечений світ відкриється без текстур.
func (a *App) bringBakerMap(packID, worldDir string) error {
	name := blockinfo.BakerWorld(worldDir)
	if name == "" {
		return nil
	}
	dst := blockinfo.BakerMapDir(a.gameDir(packID), name)
	if pathExists(dst) {
		return nil
	}
	src := a.findBakerMap(name)
	if src == "" {
		return nil
	}
	tmp := dst + ".part"
	_ = safedel.RemoveAll(tmp)
	if _, err := export.CopySelected(src, tmp, nil, nil, nil); err != nil {
		_ = safedel.RemoveAll(tmp)
		return fmt.Errorf("вигляд блоків Shaurma Baker не скопійовано: %w", err)
	}
	bakerCache.Clear()
	return os.Rename(tmp, dst)
}

// clientJars — клієнтські jar встановлених версій гри, нещодавні першими.
func (a *App) clientJars() []string {
	root := filepath.Join(a.cfg.Dir(), "minecraft", "versions")
	entries, _ := os.ReadDir(root)
	type jar struct {
		path string
		mod  int64
	}
	var list []jar
	for _, e := range entries {
		p := filepath.Join(root, e.Name(), e.Name()+".jar")
		if st, err := os.Stat(p); err == nil && st.Size() > 5<<20 {
			list = append(list, jar{p, st.ModTime().Unix()})
		}
	}
	slices.SortStableFunc(list, func(x, y jar) int { return int(y.mod - x.mod) })
	out := make([]string, len(list))
	for i, j := range list {
		out[i] = j.path
	}
	return out
}

// clientJar — jar ванілі для кольорів і назв; exact — саме цієї версії.
func (a *App) clientJar(mc string) (string, bool) {
	exact := filepath.Join(a.cfg.Dir(), "minecraft", "versions", mc, mc+".jar")
	if mc != "" {
		if st, err := os.Stat(exact); err == nil && st.Size() > 1<<20 {
			return exact, true
		}
	}
	if list := a.clientJars(); len(list) > 0 {
		return list[0], false
	}
	return "", false
}

var structureIconsMu sync.Mutex

// StructureIcons — мініатюри структур, намальовані з моделей встановленої у гравця гри; чого намалювати не вдалось,
// те лишається значком із гри. У лаунчер ці картинки не вкладені, бо належать Mojang.
func (a *App) StructureIcons() map[string]string {
	jars := a.clientJars()
	jars = jars[:min(len(jars), 12)]
	if len(jars) == 0 {
		return map[string]string{}
	}
	structureIconsMu.Lock()
	defer structureIconsMu.Unlock()
	var b strings.Builder
	fmt.Fprint(&b, blockinfo.PhotoVersion)
	for _, j := range jars {
		st := stampOf(j)
		fmt.Fprintf(&b, "\n%s %d %d", j, st.Size, st.Mod)
	}
	type cached struct {
		Sign  string            `json:"sign"`
		Icons map[string]string `json:"icons"`
	}
	sign := cloud.HashBytes([]byte(b.String()))
	file := filepath.Join(a.cfg.CacheDir(), "structure-icons.json")
	var c cached
	if raw, err := os.ReadFile(file); err == nil && json.Unmarshal(raw, &c) == nil && c.Sign == sign && len(c.Icons) > 0 {
		return c.Icons
	}
	c = cached{sign, blockinfo.StructureIcons(jars)}
	for set, url := range blockinfo.StructurePhotos(jars) {
		c.Icons[set] = url
	}
	if os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		_ = atomicfile.WriteJSONAtomic(file, c)
	}
	return c.Icons
}

func (a *App) blockCatalog(kind, id string) (*blockinfo.Catalog, string) {
	_, mc, _, _ := a.worldOwner(kind, id)
	mods := a.ownerMods(kind, id)
	jar, exact := a.clientJar(mc)
	var b strings.Builder
	b.WriteString(jar)
	for _, m := range mods {
		st := stampOf(m.Path)
		fmt.Fprintf(&b, "\n%s %d %d", m.Path, st.Size, st.Mod)
	}
	sign := cloud.HashBytes([]byte(b.String()))[:10]
	key := kind + "/" + id
	worldCatalogs.mu.Lock()
	defer worldCatalogs.mu.Unlock()
	if e, ok := worldCatalogs.m[key]; ok && e.sign == sign {
		return e.cat, sign
	}
	blockinfo.IndexDir = filepath.Join(a.cfg.CacheDir(), "jar-index")
	cat := blockinfo.NewCatalog(jar, exact, filepath.Join(a.cfg.Dir(), "minecraft", "assets"), mods, func(done, total int) {
		a.emit("world:map-progress", map[string]any{"kind": kind, "id": id, "done": done, "total": total})
	})
	if worldCatalogs.m == nil || len(worldCatalogs.m) > 4 {
		worldCatalogs.m = map[string]catalogEntry{}
	}
	worldCatalogs.m[key] = catalogEntry{sign, cat}
	return cat, sign
}

func uiLang(lang string) string {
	if lang == "uk" {
		return "uk"
	}
	return "en"
}

// WorldTexts — назви правил гри й біомів мовою лаунчера.
func (a *App) WorldTexts(kind, id, lang string) map[string]string {
	cat, _ := a.blockCatalog(kind, id)
	return cat.Texts(uiLang(lang), "gamerule.", "biome.")
}

// ── Правки карти ────────────────────────────────────────────

// WorldChunkEdit — дія інструмента карти.
type WorldChunkEdit struct {
	Kind   string   `json:"kind"`
	ID     string   `json:"id"`
	World  string   `json:"world"`
	Dim    string   `json:"dim"`
	Op     string   `json:"op"`   // delete | clear | swap | biome
	Unit   string   `json:"unit"` // chunk | region
	Items  [][2]int `json:"items"`
	To     [2]int   `json:"to"`
	Biome  string   `json:"biome,omitempty"`
	Backup bool     `json:"backup"`
}

const maxEditItems = 20_000

// WorldEditChunks виконує дію над чанками чи регіонами.
func (a *App) WorldEditChunks(q WorldChunkEdit) (WorldEditResult, error) {
	if q.Unit == "dim" {
		q.Items = [][2]int{{}}
	}
	if len(q.Items) == 0 || len(q.Items) > maxEditItems {
		return WorldEditResult{}, errors.New("виберіть, що змінити")
	}
	items := make([]anvil.Pos, len(q.Items))
	for i, x := range q.Items {
		items[i] = anvil.Pos{X: x[0], Z: x[1]}
	}
	note := worldEditNote{Op: q.Unit + "-" + q.Op, Args: map[string]string{"n": fmt.Sprint(len(items)), "x": fmt.Sprint(items[0].X), "z": fmt.Sprint(items[0].Z),
		"toX": fmt.Sprint(q.To[0]), "toZ": fmt.Sprint(q.To[1]), "dim": q.Dim}}
	if q.Op == "biome" {
		if !a.knownBiome(q.Kind, q.ID, q.World, q.Biome) {
			return WorldEditResult{}, errors.New("такого біома немає ні в грі, ні в модах")
		}
		note.Args["biome"] = q.Biome
	}
	return a.editWorld(q.Kind, q.ID, q.World, q.Backup, note, func(w worldedit.World, s *worldedit.Stage) error {
		d, err := w.Dim(q.Dim)
		if err != nil {
			return err
		}
		if note.Op == "dim-delete" {
			return w.DeleteDim(s, d)
		}
		to := anvil.Pos{X: q.To[0], Z: q.To[1]}
		ctx := context.Background()
		switch note.Op {
		case "chunk-delete":
			return w.DeleteChunks(s, d, items)
		case "region-delete":
			for _, r := range items {
				if err := w.DeleteRegion(s, d, r); err != nil {
					return err
				}
			}
			return nil
		case "chunk-clear":
			return w.ClearChunks(s, d, items)
		case "region-clear":
			for _, r := range items {
				if err := w.ClearChunks(s, d, worldedit.RegionChunks(r)); err != nil {
					return err
				}
			}
			return nil
		case "chunk-biome":
			return w.SetBiome(s, d, items, q.Biome)
		case "region-biome":
			for _, r := range items {
				if err := w.SetBiome(s, d, worldedit.RegionChunks(r), q.Biome); err != nil {
					return err
				}
			}
			return nil
		case "chunk-swap":
			return w.SwapChunks(s, d, items[0], to)
		case "region-swap":
			return w.SwapRegions(ctx, s, d, items[0], to)
		}
		return fmt.Errorf("невідома дія: %s", note.Op)
	})
}

// ── Блоки світу ─────────────────────────────────────────────

// WorldBlock — рядок переліку блоків.
type WorldBlock struct {
	blockinfo.Block
	Count int64            `json:"count"`
	Dims  map[string]int64 `json:"dims"`
}

// WorldBlocksView — усі блоки світу.
type WorldBlocksView struct {
	Blocks []WorldBlock `json:"blocks"`
	Total  int64        `json:"total"`
	Chunks int          `json:"chunks"`
	Broken int          `json:"broken"`
	// CanReplace — формат світу дозволяє заміну блоків (1.13+).
	CanReplace bool `json:"canReplace"`
}

func (a *App) blockJobKey(kind, id, world string) string {
	return "blocks/" + kind + "/" + id + "/" + world
}

// ScanWorldBlocks рахує блоки в усіх вимірах; прогрес — "world:job" зі stage="blocks".
func (a *App) ScanWorldBlocks(kind, id, world, lang string) (WorldBlocksView, error) {
	view := WorldBlocksView{Blocks: []WorldBlock{}}
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return view, err
	}
	ctx, done, err := startJob(a.blockJobKey(kind, id, world))
	if err != nil {
		return view, err
	}
	defer done()
	type item struct {
		d   worldedit.Dim
		pos anvil.Pos
	}
	var todo []item
	for _, d := range w.Dims() {
		for _, p := range w.Regions(d) {
			todo = append(todo, item{d, p})
		}
	}
	sum := map[string]map[string]int64{}
	for i, x := range todo {
		c, err := a.countRegion(ctx, w, x.d, x.pos)
		if err != nil {
			if ctx.Err() != nil {
				return view, errors.New("перегляд скасовано")
			}
			view.Broken++
			continue
		}
		view.Chunks += c.Chunks
		view.Broken += c.Broken
		for id, n := range c.Blocks {
			if sum[id] == nil {
				sum[id] = map[string]int64{}
			}
			sum[id][x.d.ID] += n
		}
		a.worldJob(kind, id, world, "blocks", i+1, len(todo))
	}
	ids := make([]string, 0, len(sum))
	for id := range sum {
		ids = append(ids, id)
	}
	cat, _ := a.blockCatalog(kind, id)
	about := cat.Describe(ids, uiLang(lang))
	for id, dims := range sum {
		b := WorldBlock{Block: about[id], Dims: dims}
		for _, n := range dims {
			b.Count += n
		}
		view.Total += b.Count
		view.Blocks = append(view.Blocks, b)
	}
	slices.SortFunc(view.Blocks, func(x, y WorldBlock) int {
		if x.Count != y.Count {
			if x.Count > y.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	info, _ := w.ReadInfo()
	view.CanReplace = info.DataVersion >= 1451
	return view, nil
}

// CancelWorldBlocks зупиняє підрахунок.
func (a *App) CancelWorldBlocks(kind, id, world string) {
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cancel := cloudJobs.cancel[a.blockJobKey(kind, id, world)]; cancel != nil {
		cancel()
	}
}

// countRegion — підрахунок із кешем: незмінений регіон удруге не читається.
func (a *App) countRegion(ctx context.Context, w worldedit.World, d worldedit.Dim, pos anvil.Pos) (worldedit.Counts, error) {
	path := w.RegionPath(d, pos)
	file := filepath.Join(a.mapCacheDir(path), "blocks.json")
	type cached struct {
		Stamp fileStamp        `json:"stamp"`
		Data  worldedit.Counts `json:"data"`
	}
	st := stampOf(path)
	if raw, err := os.ReadFile(file); err == nil {
		var c cached
		if json.Unmarshal(raw, &c) == nil && c.Stamp == st && c.Data.Blocks != nil {
			return c.Data, nil
		}
	}
	c, err := w.CountRegion(ctx, d, pos)
	if err == nil {
		if os.MkdirAll(filepath.Dir(file), 0o755) == nil {
			_ = atomicfile.WriteJSONAtomic(file, cached{st, c})
		}
	}
	return c, err
}

// WorldBlockIcons — текстури блоків: ID -> data URL.
func (a *App) WorldBlockIcons(kind, id string, blocks []string) map[string]string {
	if len(blocks) > 400 {
		blocks = blocks[:400]
	}
	cat, _ := a.blockCatalog(kind, id)
	out := map[string]string{}
	for k, png := range cat.Icons(blocks) {
		out[k] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return out
}

// WorldBlockChoices — блоки, які можна поставити замість інших.
func (a *App) WorldBlockChoices(kind, id, query, lang string) []blockinfo.Block {
	cat, _ := a.blockCatalog(kind, id)
	q := strings.ToLower(strings.TrimSpace(query))
	all := cat.Blocks()
	about := cat.Describe(all, uiLang(lang))
	out := []blockinfo.Block{}
	type hit struct {
		b    blockinfo.Block
		rank int
	}
	var hits []hit
	for _, id := range all {
		b := about[id]
		title := strings.ToLower(b.Title)
		_, path, _ := strings.Cut(id, ":")
		switch {
		case q == "" && b.ModID != "minecraft":
		case strings.HasPrefix(title, q) || strings.HasPrefix(path, q):
			hits = append(hits, hit{b, 0})
		case strings.Contains(title, q) || strings.Contains(id, q):
			hits = append(hits, hit{b, 1})
		}
	}
	slices.SortStableFunc(hits, func(x, y hit) int {
		if x.rank != y.rank {
			return x.rank - y.rank
		}
		return len(x.b.Title) - len(y.b.Title)
	})
	for i, h := range hits {
		if i >= 60 {
			break
		}
		out = append(out, h.b)
	}
	return out
}

// WorldBlockPlaces — де у вимірі є блок.
type WorldBlockPlaces struct {
	Chunks []worldedit.Found `json:"chunks"`
	Total  int               `json:"total"`
}

// FindWorldBlock шукає чанки з блоком, найбагатші першими.
func (a *App) FindWorldBlock(kind, id, world, dim, block string) (WorldBlockPlaces, error) {
	out := WorldBlockPlaces{Chunks: []worldedit.Found{}}
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return out, err
	}
	d, err := w.Dim(dim)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	for _, pos := range w.Regions(d) {
		// Підрахунок уже відомий — порожні регіони не читаються вдруге.
		if c, err := a.countRegion(ctx, w, d, pos); err == nil && c.Blocks[block] == 0 {
			continue
		}
		f, err := w.FindBlock(ctx, d, pos, block)
		if err != nil {
			return out, err
		}
		out.Chunks = append(out.Chunks, f...)
	}
	out.Total = len(out.Chunks)
	slices.SortFunc(out.Chunks, func(x, y worldedit.Found) int { return int(y.N - x.N) })
	if len(out.Chunks) > 4000 {
		out.Chunks = out.Chunks[:4000]
	}
	return out, nil
}

// WorldReplaceRequest — заміна блоків. Dims порожній — у всіх вимірах.
type WorldReplaceRequest struct {
	Kind   string   `json:"kind"`
	ID     string   `json:"id"`
	World  string   `json:"world"`
	From   []string `json:"from"`
	To     string   `json:"to"`
	Dims   []string `json:"dims"`
	Backup bool     `json:"backup"`
}

// ReplaceWorldBlocks замінює блоки у світі.
func (a *App) ReplaceWorldBlocks(q WorldReplaceRequest) (WorldEditResult, error) {
	from := map[string]bool{}
	for _, b := range q.From {
		if b == "minecraft:air" || b == "minecraft:cave_air" || b == "minecraft:void_air" {
			return WorldEditResult{}, errors.New("повітря замінити не можна: воно заповнює весь світ")
		}
		if b != q.To {
			from[b] = true
		}
	}
	if len(from) == 0 {
		return WorldEditResult{}, errors.New("виберіть, що замінити")
	}
	if q.To != "minecraft:air" {
		cat, _ := a.blockCatalog(q.Kind, q.ID)
		if st, _ := cat.State(q.To); st != blockinfo.Known {
			return WorldEditResult{}, errors.New("такого блока немає ні в грі, ні в модах")
		}
	}
	note := worldEditNote{Op: "blocks", Args: map[string]string{"from": q.From[0], "n": fmt.Sprint(len(from)), "to": q.To}}
	return a.editWorld(q.Kind, q.ID, q.World, q.Backup, note, func(w worldedit.World, s *worldedit.Stage) error {
		for _, d := range w.Dims() {
			if len(q.Dims) > 0 && !slices.Contains(q.Dims, d.ID) {
				continue
			}
			var regs []anvil.Pos
			for _, pos := range w.Regions(d) {
				c, err := a.countRegion(context.Background(), w, d, pos)
				if err != nil {
					return err
				}
				for b := range from {
					if c.Blocks[b] > 0 {
						regs = append(regs, pos)
						break
					}
				}
			}
			if err := w.ReplaceBlocks(context.Background(), s, d, regs, nil, from, q.To, func(done, total int) {
				a.worldJob(q.Kind, q.ID, q.World, "replace", done, total)
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// ── Параметри й NBT ─────────────────────────────────────────

// WorldSettingsView — параметри світу для простого редактора.
type WorldSettingsView struct {
	Info   worldedit.Info    `json:"info"`
	Fields []worldedit.Field `json:"fields"`
}

// GetWorldSettings читає параметри світу.
func (a *App) GetWorldSettings(kind, id, world string) (WorldSettingsView, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return WorldSettingsView{}, err
	}
	f, err := w.Settings()
	if err != nil {
		return WorldSettingsView{}, fmt.Errorf("level.dat не читається: %w", err)
	}
	info, err := w.ReadInfo()
	return WorldSettingsView{info, f}, err
}

// SaveWorldSettings зберігає змінені параметри.
func (a *App) SaveWorldSettings(kind, id, world string, changes map[string]string, backup bool) (WorldEditResult, error) {
	return a.editWorld(kind, id, world, backup, worldEditNote{Op: "settings", Args: map[string]string{"n": fmt.Sprint(len(changes))}},
		func(w worldedit.World, s *worldedit.Stage) error { return w.SaveSettings(s, changes) })
}

type nbtSession struct {
	kind, id, world, path string
	doc                   *worldedit.Doc
	stamp                 fileStamp
	used                  time.Time
	mu                    sync.Mutex
}

var nbtSessions struct {
	mu sync.Mutex
	m  map[string]*nbtSession
}

// WorldNBTFiles — файли даних світу.
func (a *App) WorldNBTFiles(kind, id, world string) ([]worldedit.DatFile, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	return w.DatFiles(), nil
}

// OpenWorldNBT відкриває файл у редакторі. Зміни живуть у пам'яті до SaveWorldNBT.
func (a *App) OpenWorldNBT(kind, id, world, path string) (string, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(w.DatFiles(), func(f worldedit.DatFile) bool { return f.Path == path }) {
		return "", errors.New("такого файлу у світі немає")
	}
	doc, err := w.OpenDoc(path)
	if err != nil {
		return "", fmt.Errorf("%s не читається: %w", path, err)
	}
	key := cloud.NewCloudID()
	nbtSessions.mu.Lock()
	defer nbtSessions.mu.Unlock()
	if nbtSessions.m == nil {
		nbtSessions.m = map[string]*nbtSession{}
	}
	for k, s := range nbtSessions.m {
		if time.Since(s.used) > 6*time.Hour {
			delete(nbtSessions.m, k)
		}
	}
	nbtSessions.m[key] = &nbtSession{kind: kind, id: id, world: world, path: path, doc: doc, used: time.Now(),
		stamp: stampOf(filepath.Join(w.Dir, filepath.FromSlash(path)))}
	return key, nil
}

func nbtOf(session string) (*nbtSession, error) {
	nbtSessions.mu.Lock()
	defer nbtSessions.mu.Unlock()
	s := nbtSessions.m[session]
	if s == nil {
		return nil, errors.New("файл закрито: відкрийте його знову")
	}
	s.used = time.Now()
	return s, nil
}

// WorldNBTChildren — вкладені поля.
func (a *App) WorldNBTChildren(session string, path []string, offset int) ([]worldedit.Node, error) {
	s, err := nbtOf(session)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc.Children(path, offset, 200)
}

// SetWorldNBT змінює значення поля.
func (a *App) SetWorldNBT(session string, path []string, value string) (worldedit.Node, error) {
	s, err := nbtOf(session)
	if err != nil {
		return worldedit.Node{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc.Set(path, value)
}

// RemoveWorldNBT прибирає поле.
func (a *App) RemoveWorldNBT(session string, path []string) error {
	s, err := nbtOf(session)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc.Remove(path)
}

// AddWorldNBT додає поле.
func (a *App) AddWorldNBT(session string, path []string, name, typ, value string) error {
	s, err := nbtOf(session)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc.Add(path, name, typ, value)
}

// CloseWorldNBT забуває незбережені зміни.
func (a *App) CloseWorldNBT(session string) {
	nbtSessions.mu.Lock()
	defer nbtSessions.mu.Unlock()
	delete(nbtSessions.m, session)
}

// SaveWorldNBT записує файл у світ.
func (a *App) SaveWorldNBT(session string, backup bool) (WorldEditResult, error) {
	s, err := nbtOf(session)
	if err != nil {
		return WorldEditResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	full := ""
	res, err := a.editWorld(s.kind, s.id, s.world, backup, worldEditNote{Op: "nbt", Args: map[string]string{"file": s.path}},
		func(w worldedit.World, st *worldedit.Stage) error {
			full = filepath.Join(w.Dir, filepath.FromSlash(s.path))
			if stampOf(full) != s.stamp {
				return errors.New("файл змінився, поки був відкритий: відкрийте його знову")
			}
			return st.Put(s.path, s.doc)
		})
	if err == nil {
		s.stamp = stampOf(full)
	}
	return res, err
}
