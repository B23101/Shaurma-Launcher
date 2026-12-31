package main

// Мультизбірки: варіант — звичайна власна збірка з посиланням на батька.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/packdir"
	"shaurma-launcher-backend/internal/safedel"
)

const (
	maxVariantDepth = 8
	variantTrashTTL = 7 * 24 * time.Hour
	// Варіант зі світами лежить довше: світ — єдине, чого не відновити з основи.
	variantWorldsTTL = 30 * 24 * time.Hour
	variantTrashMet = "trash.json"
)

// multiMu — одна зміна дерева чи збирання за раз.
var multiMu sync.Mutex

// rulesMu — правила читаються, доповнюються й записуються за один раз: два швидкі натискання не гублять одне одного.
// Береться раніше за multiMu.
var rulesMu sync.Mutex

func (a *App) multiStore() multibuild.Store {
	return multibuild.Store{Root: filepath.Join(a.cfg.InstancesDir(), multibuild.StoreDirName)}
}

func (a *App) variantEngine(pack custompack.Pack) multibuild.Variant {
	v := multibuild.Variant{Store: a.multiStore(), GameDir: a.gameDir(pack.ID), ModID: mods.JarID, Free: a.variantSpace}
	if pack.Multi != nil && pack.Multi.Parent != "" {
		v.ParentID = pack.Multi.Parent
		v.ParentDir = a.gameDir(pack.Multi.Parent)
		v.Fresh, v.Gone = a.freshSources(pack.Multi.Parent)
	}
	return v
}

// freshSources — моди, які джерела основи вже оновили. Варіант отримує їх, навіть коли саму основу
// зараз не можна змінити, бо вона запущена.
func (a *App) freshSources(parent string) (fresh map[string]string, gone []string) {
	if a.modSourcesAllowedErr(parent) != nil {
		return nil, nil
	}
	files, removed := a.packSourceStore(parent).Wanted()
	fresh = map[string]string{}
	for name, src := range files {
		fresh["mods/"+name] = src
	}
	for _, name := range removed {
		gone = append(gone, "mods/"+name)
	}
	return fresh, gone
}

// multiMembers — усі учасники групи: головна першою, далі за порядком створення.
func (a *App) multiMembers(group string) []custompack.Pack {
	var out []custompack.Pack
	if group == "" || a.customPacks == nil {
		return out
	}
	for _, p := range a.customPacks.List() {
		if p.Multi != nil && p.Multi.Group == group {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i].Multi, out[j].Multi
		if x.Root != y.Root {
			return x.Root
		}
		if x.Order != y.Order {
			return x.Order < y.Order
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (a *App) multiChildren(id string) []custompack.Pack {
	var out []custompack.Pack
	for _, p := range a.customPacks.List() {
		if p.Multi != nil && p.Multi.Parent == id {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Multi.Order < out[j].Multi.Order })
	return out
}

// packChanging — файли збірки саме завантажуються, оновлюються чи лагодяться. Варіант, зібраний у цю мить, лишився б
// без частини модів, а світ, відкритий у ньому, — без їхніх блоків.
func (a *App) packChanging(id string) error {
	busy := a.syncMgr != nil && a.syncMgr.IsActive(id)
	a.dlTransientMu.Lock()
	if p := a.dlTransient[id]; p != nil && p.Mode != variantMode {
		busy = true
	}
	a.dlTransientMu.Unlock()
	if _, fixing := repairApplying.Load(id); busy || fixing {
		return fmt.Errorf("«%s» зараз оновлюється — дочекайтесь завершення", a.variantLabel(id))
	}
	return nil
}

// ancestors — ланцюг від кореня до збірки включно; помилка на циклі.
func (a *App) ancestors(id string) ([]custompack.Pack, error) {
	var chain []custompack.Pack
	seen := map[string]bool{}
	for id != "" {
		if seen[id] || len(chain) > maxVariantDepth {
			return nil, errors.New("зациклене або надто глибоке дерево варіантів")
		}
		seen[id] = true
		p, ok := a.customPacks.Get(id)
		if !ok {
			if len(chain) == 0 {
				return nil, nil
			}
			return nil, fmt.Errorf("збірку-основу «%s» не знайдено", id)
		}
		chain = append([]custompack.Pack{p}, chain...)
		if p.Multi == nil {
			break
		}
		id = p.Multi.Parent
	}
	return chain, nil
}

func (a *App) multiBusy(id string) bool {
	if a.sessionsM != nil {
		for _, s := range a.sessionsM.Snapshot() {
			if s.BuildID == id {
				return true
			}
		}
	}
	return a.customPackIsRunning(id)
}

// memberBusyErr — чому файли учасника зараз не можна міняти: йде гра чи синхронізація з хмарою.
func (a *App) memberBusyErr(id string) error {
	if a.multiBusy(id) {
		return errors.New("спершу закрийте гру")
	}
	if err := variantJobErr(id); err != nil {
		return err
	}
	return cloudLockErr("build", id)
}

func (a *App) multiGroup(root string) multibuild.Group {
	return multibuild.Group{
		Store: a.multiStore(),
		Root:  a.gameDir(root),
		Dir: func(m string) (string, bool) {
			p, ok := a.customPacks.Get(m)
			if !ok || p.Multi == nil || p.Multi.Group != root {
				return "", false
			}
			return a.gameDir(m), true
		},
		Busy: func(m string) bool { return a.multiBusy(m) || cloudHolds(m) },
	}
}

// assembleVariant оновлює збірку та всіх її предків. Запущені не чіпаються.
func (a *App) assembleVariant(id string, progress func(done, total int, path string)) (multibuild.Report, error) {
	var last multibuild.Report
	if a.customPacks == nil {
		return last, nil
	}
	if p, ok := a.customPacks.Get(id); !ok || p.Multi == nil {
		return last, nil
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	chain, err := a.ancestors(id)
	if err != nil {
		return last, err
	}
	for _, p := range chain {
		if p.Multi == nil || p.Multi.Parent == "" || a.multiBusy(p.ID) || cloudHolds(p.ID) {
			continue
		}
		// Основа саме змінюється: варіант лишається зі своїм останнім цілим набором і оновиться наступного разу.
		if a.packChanging(p.Multi.Parent) != nil || cloudHolds(p.Multi.Parent) {
			continue
		}
		v := a.variantEngine(p)
		if p.ID == id {
			v.Progress = progress
		}
		rep, err := a.runAssemble(p.ID, v)
		if err != nil {
			return last, fmt.Errorf("варіант «%s»: %w", p.Name, err)
		}
		if rep.Changed() {
			a.invalidateModUpdateCache(p.ID)
		}
		if p.ID == id {
			last = rep
		}
	}
	return last, nil
}

// assembleForLaunch — крок запуску: мод-джерела предків → спільні файли → збирання.
func (a *App) assembleForLaunch(id string) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return nil
	}
	a.emitLaunchProgressPct(id, LaunchStageModSources, "Збирання варіанта…", 0)
	chain, err := a.ancestors(id)
	if err != nil {
		return err
	}
	for i := 0; i < len(chain)-1; i++ {
		if !a.multiBusy(chain[i].ID) {
			a.syncSourcesForLaunch(chain[i].ID, id)
		}
	}
	a.syncShared(p.Multi.Group)
	rep, err := a.assembleVariant(id, func(done, total int, path string) {
		a.emitLaunchProgressPct(id, LaunchStageModSources, "Збирання варіанта: "+filepath.Base(path), done*100/max(total, 1))
	})
	if err != nil {
		return err
	}
	a.emitLaunchIssues(id, a.baseIssues(id, p.Multi.Parent, rep.Missing))
	return nil
}

func (a *App) syncShared(root string) {
	multiMu.Lock()
	defer multiMu.Unlock()
	changes, conflicts, err := a.multiGroup(root).Sync()
	if err != nil {
		log.Printf("multibuild: спільні файли %s: %v", root, err)
		return
	}
	if len(changes) > 0 {
		params := 0
		for _, c := range changes {
			params += c.Params
		}
		a.emit("multi:shared", map[string]any{"group": root, "path": changes[0].Path, "params": params, "conflicts": conflicts})
	}
}

func (a *App) multiAfterExit(id string) {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return
	}
	go func() {
		defer crashguard.Recover("multiAfterExit")
		a.syncShared(p.Multi.Group)
		a.emit("multi:changed", p.Multi.Group)
	}()
}

// launchConfig — налаштування запуску з урахуванням того, що береться від батька.
// build (якщо заданий) отримує успадковані поля пам'яті та Java.
func (a *App) launchConfig(id string, build *launchBuild) model.InstanceConfig {
	cfg := a.cfg.GetInstanceConfig(id)
	if a.customPacks == nil {
		return cfg
	}
	chain, err := a.ancestors(id)
	if err != nil || len(chain) < 2 {
		return cfg
	}
	eff := a.cfg.GetInstanceConfig(chain[0].ID)
	bld := chain[0]
	for _, p := range chain[1:] {
		own := a.cfg.GetInstanceConfig(p.ID)
		var in multibuild.Launch
		if rules, ok := multibuild.LoadRules(a.gameDir(p.ID)); ok {
			in = rules.Launch
		}
		if in.RAM {
			own.MaxRAMOverride, own.MinRAMOverride = eff.MaxRAMOverride, eff.MinRAMOverride
			p.UseCustomRAM, p.MinRAMMB, p.MaxRAMMB = bld.UseCustomRAM, bld.MinRAMMB, bld.MaxRAMMB
		}
		if in.Java {
			own.UseSeparateJava, own.JavaPathOverride, own.JavaProviderOverride = eff.UseSeparateJava, eff.JavaPathOverride, eff.JavaProviderOverride
			p.UseSeparateJava, p.JavaPath = bld.UseSeparateJava, bld.JavaPath
		}
		if in.JVMArgs {
			own.JavaArgsOverride = eff.JavaArgsOverride
		}
		if in.Window {
			own.FullscreenOverride, own.WindowWidthOverride, own.WindowHeightOverride = eff.FullscreenOverride, eff.WindowWidthOverride, eff.WindowHeightOverride
		}
		if in.Commands {
			own.PreLaunchCommandOverride, own.WrapperCommandOverride = eff.PreLaunchCommandOverride, eff.WrapperCommandOverride
			own.PostExitCommandOverride, own.EnvVarsOverride, own.UseCustomCommands = eff.PostExitCommandOverride, eff.EnvVarsOverride, eff.UseCustomCommands
		}
		if in.Account {
			own.AccountIDOverride = eff.AccountIDOverride
		}
		if in.AutoJoin {
			own.AutoJoinEnabled, own.AutoJoinType, own.AutoJoinWorld, own.AutoJoinServer = eff.AutoJoinEnabled, eff.AutoJoinType, eff.AutoJoinWorld, eff.AutoJoinServer
		}
		eff, bld = own, p
	}
	if build != nil {
		build.UseCustomRAM, build.MinRAMMB, build.MaxRAMMB = bld.UseCustomRAM, bld.MinRAMMB, bld.MaxRAMMB
		build.UseSeparateJava, build.JavaPath = bld.UseSeparateJava, bld.JavaPath
	}
	return eff
}

func (a *App) inheritedModErr(packID, fileName string) error {
	p, ok := a.customPacks.Get(packID)
	if !ok || p.Multi == nil || p.Multi.Parent == "" {
		return nil
	}
	name := strings.TrimSuffix(filepath.Base(fileName), ".disabled")
	lock := multibuild.LoadLock(a.gameDir(packID))
	for _, n := range []string{name, name + ".disabled"} {
		if e, ok := lock.Files["mods/"+n]; ok && !e.Missing {
			return fmt.Errorf("мод приходить від «%s» — спершу «Зробити своїм»", a.variantLabel(e.From))
		}
	}
	return nil
}

func (a *App) variantLabel(id string) string {
	if p, ok := a.customPacks.Get(id); ok {
		if p.Multi != nil && p.Multi.Label != "" {
			return p.Multi.Label
		}
		return p.Name
	}
	return id
}

func (a *App) annotateInheritedMods(packID string, list []model.ModEntry) {
	if a.customPacks == nil {
		return
	}
	p, ok := a.customPacks.Get(packID)
	if !ok || p.Multi == nil || p.Multi.Parent == "" {
		return
	}
	lock := multibuild.LoadLock(a.gameDir(packID))
	for i := range list {
		name := strings.TrimSuffix(list[i].FileName, ".disabled")
		for _, n := range []string{name, name + ".disabled"} {
			if e, ok := lock.Files["mods/"+n]; ok {
				list[i].InheritedFrom = a.variantLabel(e.From)
				list[i].OriginPath, list[i].OriginExact = a.inheritedOrigin(e.From, n)
			}
		}
	}
}

// inheritedOrigin повертає локальний файл успадкованого мода: джерело в збірці-предку, інакше її копію в mods/.
// exact — true, якщо це окремий файл-джерело.
func (a *App) inheritedOrigin(packID, name string) (path string, exact bool) {
	// Межа глибини захищає від циклу в пошкоджених даних.
	for depth := 0; depth < 8; depth++ {
		st := a.packSourceStore(packID)
		if cfg, err := st.Load(); err == nil {
			if an := st.Annotate(cfg, name); an != nil && an.Path != "" {
				return an.Path, an.Kind == "file"
			}
		}
		e, ok := multibuild.LoadLock(a.gameDir(packID)).Files["mods/"+name]
		if !ok || e.From == "" || e.From == packID {
			break
		}
		packID = e.From
	}
	return filepath.Join(a.instanceModsDir(packID), name), false
}

func countVariants(views []builds.View) {
	n := map[string]int{}
	for _, v := range views {
		if g := v.Build.Group; g != "" && g != v.Build.ID {
			n[g]++
		}
	}
	for i := range views {
		if views[i].Build.Group == views[i].Build.ID {
			views[i].Build.VariantCount = n[views[i].Build.ID]
		}
	}
}

// ── Дерево ────────────────────────────────────────────────────────────────

type VariantInfo struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Label         string            `json:"label"`
	Root          bool              `json:"root"`
	Parent        string            `json:"parent,omitempty"`
	CopiedFrom    string            `json:"copiedFrom,omitempty"`
	MCVersion     string            `json:"mcVersion"`
	Loader        string            `json:"loader"`
	LoaderVersion string            `json:"loaderVersion,omitempty"`
	Running       bool              `json:"running"`
	Modes         map[string]string `json:"modes,omitempty"`
	LaunchInherit bool              `json:"launchInherit"`
	Conflicts     []string          `json:"conflicts,omitempty"`
	Missing       []string          `json:"missing,omitempty"`
	Problems      []VariantProblem  `json:"problems,omitempty"`
	CanRollback   bool              `json:"canRollback"`
	Sidebar       bool              `json:"sidebar"`
}

