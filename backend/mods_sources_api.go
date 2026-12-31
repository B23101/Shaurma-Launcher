package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modsource"
)

func (a *App) packSourceStore(packID string) modsource.Store {
	if t, ok := a.serverForModTarget(packID); ok {
		return modsource.Store{Root: t.srv.Dir, Name: t.contentDir}
	}
	return modsource.Store{Root: a.packDir(packID, ""), Name: modsource.NameMods}
}

// GetModSources повертає прикріплені джерела збірки.
func (a *App) GetModSources(packID string) (modsource.View, error) {
	if packID == "" {
		return modsource.View{Sources: []modsource.SourceView{}}, fmt.Errorf("не вказано packID")
	}
	a.flushPendingMods(packID)
	return a.modSourcesView(packID)
}

// PickModSourceFile — діалог вибору одного .jar як джерела.
func (a *App) PickModSourceFile() (string, error) {
	p := bridgeDialogOpenFile("Оберіть jar-файл мода (джерело)", false, map[string][]string{
		"Mod files (*.jar)": {"jar"},
	})
	return p, nil
}

// PickModSourceFolder — діалог вибору теки модів як джерела.
func (a *App) PickModSourceFolder() (string, error) {
	p := bridgeDialogOpenFile("Оберіть теку модів (джерело)", true, nil)
	return p, nil
}

// AddModSource прикріплює джерело (kind: "file" | "folder") і одразу синхронізує mods/.
// Під час гри нові моди копіюються одразу, а зайняті файли оновляться після її зупинки.
func (a *App) AddModSource(packID, kind, path string) (modsource.View, error) {
	return a.addModSource(packID, kind, path, nil, nil)
}