type SharedInfo struct {
	Path      string   `json:"path"`
	Level     string   `json:"level"`
	Members   []string `json:"members"`
	Conflicts int      `json:"conflicts"`
	CanUndo   bool     `json:"canUndo"`
}

type MultiView struct {
	Root     string        `json:"root"`
	Name     string        `json:"name"`
	Variants []VariantInfo `json:"variants"`
	Shared   []SharedInfo  `json:"shared"`
	// Типовий учасник для експорту й для друзів; порожньо — та збірка, яку відкрито.
	ExportID string `json:"exportId,omitempty"`
	ShareID  string `json:"shareId,omitempty"`
}

func (a *App) multiView(root string) MultiView {
	view := MultiView{Root: root, Name: root, Variants: []VariantInfo{}, Shared: []SharedInfo{}}
	members := a.multiMembers(root)
	if len(members) == 0 {
		if p, ok := a.customPacks.Get(root); ok {
			view.Name = p.Name
			view.Variants = []VariantInfo{{ID: p.ID, Name: p.Name, Label: "", Root: true, MCVersion: p.MCVersion, Loader: p.Loader, LoaderVersion: p.LoaderVersion, Running: a.multiBusy(p.ID)}}
		}
		return view
	}
	ids := map[string]bool{}
	for _, p := range members {
		ids[p.ID] = true
	}
	for _, p := range members {
		if p.ID == root {
			view.Name = p.Name
			if ids[p.Multi.ExportID] {
				view.ExportID = p.Multi.ExportID
			}
			if ids[p.Multi.ShareID] {
				view.ShareID = p.Multi.ShareID
			}
		}
		info := VariantInfo{ID: p.ID, Name: p.Name, Label: p.Multi.Label, Root: p.Multi.Root, Parent: p.Multi.Parent,
			CopiedFrom: p.Multi.CopiedFrom, MCVersion: p.MCVersion, Loader: p.Loader, LoaderVersion: p.LoaderVersion, Running: a.multiBusy(p.ID), Sidebar: p.Multi.Sidebar}
		dir := a.gameDir(p.ID)
		if rules, ok := multibuild.LoadRules(dir); ok {
			info.Modes = map[string]string{}
			for c, r := range rules.Categories {
				info.Modes[c] = r.Mode
			}
			info.LaunchInherit = rules.Launch.Any()
			lock := multibuild.LoadLock(dir)
			info.Conflicts, info.Missing = lock.Problems()
			info.Problems = a.variantProblems(p, lock)
			info.CanRollback = multibuild.CanRollback(dir)
		}
		view.Variants = append(view.Variants, info)
	}
	for path, f := range multibuild.LoadShared(a.gameDir(root)).Files {
		view.Shared = append(view.Shared, SharedInfo{Path: path, Level: f.Level, Members: f.Members, Conflicts: len(f.Conflicts), CanUndo: len(f.History) > 0})
	}
	sort.Slice(view.Shared, func(i, j int) bool { return view.Shared[i].Path < view.Shared[j].Path })
	return view
}

func (a *App) groupOf(id string) string {
	if p, ok := a.customPacks.Get(id); ok && p.Multi != nil {
		return p.Multi.Group
	}
	return id
}

// GetMultiBuild — мультизбірка, до якої належить збірка.
func (a *App) GetMultiBuild(id string) MultiView { return a.multiView(a.groupOf(id)) }

// SetVariantDefault — який варіант брати типово: use = "export" чи "share"; порожній id — відкритий зараз.
func (a *App) SetVariantDefault(root, use, id string) error {
	if id != "" && a.groupOf(id) != root {
		return errors.New("варіант не знайдено")
	}
	_, found, err := a.customPacks.Update(root, func(p *custompack.Pack) error {
		if p.Multi == nil || !p.Multi.Root {
			return errors.New("збірку не знайдено")
		}
		switch use {
		case "export":
			p.Multi.ExportID = id
		case "share":
			p.Multi.ShareID = id
		default:
			return errors.New("невідоме призначення")
		}
		return nil
	})
	if err == nil && !found {
		return errors.New("збірку не знайдено")
	}
	return err
}

// SetVariantSidebar показує варіант у бічній панелі або ховає його.
func (a *App) SetVariantSidebar(id string, on bool) error {
	_, found, err := a.customPacks.Update(id, func(p *custompack.Pack) error {
		if p.Multi == nil || p.Multi.Root {
			return errors.New("це не варіант")
		}
		p.Multi.Sidebar = on
		return nil
	})
	if err == nil && !found {
		return errors.New("варіант не знайдено")
	}
	a.emit("builds:changed", id)
	return err
}

// SyncVariant доводить відкриту збірку до стану її основи. true — файли змінились. Решта варіантів
// оновиться, коли їх відкриють, запустять або відправлять.
func (a *App) SyncVariant(id string) (bool, error) {
	root := a.groupOf(id)
	// Створення варіанта може тривати: сторінка на нього не чекає.
	if a.variantCreating(root) {
		return false, nil
	}
	a.syncShared(root)
	if a.multiBusy(id) {
		return false, nil
	}
	rep, err := a.assembleVariant(id, nil)
	return rep.Changed(), err
}

// ── Створення ─────────────────────────────────────────────────────────────