func (a *App) addModSource(packID, kind, path string, skip, extra []string) (modsource.View, error) {
	empty := modsource.View{Sources: []modsource.SourceView{}}
	if err := a.modSourcesAllowedErr(packID); err != nil {
		return empty, err
	}
	if err := a.shareLockErr("build", packID); err != nil {
		return empty, err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	a.applyPendingMods(packID)
	if kind == modsource.KindFolder {
		if err := a.checkFolderSourceNotMirror(packID, path); err != nil {
			return empty, err
		}
	}
	if kind == modsource.KindFile {
		switch mods.InspectJar(path).Status {
		case mods.JarBroken:
			return empty, errors.New("файл пошкоджений або ще не дописаний: це не справжній jar")
		case mods.JarSources:
			return empty, errors.New("у цьому jar немає мода — лише вихідний код або документація")
		}
	}
	st := a.packSourceStore(packID)
	src, err := st.Add(kind, path, a.instanceModsDir(packID))
	if err != nil {
		return empty, err
	}
	if kind == modsource.KindPick {
		if err := st.SetPick(src.ID, skip, extra); err != nil {
			return empty, err
		}
	}
	_ = a.modTrust().AddSource(path)
	return a.syncAndView(packID)
}

// syncAndView копіює моди з джерел і повертає оновлений перелік. Викликати під modSourcesMu.
func (a *App) syncAndView(packID string) (modsource.View, error) {
	empty := modsource.View{Sources: []modsource.SourceView{}}
	res := a.syncPackSources(packID, func(p modsource.Progress) {
		a.emit("mods:sources:progress", map[string]any{
			"packId": packID, "done": p.Done, "total": p.Total,
			"file": p.File, "action": p.Action, "percent": p.Percent,
		})
	})
	a.invalidateModUpdateCache(packID)
	if len(res.Errors) > 0 {
		return empty, fmt.Errorf("не вдалося скопіювати: %s", res.Errors[0])
	}
	return a.modSourcesView(packID)
}

// modSourcesAllowedErr — чи може таргет мати «єдині джерела».
func (a *App) modSourcesAllowedErr(packID string) error {
	if isServerModTarget(packID) {
		return nil
	}
	build, err := a.resolveLaunchBuild(packID)
	if err != nil {
		return err
	}
	if build.IsShaurma {
		return fmt.Errorf("для офіційних Shaurma-збірок джерела модів недоступні")
	}
	return nil
}

// RemoveModSource відкріплює джерело. Копія файлового джерела під час гри видалиться після її зупинки.
func (a *App) RemoveModSource(packID, sourceID string) (modsource.View, error) {
	if err := a.shareLockErr("build", packID); err != nil {
		return modsource.View{Sources: []modsource.SourceView{}}, err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	st := a.packSourceStore(packID)
	if err := st.Detach(sourceID, a.instanceModsDir(packID), a.modTargetRunning(packID)); err != nil {
		return modsource.View{Sources: []modsource.SourceView{}}, err
	}
	a.invalidateModUpdateCache(packID)
	return a.modSourcesView(packID)
}

// SyncModSources — ручний «оновити зараз» з діалогу джерел.
func (a *App) SyncModSources(packID string) (modsource.Result, error) {
	if err := a.shareLockErr("build", packID); err != nil {
		return modsource.Result{}, err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	a.applyPendingMods(packID)
	res := a.syncPackSources(packID, func(p modsource.Progress) {
		a.emit("mods:sources:progress", map[string]any{
			"packId": packID, "done": p.Done, "total": p.Total,
			"file": p.File, "action": p.Action, "percent": p.Percent,
		})
	})
	if res.Changed() {
		a.invalidateModUpdateCache(packID)
	}
	return res, nil
}

// syncPackSources — спільне ядро для запуску, експорту та ручної синхронізації.
func (a *App) syncPackSources(packID string, progress func(modsource.Progress)) modsource.Result {
	res := modsource.Result{Missing: []modsource.Missing{}, Errors: []string{}}
	if a.modSourcesAllowedErr(packID) != nil {
		return res
	}
	st := a.packSourceStore(packID)
	sync := st.Sync
	if a.modTargetRunning(packID) {
		sync = st.SyncLive
	}
	r, err := sync(a.instanceModsDir(packID), progress)
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	return r
}

// syncSourcesForLaunch — крок запуску гри: оновлює моди збірки sourceID.
// Прогрес і попередження належать запущеній збірці launchID (для варіанта sourceID — це його основа).
func (a *App) syncSourcesForLaunch(sourceID, launchID string) {
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	a.applyPendingMods(sourceID)
	st := a.packSourceStore(sourceID)
	if cfg, err := st.Load(); err != nil || len(cfg.Sources) == 0 {
		return
	}
	a.emitLaunchProgressPct(launchID, LaunchStageModSources, "Перевірка модів із джерел…", 0)
	res := a.syncPackSources(sourceID, func(p modsource.Progress) {
		msg := "Перевірка модів із джерел…"
		switch {
		case p.Action == "copy" && p.File != "":
			msg = fmt.Sprintf("Оновлення мода: %s (%d/%d)", p.File, p.Done+1, p.Total)
		case p.Action == "remove" && p.File != "":
			msg = fmt.Sprintf("Видалення мода: %s (%d/%d)", p.File, p.Done+1, p.Total)
		case p.File != "":
			msg = fmt.Sprintf("Перевірка мода: %s (%d/%d)", p.File, p.Done, p.Total)
		}
		a.emitLaunchProgressPct(launchID, LaunchStageModSources, msg, p.Percent)
	})
	if res.Changed() {
		a.invalidateModUpdateCache(sourceID)
	}
	a.emitLaunchIssues(launchID, a.sourceIssues(sourceID, res))
}

// syncSourcesForExport — крок пакування у модпак (будь-який формат).
func (a *App) syncSourcesForExport(packID string) error {
	if _, err := a.assembleVariant(packID, nil); err != nil {
		return fmt.Errorf("збирання варіанта перед пакуванням: %w", err)
	}
	return a.syncSourceChain(packID, map[string]bool{}, func(id string) func(modsource.Progress) {
		return func(p modsource.Progress) {
			a.emit("export:progress", map[string]any{
				"packId":   id,
				"stage":    "mod_sources",
				"current":  p.Done,
				"total":    p.Total,
				"fileName": p.File,
				"percent":  p.Percent,
			})
		}
	}(packID))
}

// syncSourceChain оновлює mods/ збірки packID із її джерел.
func (a *App) syncSourceChain(packID string, visited map[string]bool, progress func(modsource.Progress)) error {
	if visited[packID] {
		return nil
	}
	visited[packID] = true
	st := a.packSourceStore(packID)
	cfg, err := st.Load()
	if err != nil || len(cfg.Sources) == 0 {
		return nil
	}
	for _, src := range cfg.Sources {
		dir := src.Path
		if src.Kind == modsource.KindFile {
			dir = filepath.Dir(src.Path)
		}
		for _, owner := range a.modTargetsWithDir(dir, packID) {
			if visited[owner] {
				continue
			}
			if err := a.syncSourceChain(owner, visited, progress); err != nil {
				return fmt.Errorf("джерело «%s»: %w", a.modTargetTitle(owner), err)
			}
		}
	}
	res := a.syncPackSources(packID, progress)
	if res.Changed() {
		a.invalidateModUpdateCache(packID)
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("не вдалося оновити моди з джерел перед пакуванням: %s", res.Errors[0])
	}
	return nil
}

// modTargetsWithDir — таргети (збірки та сервери), чия тека модів/плагінів збігається з dir.
func (a *App) modTargetsWithDir(dir, exceptID string) []string {
	if dir == "" {
		return nil
	}
	seen := map[string]bool{exceptID: true}
	var out []string
	check := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if modsource.SamePath(a.instanceModsDir(id), dir) {
			out = append(out, id)
		}
	}
	for id := range a.cfg.AllInstanceConfigs() {
		check(id)
	}
	if a.customPacks != nil {
		for _, p := range a.customPacks.List() {
			check(p.ID)
		}
	}
	if a.srvAPI != nil {
		for id := range a.srvAPI.Store().LoadAll() {
			check(modTargetServerMods + id)
			check(modTargetServerPlugins + id)
		}
	}
	return out
}

// modTargetTitle — людська назва цілі для повідомлень про помилки.
func (a *App) modTargetTitle(id string) string {
	if t, ok := a.serverForModTarget(id); ok {
		return t.srv.Name
	}
	if a.customPacks != nil {
		if p, ok := a.customPacks.Get(id); ok && p.Name != "" {
			return p.Name
		}
	}
	return id
}

func (a *App) checkFolderSourceNotMirror(packID, path string) error {
	for id := range a.cfg.AllInstanceConfigs() {
		if id == packID {
			continue
		}
		if !modsource.SamePath(a.instanceModsDir(id), path) {
			continue
		}
		if f, err := a.packSourceStore(id).Load(); err == nil {
			if fs := f.FolderSource(); fs != nil {
				return fmt.Errorf("ця тека сама є дзеркалом іншого джерела (%s) — оберіть оригінальну теку", fs.Path)
			}
		}
	}
	return nil
}

// modsLockedErr — чи заборонена ручна зміна fileName у mods/ збірки джерелом.
func (a *App) modsLockedErr(packID, fileName string) error {
	if err := a.inheritedModErr(packID, fileName); err != nil {
		return err
	}
	return a.packSourceStore(packID).LockedErr(fileName)
}

// annotatePackMods позначає у списку модів ті, що походять з джерела.
func (a *App) annotatePackMods(packID string, mods []model.ModEntry) {
	a.annotateInheritedMods(packID, mods)
	st := a.packSourceStore(packID)
	cfg, err := st.Load()
	if err != nil || len(cfg.Sources) == 0 {
		return
	}
	for i := range mods {
		if an := st.Annotate(cfg, mods[i].FileName); an != nil {
			mods[i].SourceKind = an.Kind
			mods[i].SourcePath = an.Path
			mods[i].SourceMissing = an.Missing
		}
	}
}