type CategoryInfo struct {
	ID    string `json:"id"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

type VariantFile struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	ModID string `json:"modId,omitempty"`
	// Для модів: справжня назва й версія з jar.
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	HasIcon bool   `json:"hasIcon,omitempty"`
}

type VariantPreview struct {
	Categories []CategoryInfo `json:"categories"`
	Files      []VariantFile  `json:"files"`
	Worlds     []string       `json:"worlds"`
	Shared     bool           `json:"sharedStorage"` // чи буде спільне сховище
}

// variantParentErr — чи може збірка бути основою.
func (a *App) variantParentErr(id string) (custompack.Pack, error) {
	p, ok := a.customPacks.Get(id)
	if !ok || a.isShaurmaRegistered(id) {
		return p, errors.New("основою може бути лише власна збірка")
	}
	if err := cmp.Or(variantJobErr(id), a.packChanging(id)); err != nil {
		return p, err
	}
	if p.ImportState != nil {
		if _, installed := a.buildsReg.Get(id); !installed {
			return p, errors.New("спершу дочекайтесь, поки збірка встановиться")
		}
	}
	return p, nil
}

func (a *App) sharedStorageOK() bool {
	// Хмарні теки погано переносять жорсткі посилання.
	return !strings.Contains(strings.ToLower(a.cfg.InstancesDir()), "onedrive")
}

// PreviewVariant — що є в основі: категорії, файли й світи для екрана створення.
func (a *App) PreviewVariant(parentID string) (VariantPreview, error) {
	out := VariantPreview{Categories: []CategoryInfo{}, Files: []VariantFile{}, Worlds: []string{}, Shared: a.sharedStorageOK()}
	if _, err := a.variantParentErr(parentID); err != nil {
		return out, err
	}
	if _, err := a.assembleVariant(parentID, nil); err != nil {
		return out, err
	}
	dir := a.gameDir(parentID)
	byCat := map[string]*CategoryInfo{}
	jars := map[int]string{}
	for _, c := range multibuild.Categories {
		byCat[c] = &CategoryInfo{ID: c}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if multibuild.Forbidden(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		cat := multibuild.Category(rel)
		byCat[cat].Files++
		byCat[cat].Bytes += info.Size()
		f := VariantFile{Path: rel, Size: info.Size()}
		if len(out.Files) < 20000 {
			if cat == multibuild.CatMods && strings.Contains(strings.ToLower(rel), ".jar") {
				jars[len(out.Files)] = p
			}
			out.Files = append(out.Files, f)
		}
		return nil
	})
	a.describeVariantMods(out.Files, jars)
	for _, c := range multibuild.Categories {
		out.Categories = append(out.Categories, *byCat[c])
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "saves")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				out.Worlds = append(out.Worlds, e.Name())
			}
		}
	}
	return out, err
}

// describeVariantMods дописує модам ID, назву й версію. jars — номер файлу в переліку -> шлях.
func (a *App) describeVariantMods(files []VariantFile, jars map[int]string) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range jars {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			defer crashguard.Recover("describeVariantMods")
			f := &files[i]
			f.ModID = mods.JarID(p)
			if a.modMgr != nil {
				f.Name, f.Version, f.HasIcon, _ = a.modMgr.Describe(p)
			}
		})
	}
	wg.Wait()
}

type CreateVariantRequest struct {
	Parent        string            `json:"parent"`
	Label         string            `json:"label"`
	Empty         bool              `json:"empty"`
	MCVersion     string            `json:"mcVersion"`
	Loader        string            `json:"loader"`
	LoaderVersion string            `json:"loaderVersion"`
	Rules         *multibuild.Rules `json:"rules,omitempty"`
	Worlds        []string          `json:"worlds"`
	CopyExport    bool              `json:"copyExport"`
	// Form — опис, вигляд, пам'ять і Java; nil — як в основи.
	Form *CustomPackFormParams `json:"form,omitempty"`
}

func cleanLabel(s string) (string, error) {
	s = strings.TrimSpace(custompack.CleanText(s, 40, false))
	if s == "" {
		return "", errors.New("введіть назву варіанта")
	}
	return s, nil
}

// baseName — назва мультизбірки без хвостів «· варіант».
func baseName(name string) string {
	head, _, _ := strings.Cut(name, " · ")
	return head
}

func (a *App) labelTaken(root, label, except string) bool {
	for _, p := range a.multiMembers(root) {
		have := p.Multi.Label
		if have == "" && p.Multi.Root { // головна без власної назви підписана «Основна»
			if p.ID != except && (strings.EqualFold(label, "Основна") || strings.EqualFold(label, "Main")) {
				return true
			}
		}
		if p.ID != except && strings.EqualFold(have, label) {
			return true
		}
	}
	return false
}

// ensureRoot позначає збірку головною, якщо вона ще не в мультизбірці.
func (a *App) ensureRoot(id string) (string, error) {
	p, ok := a.customPacks.Get(id)
	if !ok {
		return "", errors.New("збірку не знайдено")
	}
	if p.Multi != nil {
		return p.Multi.Group, nil
	}
	_, _, err := a.customPacks.Update(id, func(p *custompack.Pack) error {
		p.Multi = &multibuild.Ref{Group: id, Root: true}
		return nil
	})
	return id, err
}

func rulesPaths(r multibuild.Rules) error {
	for _, p := range r.Paths {
		if _, err := multibuild.CleanRel(p.Path); err != nil {
			return err
		}
	}
	return nil
}

// createVariant перевіряє запит і заводить варіант: він уже видимий, але зайнятий, доки не виконано fill.
// Якщо fill повернув помилку, від варіанта нічого не лишається.
func (a *App) createVariant(ctx context.Context, req CreateVariantRequest, progress func(done, total int, path string)) (id string, fill func() error, err error) {
	parent, err := a.variantParentErr(req.Parent)
	if err != nil {
		return "", nil, err
	}
	if err := a.packSourceErr(parent.ID); err != nil {
		return "", nil, err
	}
	label, err := cleanLabel(req.Label)
	if err != nil {
		return "", nil, err
	}
	if chain, err := a.ancestors(req.Parent); err != nil {
		return "", nil, err
	} else if len(chain) >= maxVariantDepth {
		return "", nil, errors.New("дерево варіантів надто глибоке")
	}
	if len(req.Worlds) > 0 && a.multiBusy(parent.ID) {
		return "", nil, errors.New("закрийте гру, щоб скопіювати світ")
	}
	root := parent.ID
	if parent.Multi != nil {
		root = parent.Multi.Group
	}
	if a.labelTaken(root, label, "") {
		return "", nil, errors.New("Варіант із такою назвою вже є")
	}
	rootPack, _ := a.customPacks.Get(root)

	slug := custompack.SlugifyName(label)
	if slug == "" {
		slug = "v"
	}
	// Варіант живе всередині головної збірки: <збірка>/variants/<назва>.
	variantsDir := filepath.Join(a.packDir(root, ""), packdir.VariantsDir)
	if err := os.MkdirAll(variantsDir, 0755); err != nil {
		return "", nil, err
	}
	base := slug
	for i := 2; ; i++ {
		if !a.packIDExists(packdir.VariantID(root, slug)) {
			// Теку займає лише той, хто її створив: два запити поспіль не потраплять в одну.
			err := os.Mkdir(filepath.Join(variantsDir, slug), 0755)
			if err == nil {
				break
			}
			if !errors.Is(err, fs.ErrExist) {
				return "", nil, err
			}
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	id = packdir.VariantID(root, slug)
	packDir := filepath.Join(variantsDir, slug)
	gameDir := filepath.Join(packDir, ".minecraft")
	newID := id
	drop := func() { a.dropVariant(newID, packDir) }
	defer func() {
		if err != nil {
			drop()
		}
	}()
	if err := os.MkdirAll(gameDir, 0755); err != nil {
		return "", nil, err
	}
	// Мітка: якщо ПК вимкнеться посеред створення, недороблений варіант прибереться під час наступного запуску.
	marker := filepath.Join(packDir, variantUnfinished)
	if err := os.WriteFile(marker, nil, 0644); err != nil {
		return "", nil, err
	}

	mc, loader, loaderVer := parent.MCVersion, parent.Loader, parent.LoaderVersion
	other := false
	if req.Loader != "" && req.MCVersion != "" {
		other = req.Loader != loader || req.MCVersion != mc
		mc, loader, loaderVer = req.MCVersion, req.Loader, req.LoaderVersion
		if err := a.validateLoaderBeforeCreate(CustomPackFormParams{MCVersion: mc, Loader: loader, LoaderVersion: loaderVer}); err != nil {
			return "", nil, err
		}
	}

	rootID, err := a.ensureRoot(parent.ID)
	if err != nil {
		return "", nil, err
	}
	pack := parent
	pack.ID, pack.Name = id, baseName(rootPack.Name)+" · "+label
	pack.MCVersion, pack.Loader, pack.LoaderVersion = mc, loader, loaderVer
	pack.Source, pack.ImportFile, pack.ArchivePath, pack.Location = "manual", "", "", ""
	pack.MigratedFrom, pack.ImportState, pack.BlockedMods, pack.SourceFiles = nil, nil, nil, nil
	pack.SourceProjectID, pack.SourceVersionID, pack.SourceProjectSlug, pack.SourceArchiveURL, pack.SharedFrom = "", "", "", "", ""
	pack.PlaytimeSeconds, pack.GalleryMeta, pack.TempMods, pack.Rev = 0, nil, nil, 0
	pack.IconPath, pack.BackgroundPath = "", ""
	pack.OriginName, pack.OriginVariant = "", ""
	for src, dst := range map[string]*string{parent.IconPath: &pack.IconPath, parent.BackgroundPath: &pack.BackgroundPath} {
		if src == "" {
			continue
		}
		full := src
		if !filepath.IsAbs(full) {
			full = filepath.Join(a.packDir(parent.ID, ""), src)
		}
		base := "icon"
		if src == parent.BackgroundPath && src != parent.IconPath {
			base = "background"
		}
		if name, err := copyDuplicateAssetInto(packDir, base, full); err == nil {
			*dst = name
		}
	}
	ref := &multibuild.Ref{Group: rootID, Label: label, Order: len(a.multiMembers(rootID)) + 1}
	var rules multibuild.Rules
	if !req.Empty {
		rules = multibuild.DefaultRules(parent.ID)
		if req.Rules != nil {
			rules = *req.Rules
			rules.Parent = parent.ID
		}
		if other { // jar іншого лоадера чи версії не запуститься
			rules.Categories[multibuild.CatMods] = multibuild.Rule{Mode: multibuild.ModeOff}
			rules.Categories[multibuild.CatConfig] = multibuild.Rule{Mode: multibuild.ModeOff}
			rules.Mods = nil
			rules.Paths = slices.DeleteFunc(slices.Clone(rules.Paths), func(p multibuild.PathRule) bool {
				c := multibuild.Category(p.Path)
				return c == multibuild.CatMods || c == multibuild.CatConfig
			})
		}
		if !a.sharedStorageOK() {
			rules.Storage = multibuild.StorageCopy
		}
		if err := rulesPaths(rules); err != nil {
			return "", nil, err
		}
		for _, w := range req.Worlds {
			rules.Once = append(rules.Once, multibuild.OnceRecord{What: "saves/" + w, From: parent.ID, At: time.Now().UTC().Format(time.RFC3339)})
		}
		if rules.Inherits() {
			ref.Parent = parent.ID
		} else {
			ref.CopiedFrom = parent.ID
		}
	}
	pack.Multi = ref
	if err := a.customPacks.Save(pack); err != nil {
		return "", nil, err
	}

	cfg := a.cfg.GetInstanceConfig(parent.ID)
	cfg.ID = id
	cfg.Name, cfg.Description, cfg.Color, cfg.Source = "", "", "", ""
	cfg.IconPath, cfg.BackgroundPath = "", ""
	cfg.MCVersion, cfg.Loader, cfg.LoaderVersion = "", "", ""
	cfg.PlaytimeSeconds, cfg.PlaytimeSessions = 0, nil
	if err := a.cfg.SaveInstanceConfig(cfg); err != nil {
		return "", nil, err
	}

	build := func() error {
	if !req.Empty {
		if err := multibuild.SaveRules(gameDir, rules); err != nil {
			return err
		}
		if _, err := a.assembleVariant(parent.ID, nil); err != nil {
			return err
		}
		v := multibuild.Variant{Store: a.multiStore(), GameDir: gameDir, ParentDir: a.gameDir(parent.ID), ParentID: parent.ID, ModID: mods.JarID,
			Ctx: ctx, Progress: progress, Free: a.variantSpace}
		v.Fresh, v.Gone = a.freshSources(parent.ID)
		multiMu.Lock()
		_, err := v.Assemble()
		if err == nil && !rules.Inherits() {
			err = multibuild.DetachAll(gameDir)
		}
		multiMu.Unlock()
		if err != nil {
			return err
		}
		for _, w := range req.Worlds {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := a.copyWorld(parent.ID, id, w); err != nil {
				return err
			}
		}
		if req.CopyExport {
			if data := a.GetExportSettings(parent.ID); data != "" {
				if err := a.SaveExportSettings(id, data); err != nil {
					return err
				}
			}
		}
	}
	if req.Form != nil {
		if err := a.applyVariantForm(pack, *req.Form); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	version := ""
	if entry, installed := a.buildsReg.Get(parent.ID); installed {
		version = entry.InstalledVersion
	}
	a.buildsReg.SetInstalled(id, builds.KindCustom, version)
	_ = os.Remove(marker)
	multiMu.Lock()
	for path := range multibuild.LoadShared(a.gameDir(rootID)).Files {
		if err := a.multiGroup(rootID).Join(path, id); err != nil {
			log.Printf("multibuild: спільний %s для %s: %v", path, id, err)
		}
	}
	multiMu.Unlock()
	a.emit("builds:changed", id)
	if other && a.cfg.GetSettings().AutoDownloadAfterCreate {
		a.prepareCustomPackAfterCreate(pack)
	}
	return nil
	}
	return id, func() error {
		err := build()
		if err != nil {
			drop()
		}
		return err
	}, nil
}

// applyVariantForm — ті самі поля, що й у створенні звичайної збірки. Назву й версію варіант уже має.
func (a *App) applyVariantForm(pack custompack.Pack, form CustomPackFormParams) error {
	form.Name, form.Location = pack.Name, ""
	form.MCVersion, form.Loader, form.LoaderVersion = pack.MCVersion, pack.Loader, pack.LoaderVersion
	if _, err := a.UpdateCustomPack(pack.ID, form); err != nil {
		return err
	}
	if form.JavaProvider != "" && !java.ValidProvider(form.JavaProvider) {
		return errors.New("невідоме джерело Java")
	}
	cfg := a.cfg.GetInstanceConfig(pack.ID)
	cfg.JavaProviderOverride = form.JavaProvider
	cfg.UseSeparateJava, cfg.JavaPathOverride = form.UseSeparateJava, ""
	if form.UseSeparateJava {
		cfg.JavaPathOverride = form.JavaPath
	}
	return a.cfg.SaveInstanceConfig(cfg)
}

func (a *App) copyWorld(from, to, world string) error {
	clean, err := multibuild.CleanRel(world)
	if err != nil || strings.Contains(clean, "/") {
		return errors.New("невірна назва світу")
	}
	if a.multiBusy(from) || a.multiBusy(to) {
		return errors.New("закрийте гру, щоб скопіювати світ")
	}
	src := filepath.Join(a.gameDir(from), "saves", clean)
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("світ «%s» не знайдено", world)
	}
	name := clean
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(a.gameDir(to), "saves", name)); err != nil {
			break
		}
		name = fmt.Sprintf("%s (%d)", clean, i)
	}
	// CopySelected трактує шляхи як правила вибору, тож копіюємо саму теку світу.
	dst := filepath.Join(a.gameDir(to), "saves", name)
	if _, err := export.CopySelected(src, dst, nil, nil, nil); err != nil {
		return err
	}
	return a.bringBakerMap(to, dst)
}

// CopyWorldFrom — разова копія світу між учасниками мультизбірки.
func (a *App) CopyWorldFrom(id, from, world string) error {
	if a.groupOf(id) != a.groupOf(from) || id == from {
		return errors.New("виберіть інший варіант цієї мультизбірки")
	}
	if err := cmp.Or(a.memberBusyErr(id), a.memberBusyErr(from)); err != nil {
		return err
	}
	return a.copyWorld(from, id, world)
}

// ListVariantWorlds — світи учасника.
func (a *App) ListVariantWorlds(id string) []string {
	out := []string{}
	entries, err := os.ReadDir(filepath.Join(a.gameDir(id), "saves"))
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, e.Name())
			}
		}
	}
	return out
}

// RenameVariant — лише назва чипа (і назва збірки разом із нею).
func (a *App) RenameVariant(id, label string) error {
	label, err := cleanLabel(label)
	if err != nil {
		return err
	}
	root, err := a.ensureRoot(id)
	if err != nil {
		return err
	}
	if a.labelTaken(root, label, id) {
		return errors.New("Варіант із такою назвою вже є")
	}
	rootPack, _ := a.customPacks.Get(root)
	_, _, err = a.customPacks.Update(id, func(p *custompack.Pack) error {
		p.Multi.Label = label
		if !p.Multi.Root {
			p.Name = baseName(rootPack.Name) + " · " + label
		}
		return nil
	})
	a.emit("builds:changed", id)
	return err
}

// ── Правила ───────────────────────────────────────────────────────────────

// GetVariantRules — правила варіанта (порожній parent — унікальний).
func (a *App) GetVariantRules(id string) multibuild.Rules {
	if rules, ok := multibuild.LoadRules(a.gameDir(id)); ok {
		return rules
	}
	// Нічого не бере, але може почати: звідки — відомо.
	rules := multibuild.Rules{Categories: map[string]multibuild.Rule{}}
	if _, from, err := a.onceSource(id); err == nil {
		rules = multibuild.DefaultRules(from)
		for c, r := range rules.Categories {
			r.Mode = multibuild.ModeOff
			rules.Categories[c] = r
		}
	}
	return rules
}

// ruleTarget — варіант, якому міняють правила. Той, що нічого не успадковує, може почати з основи,
// від якої його створено.
func (a *App) ruleTarget(id string) (custompack.Pack, multibuild.Rules, error) {
	if p, rules, err := a.heir(id); err == nil {
		return p, rules, nil
	}
	p, from, err := a.onceSource(id)
	if err != nil {
		return p, multibuild.Rules{}, err
	}
	chain, err := a.ancestors(from)
	if err != nil {
		return p, multibuild.Rules{}, err
	}
	if slices.ContainsFunc(chain, func(x custompack.Pack) bool { return x.ID == id }) {
		return p, multibuild.Rules{}, errors.New("основа сама залежить від цього варіанта")
	}
	ref := *p.Multi
	ref.Parent = from
	p.Multi = &ref
	return p, a.GetVariantRules(id), nil
}

func (a *App) heir(id string) (custompack.Pack, multibuild.Rules, error) {
	p, ok := a.customPacks.Get(id)
	rules, has := multibuild.LoadRules(a.gameDir(id))
	if !ok || p.Multi == nil || p.Multi.Parent == "" || !has {
		return p, rules, errors.New("цей варіант нічого не успадковує")
	}
	return p, rules, nil
}

// PreviewRulesChange — скільки файлів додасться й зникне з новими правилами.
func (a *App) PreviewRulesChange(id string, rules multibuild.Rules) (multibuild.Report, error) {
	p, old, err := a.ruleTarget(id)
	if err != nil {
		return multibuild.Report{}, err
	}
	rules.Parent = old.Parent
	if err := rulesPaths(rules); err != nil {
		return multibuild.Report{}, err
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	v := a.variantEngine(p)
	v.DryRun, v.Override = true, &rules
	return v.Assemble()
}

func (a *App) applyRules(p custompack.Pack, rules multibuild.Rules) error {
	dir := a.gameDir(p.ID)
	multiMu.Lock()
	defer multiMu.Unlock()
	if err := multibuild.SaveRules(dir, rules); err != nil {
		return err
	}
	if err := multibuild.Invalidate(dir); err != nil {
		return err
	}
	if _, err := a.runAssemble(p.ID, a.variantEngine(p)); err != nil {
		return err
	}
	a.invalidateModUpdateCache(p.ID)
	parent, from := rules.Parent, ""
	if !rules.Inherits() {
		if err := multibuild.DetachAll(dir); err != nil {
			return err
		}
		parent, from = "", rules.Parent
	}
	_, _, err := a.customPacks.Update(p.ID, func(x *custompack.Pack) error {
		x.Multi.Parent, x.Multi.CopiedFrom = parent, from
		return nil
	})
	return err
}

// UpdateVariantRules застосовує нові правила. Запущеному варіанту — не можна.
func (a *App) UpdateVariantRules(id string, rules multibuild.Rules) error {
	rulesMu.Lock()
	defer rulesMu.Unlock()
	p, old, err := a.ruleTarget(id)
	if err != nil {
		return err
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	rules.Parent, rules.Once = old.Parent, old.Once
	if err := rulesPaths(rules); err != nil {
		return err
	}
	if err := a.packChanging(old.Parent); err != nil {
		return err
	}
	if err := a.takeNewOnce(p, old, rules); err != nil {
		return err
	}
	if err := a.applyRules(p, rules); err != nil {
		return err
	}
	a.emit("builds:changed", id)
	a.collectStoreLater()
	return nil
}

// takeNewOnce копіює те, що досі не бралося, але позначене «один раз»: наявний у варіанті файл
// замінюється версією основи, а своя лишається в теці замінених.
func (a *App) takeNewOnce(p custompack.Pack, old, rules multibuild.Rules) error {
	if !takesOnce(rules) {
		return nil
	}
	preview, err := a.PreviewVariant(p.Multi.Parent)
	if err != nil {
		return err
	}
	var paths []string
	for _, f := range preview.Files {
		if rules.Effective(f.Path, f.ModID).Mode == multibuild.ModeOnce && old.Effective(f.Path, f.ModID).Mode == multibuild.ModeOff {
			paths = append(paths, f.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	_, err = a.variantEngine(p).TakeOnce(paths)
	return err
}

// takesOnce — чи є серед правил хоч одне «один раз».
func takesOnce(r multibuild.Rules) bool {
	for _, c := range r.Categories {
		if c.Mode == multibuild.ModeOnce {
			return true
		}
	}
	return slices.ContainsFunc(r.Paths, func(p multibuild.PathRule) bool { return p.Mode == multibuild.ModeOnce }) ||
		slices.ContainsFunc(r.Mods, func(m multibuild.ModRule) bool { return m.Mode == multibuild.ModeOnce })
}

// SkipInheritedMods — кілька модів основи більше не беруться в цей варіант. Варіант збирається один раз для всіх.
func (a *App) SkipInheritedMods(id string, fileNames []string) error {
	rulesMu.Lock()
	defer rulesMu.Unlock()
	p, rules, err := a.heir(id)
	if err != nil {
		return err
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	files := multibuild.LoadLock(a.gameDir(id)).Files
	for _, name := range fileNames {
		rel, err := multibuild.CleanRel("mods/" + name)
		if err != nil {
			return err
		}
		e, ok := files[rel]
		if !ok {
			rel = strings.TrimSuffix(rel, ".disabled")
			e, ok = files[rel]
		}
		if !ok {
			return fmt.Errorf("мод %s не успадкований", name)
		}
		if e.ModID != "" {
			rules.Mods = slices.DeleteFunc(rules.Mods, func(m multibuild.ModRule) bool { return strings.EqualFold(m.ModID, e.ModID) })
			rules.Mods = append(rules.Mods, multibuild.ModRule{ModID: e.ModID, Mode: multibuild.ModeOff})
		} else {
			rules.Paths = append(rules.Paths, multibuild.PathRule{Path: rel, Mode: multibuild.ModeOff})
		}
	}
	return a.applyRules(p, rules)
}

// SetInheritedMod — «Вимкнути тут» (off) або «Зробити своїм» (mine).
func (a *App) SetInheritedMod(id, fileName, action string) error {
	rulesMu.Lock()
	defer rulesMu.Unlock()
	p, rules, err := a.heir(id)
	if err != nil {
		return err
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	rel, err := multibuild.CleanRel("mods/" + fileName)
	if err != nil {
		return err
	}
	dir := a.gameDir(id)
	files := multibuild.LoadLock(dir).Files
	e, ok := files[rel]
	if !ok {
		e, ok = files[strings.TrimSuffix(rel, ".disabled")]
	}
	if !ok {
		return errors.New("цей мод не успадкований")
	}
	switch action {
	case "mine":
		multiMu.Lock()
		defer multiMu.Unlock()
		return multibuild.TakeOwn(dir, rel)
	case "off":
		if e.ModID != "" {
			rules.Mods = append(rules.Mods, multibuild.ModRule{ModID: e.ModID, Mode: multibuild.ModeOff})
		} else {
			rules.Paths = append(rules.Paths, multibuild.PathRule{Path: rel, Mode: multibuild.ModeOff})
		}
		return a.applyRules(p, rules)
	}
	return errors.New("невідома дія")
}

// onceSource — звідки варіант бере файли один раз: основа, а якщо її немає — головна збірка.
func (a *App) onceSource(id string) (custompack.Pack, string, error) {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil || p.Multi.Root {
		return p, "", errors.New("це не варіант")
	}
	for _, from := range []string{p.Multi.Parent, p.Multi.CopiedFrom, p.Multi.Group} {
		if _, ok := a.customPacks.Get(from); ok && from != "" && a.groupOf(from) == p.Multi.Group {
			return p, from, nil
		}
	}
	return p, "", errors.New("збірку-основу не знайдено")
}

// TakeOnce копіює вибрані файли чи теки з основи один раз, без подальших оновлень.
func (a *App) TakeOnce(id string, paths []string) (int, error) {
	p, from, err := a.onceSource(id)
	if err != nil {
		return 0, err
	}
	if err := a.memberBusyErr(id); err != nil {
		return 0, err
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	v := a.variantEngine(p)
	v.ParentID, v.ParentDir = from, a.gameDir(from)
	n, err := v.TakeOnce(paths)
	a.invalidateModUpdateCache(id)
	return n, err
}

// ResolveInheritConflict — «Взяти батьківську» чи «Лишити мою».
func (a *App) ResolveInheritConflict(id, path string, take bool) error {
	p, _, err := a.heir(id)
	if err != nil {
		return err
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	return a.variantEngine(p).ResolveConflict(path, take)
}

// ResolveMissing — файли основи, яких бракує у варіанті: повернути чи більше не брати. Порожній path — усі.
func (a *App) ResolveMissing(id, path string, restore bool) error {
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	return a.resolveMissing(id, path, restore)
}

func (a *App) resolveMissing(id, path string, restore bool) error {
	rulesMu.Lock()
	defer rulesMu.Unlock()
	p, rules, err := a.heir(id)
	if err != nil {
		return err
	}
	dir := a.gameDir(id)
	if restore {
		multiMu.Lock()
		defer multiMu.Unlock()
		var only []string
		if path != "" {
			only = []string{path}
		}
		if err := multibuild.RestoreMissing(dir, only...); err != nil {
			return err
		}
		_, err := a.runAssemble(p.ID, a.variantEngine(p))
		return err
	}
	lock := multibuild.LoadLock(dir)
	for rel, e := range lock.Files {
		if !e.Missing || (path != "" && rel != path) {
			continue
		}
		if e.ModID != "" {
			rules.Mods = append(rules.Mods, multibuild.ModRule{ModID: e.ModID, Mode: multibuild.ModeOff})
		} else {
			rules.Paths = append(rules.Paths, multibuild.PathRule{Path: rel, Mode: multibuild.ModeOff})
		}
	}
	return a.applyRules(p, rules)
}

// RollbackVariant повертає стан до останнього оновлення від батька.
func (a *App) RollbackVariant(id string) error {
	p, _, err := a.heir(id)
	if err != nil {
		return err
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	err = a.variantEngine(p).Rollback()
	a.invalidateModUpdateCache(id)
	return err
}

// ── Переїзд тек і відокремлення ──────────────────────────────────────────

// movePackDir переносить теку збірки. Між дисками (збірку винесено посиланням) — копіюванням.
func movePackDir(src, dst string) error {
	if pathExists(dst) {
		return fmt.Errorf("тека вже існує: %s", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		return strings.ToLower(filepath.VolumeName(p))
	}
	if real(src) != real(filepath.Dir(dst)) {
		return moveTree(src, dst)
	}
	var err error
	for i := 0; i < 5; i++ {
		if err = os.Rename(src, dst); err == nil {
			return nil
		}
		time.Sleep(time.Duration(100*(i+1)) * time.Millisecond)
	}
	return fmt.Errorf("не вдалося перенести теку варіанта (закрийте гру й відкриті файли): %w", err)
}

// rekeyMember міняє ID учасника, теку якого вже перенесено. multiMu утримує викликач.
func (a *App) rekeyMember(oldID, newID string) error {
	if oldID == newID {
		return nil
	}
	if _, ok, err := a.customPacks.Update(newID, func(*custompack.Pack) error { return nil }); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("варіант %q не знайдено після перенесення", newID)
	}
	a.buildsReg.RenameID(oldID, newID)
	if data := a.GetExportSettings(oldID); data != "" {
		_ = a.SaveExportSettings(newID, data)
	}
	a.migratePackIDReferences(oldID, newID)
	a.multiRenamedLocked(oldID, newID)
	return nil
}

// moveIntoRoot кладе варіант у теку головної збірки. multiMu утримує викликач.
func (a *App) moveIntoRoot(id, root string) error {
	src := a.packDir(id, "")
	slug, ok := packdir.Slug(root, id)
	if !ok {
		p, _ := a.customPacks.Get(id)
		slug = custompack.SlugifyName(a.variantLabel(p.ID))
	}
	variants := filepath.Join(a.packDir(root, ""), packdir.VariantsDir)
	if filepath.Join(variants, slug) == src {
		return nil
	}
	base := slug
	for i := 2; pathExists(filepath.Join(variants, slug)); i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	dst := filepath.Join(variants, slug)
	if err := movePackDir(src, dst); err != nil {
		return err
	}
	_ = a.customPacks.RemapAssetPaths(src, dst)
	return a.rekeyMember(id, packdir.VariantID(root, slug))
}

// migrateVariantDirs переносить варіанти, створені поруч із головною збіркою, усередину неї.
func (a *App) migrateVariantDirs() {
	if a.customPacks == nil || a.buildsReg == nil {
		return
	}
	a.dropUnfinishedVariants()
	multiMu.Lock()
	defer multiMu.Unlock()
	for _, p := range a.customPacks.List() {
		if p.Multi == nil || p.Multi.Root || filepath.Dir(a.packDir(p.ID, "")) != filepath.Clean(a.cfg.InstancesDir()) {
			continue
		}
		if root, ok := a.customPacks.Get(p.Multi.Group); !ok || root.Multi == nil || a.multiBusy(p.ID) {
			continue
		}
		if err := a.moveIntoRoot(p.ID, p.Multi.Group); err != nil {
			log.Printf("multibuild: перенесення %s: %v", p.ID, err)
		}
	}
}

// detachMember робить варіант звичайною збіркою (або головною для своїх дітей).
func (a *App) detachMember(id string) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return nil
	}
	root := p.Multi.Group
	multiMu.Lock()
	defer multiMu.Unlock()
	// Спершу тека: якщо її хтось тримає, варіант лишається як був.
	src, dst := a.packDir(id, ""), filepath.Join(a.cfg.InstancesDir(), id)
	if !p.Multi.Root && src != dst {
		if err := movePackDir(src, dst); err != nil {
			return err
		}
		_ = a.customPacks.RemapAssetPaths(src, dst)
		_ = safedel.RemoveIfEmpty(filepath.Dir(src))
	}
	if err := multibuild.DetachAll(a.gameDir(id)); err != nil {
		return err
	}
	if err := multibuild.Forget(a.gameDir(root), id); err != nil {
		return err
	}
	var subtree []string
	queue := []string{id}
	for len(queue) > 0 {
		for _, c := range a.multiChildren(queue[0]) {
			subtree = append(subtree, c.ID)
			queue = append(queue, c.ID)
		}
		queue = queue[1:]
	}
	for _, child := range subtree {
		if err := multibuild.Forget(a.gameDir(root), child); err != nil {
			return err
		}
		if _, _, err := a.customPacks.Update(child, func(x *custompack.Pack) error { x.Multi.Group = id; return nil }); err != nil {
			return err
		}
	}
	rootPack, _ := a.customPacks.Get(root)
	_, _, err := a.customPacks.Update(id, func(x *custompack.Pack) error {
		if !x.Multi.Root {
			x.OriginName, x.OriginVariant = baseName(rootPack.Name), x.Multi.Label
		}
		if len(subtree) == 0 {
			x.Multi = nil
		} else {
			x.Multi = &multibuild.Ref{Group: id, Root: true, Label: x.Multi.Label}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, child := range subtree {
		if err := a.moveIntoRoot(child, id); err != nil {
			return err
		}
	}
	return nil
}

// DetachVariant — «Відокремити».
func (a *App) DetachVariant(id string) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil || p.Multi.Root {
		return errors.New("це не варіант")
	}
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	err := a.detachMember(id)
	a.emit("builds:changed", id)
	return err
}

// ── Видалення та кошик ───────────────────────────────────────────────────

// deleteMultiMember обробляє видалення варіанта: він іде в кошик,
// а збірку з нащадками без вибору видалити не можна.
func (a *App) deleteMultiMember(id string) (bool, error) {
	if a.customPacks == nil {
		return false, nil
	}
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return false, nil
	}
	if len(a.multiChildren(id)) > 0 || (p.Multi.Root && len(a.multiMembers(id)) > 1) {
		return true, errors.New("multi:has-variants")
	}
	if p.Multi.Root {
		return false, nil
	}
	return true, a.trashVariant(id)
}

type trashMeta struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	DeletedAt time.Time            `json:"deletedAt"`
	Config    model.InstanceConfig `json:"config"`
}

func (a *App) trashVariant(id string) error {
	if err := a.memberBusyErr(id); err != nil {
		return err
	}
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return errors.New("варіант не знайдено")
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	if err := multibuild.Forget(a.gameDir(p.Multi.Group), id); err != nil {
		return err
	}
	src := a.packDir(id, "")
	dst := filepath.Join(a.multiStore().TrashDir(), fmt.Sprintf("%s~%d", id, time.Now().UnixNano()))
	meta, err := json.Marshal(trashMeta{ID: id, Name: p.Name, DeletedAt: time.Now(), Config: a.cfg.GetInstanceConfig(id)})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(src, variantTrashMet), meta, 0644); err != nil {
		return err
	}
	if err := movePackDir(src, dst); err != nil {
		_ = os.Remove(filepath.Join(src, variantTrashMet))
		return err
	}
	_ = safedel.RemoveIfEmpty(filepath.Dir(src))
	a.buildsReg.Remove(id)
	a.emit("builds:changed", id)
	return nil
}

// DeleteVariants — видалення збірки з нащадками.
// mode: reparent (передати вище; не для головної), detach (зробити самостійними), all (разом з варіантами).
func (a *App) DeleteVariants(id, mode string) error {
	p, ok := a.customPacks.Get(id)
	if !ok || p.Multi == nil {
		return errors.New("це не мультизбірка")
	}
	if p.Multi.Root && mode == "reparent" {
		return errors.New("без головної збірки варіантів не буває")
	}
	subtree := []string{}
	queue := []string{id}
	if p.Multi.Root {
		for _, m := range a.multiMembers(id) {
			if m.ID != id {
				subtree = append(subtree, m.ID)
			}
		}
	} else {
		for len(queue) > 0 {
			for _, c := range a.multiChildren(queue[0]) {
				subtree = append(subtree, c.ID)
				queue = append(queue, c.ID)
			}
			queue = queue[1:]
		}
	}
	busy := append([]string{id}, subtree...)
	for _, m := range busy {
		if err := a.memberBusyErr(m); err != nil {
			return err
		}
	}
	switch mode {
	case "all":
		for i := len(subtree) - 1; i >= 0; i-- {
			if err := a.trashVariant(subtree[i]); err != nil {
				return err
			}
		}
	case "detach":
		if p.Multi.Root {
			// Від листків до кореня: тоді жоден відокремлений не тягне за собою інших.
			for len(subtree) > 0 {
				i := slices.IndexFunc(subtree, func(m string) bool { return len(a.multiChildren(m)) == 0 })
				if i < 0 {
					return errors.New("зациклене дерево варіантів")
				}
				if err := a.detachMember(subtree[i]); err != nil {
					return err
				}
				subtree = slices.Delete(subtree, i, i+1)
			}
		} else {
			for _, c := range a.multiChildren(id) {
				if err := a.detachMember(c.ID); err != nil {
					return err
				}
			}
		}
	case "reparent":
		if err := a.reparentChildren(p); err != nil {
			return err
		}
	default:
		return errors.New("невідомий спосіб видалення")
	}
	if x, ok := a.customPacks.Get(id); ok && x.Multi != nil {
		if len(a.multiChildren(id)) > 0 {
			return errors.New("не вдалося перенести варіанти")
		}
		if x.Multi.Root && len(a.multiMembers(id)) > 1 {
			return errors.New("не вдалося перенести варіанти")
		}
		if !x.Multi.Root {
			return a.trashVariant(id)
		}
		if _, _, err := a.customPacks.Update(id, func(x *custompack.Pack) error { x.Multi = nil; return nil }); err != nil {
			return err
		}
	}
	err := a.DeletePack(id)
	a.collectStoreLater()
	return err
}

// reparentChildren передає дітей варіанта вище по дереву.
func (a *App) reparentChildren(p custompack.Pack) error {
	multiMu.Lock()
	defer multiMu.Unlock()
	for _, c := range a.multiChildren(p.ID) {
		dir := a.gameDir(c.ID)
		if p.Multi.Parent == "" { // унікальний варіант без основи: його діти теж стають унікальними
			if err := multibuild.DetachAll(dir); err != nil {
				return err
			}
		} else if err := multibuild.SetParent(dir, p.Multi.Parent); err != nil {
			return err
		}
		if _, _, err := a.customPacks.Update(c.ID, func(x *custompack.Pack) error { x.Multi.Parent = p.Multi.Parent; return nil }); err != nil {
			return err
		}
	}
	return nil
}

type TrashedVariant struct {
	Key       string    `json:"key"`
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	DeletedAt time.Time `json:"deletedAt"`
	// Worlds — скільки світів у ньому лежить; Until — коли приберуть остаточно.
	Worlds int       `json:"worlds"`
	Until  time.Time `json:"until"`
}

// ListVariantTrash — видалені варіанти.
func (a *App) ListVariantTrash() []TrashedVariant {
	out := []TrashedVariant{}
	entries, _ := os.ReadDir(a.multiStore().TrashDir())
	for _, e := range entries {
		var meta trashMeta
		data, err := os.ReadFile(filepath.Join(a.multiStore().TrashDir(), e.Name(), variantTrashMet))
		if err != nil || json.Unmarshal(data, &meta) != nil {
			continue
		}
		t := TrashedVariant{Key: e.Name(), ID: meta.ID, Name: meta.Name, DeletedAt: meta.DeletedAt, Until: meta.DeletedAt.Add(variantTrashTTL)}
		saves, err := os.ReadDir(filepath.Join(a.multiStore().TrashDir(), e.Name(), ".minecraft", "saves"))
		for _, w := range saves {
			if w.IsDir() {
				t.Worlds++
			}
		}
		if t.Worlds > 0 || err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Until = meta.DeletedAt.Add(variantWorldsTTL)
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out
}

// RestoreVariant повертає варіант із кошика.
func (a *App) RestoreVariant(key string) (string, error) {
	if key == "" || key != filepath.Base(key) || strings.Contains(key, "..") {
		return "", errors.New("невірний запис кошика")
	}
	src := filepath.Join(a.multiStore().TrashDir(), key)
	data, err := os.ReadFile(filepath.Join(src, variantTrashMet))
	if err != nil {
		return "", errors.New("запис у кошику не знайдено")
	}
	var meta trashMeta
	if err := json.Unmarshal(data, &meta); err != nil || meta.ID == "" || meta.ID != filepath.Base(meta.ID) {
		return "", errors.New("запис кошика пошкоджено")
	}
	dst := filepath.Join(a.cfg.InstancesDir(), meta.ID)
	var pack custompack.Pack
	if data, err := os.ReadFile(filepath.Join(src, "instance.json")); err == nil && json.Unmarshal(data, &pack) == nil && pack.Multi != nil {
		if _, alive := a.customPacks.Get(pack.Multi.Group); alive {
			if slug, ok := packdir.Slug(pack.Multi.Group, meta.ID); ok {
				dst = filepath.Join(a.packDir(pack.Multi.Group, ""), packdir.VariantsDir, slug)
			}
		}
	}
	if pathExists(dst) || a.packIDExists(meta.ID) {
		return "", errors.New("збірка з таким ID уже є")
	}
	multiMu.Lock()
	defer multiMu.Unlock()
	if err := movePackDir(src, dst); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(dst, variantTrashMet))
	p, ok := a.customPacks.Get(meta.ID)
	if ok && p.Multi != nil {
		// Основи чи групи вже немає — варіант повертається самостійним.
		rootPack, hasRoot := a.customPacks.Get(p.Multi.Group)
		_, hasParent := a.customPacks.Get(p.Multi.Parent)
		switch {
		case !hasRoot || rootPack.Multi == nil && p.Multi.Parent == "":
			_ = multibuild.DetachAll(a.gameDir(meta.ID))
			_, _, _ = a.customPacks.Update(meta.ID, func(x *custompack.Pack) error { x.Multi = nil; return nil })
		default:
			if rootPack.Multi == nil {
				_, _ = a.ensureRoot(rootPack.ID)
			}
			if p.Multi.Parent != "" && !hasParent {
				_ = multibuild.DetachAll(a.gameDir(meta.ID))
				_, _, _ = a.customPacks.Update(meta.ID, func(x *custompack.Pack) error { x.Multi.Parent = ""; return nil })
			}
		}
	}
	_ = a.cfg.SaveInstanceConfig(meta.Config)
	a.buildsReg.SetInstalled(meta.ID, builds.KindCustom, "")
	a.emit("builds:changed", meta.ID)
	return meta.ID, nil
}

// collectStoreLater чистить кошик і невживані об'єкти сховища.
func (a *App) collectStoreLater() {
	go func() {
		defer crashguard.Recover("collectStore")
		a.collectStore()
	}()
}

func (a *App) collectStore() {
	multiMu.Lock()
	defer multiMu.Unlock()
	store := a.multiStore()
	if _, err := os.Stat(store.Root); err != nil {
		return
	}
	refs := map[string]bool{}
	for _, t := range a.ListVariantTrash() {
		dir := filepath.Join(store.TrashDir(), t.Key)
		if time.Now().After(t.Until) {
			_ = safedel.RemoveAll(dir)
			continue
		}
		if err := multibuild.References(filepath.Join(dir, ".minecraft"), refs); err != nil {
			log.Printf("multibuild: сховище не прибираю, %s: %v", t.Key, err)
			return
		}
	}
	for _, p := range a.customPacks.List() {
		if err := multibuild.References(a.gameDir(p.ID), refs); err != nil && p.Multi != nil {
			log.Printf("multibuild: сховище не прибираю, %s: %v", p.ID, err)
			return
		}
	}
	if n, size := store.Collect(refs); n > 0 {
		log.Printf("multibuild: прибрано %d об'єктів (%d Б)", n, size)
	}
}

// multiRenamed переписує посилання після зміни ID збірки.
// variants — ID варіантів, теки яких переїхали разом із головною.
func (a *App) multiRenamed(oldID, newID string, variants []string) error {
	multiMu.Lock()
	defer multiMu.Unlock()
	a.multiRenamedLocked(oldID, newID)
	for _, old := range variants {
		slug, ok := packdir.Slug(oldID, old)
		if !ok {
			continue
		}
		if err := a.rekeyMember(old, packdir.VariantID(newID, slug)); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) multiRenamedLocked(oldID, newID string) {
	p, ok := a.customPacks.Get(newID)
	if !ok || p.Multi == nil {
		return
	}
	group := p.Multi.Group
	if group == oldID {
		group = newID
	}
	for _, m := range a.customPacks.List() {
		if m.Multi == nil || (m.Multi.Group != oldID && m.Multi.Group != group && m.ID != newID) {
			continue
		}
		if m.Multi.Parent == oldID {
			_ = multibuild.SetParent(a.gameDir(m.ID), newID)
		}
		_, _, _ = a.customPacks.Update(m.ID, func(x *custompack.Pack) error {
			for _, ref := range []*string{&x.Multi.Group, &x.Multi.Parent, &x.Multi.CopiedFrom, &x.Multi.ExportID, &x.Multi.ShareID} {
				if *ref == oldID {
					*ref = newID
				}
			}
			return nil
		})
	}
	_ = multibuild.RenameMember(a.gameDir(group), oldID, newID)
}

// ── Однакові налаштування гри ────────────────────────────────────────────

const gameOptions = "options.txt"

// SetSameOptions вмикає чи вимикає однакові керування, звук і графіку в усіх варіантах.
// За початкові беруться налаштування збірки id, а якщо гру в ній ще не запускали — першої, де вони є.
func (a *App) SetSameOptions(id string, on bool) error {
	root := a.groupOf(id)
	multiMu.Lock()
	defer multiMu.Unlock()
	group := a.multiGroup(root)
	if !on {
		for path := range multibuild.LoadShared(a.gameDir(root)).Files {
			if err := group.Unshare(path); err != nil {
				return err
			}
		}
		return nil
	}
	start, members := "", []string{}
	for _, m := range a.multiMembers(root) {
		members = append(members, m.ID)
		if pathExists(filepath.Join(a.gameDir(m.ID), gameOptions)) && (start == "" || m.ID == id) {
			start = m.ID
		}
	}
	if start == "" {
		return errors.New("спершу запустіть гру хоч раз: налаштувань ще немає")
	}
	return group.Share(gameOptions, multibuild.LevelParams, members, start, nil, multibuild.DefaultExclude)
}

// GetConflictDiff — параметри, змінені у двох варіантах по-різному.
func (a *App) GetConflictDiff(root, path string) ([]multibuild.DiffRow, error) {
	multiMu.Lock()
	defer multiMu.Unlock()
	return a.multiGroup(root).Diff(path)
}

// ResolveConflict застосовує вибір гравця.
func (a *App) ResolveConflict(root, path string, picks map[string]string) error {
	multiMu.Lock()
	defer multiMu.Unlock()
	return a.multiGroup(root).Resolve(path, picks)
}

// UndoSharedChange повертає попередні спільні значення.
func (a *App) UndoSharedChange(root, path string) error {
	multiMu.Lock()
	defer multiMu.Unlock()
	return a.multiGroup(root).Undo(path)
}
