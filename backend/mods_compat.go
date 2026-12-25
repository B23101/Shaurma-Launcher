package main

import (
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
	"sort"
	"strings"
)

// extraLoadersForPack повертає додаткові лоадери, які збірка packID приймає понад свій основний лоадер.
func (a *App) extraLoadersForPack(packID, loader string) []string {
	loader = strings.ToLower(loader)
	if family := api.LoaderFamily(loader); packID != "" && len(family) > 1 {
		return family[1:]
	}
	if packID == "" || (loader != "forge" && loader != "neoforge") {
		return nil
	}
	mods, err := a.modMgr.ScanModsFull(a.instanceModsDir(packID))
	if err != nil || !modmatch.HasSinytraConnector(mods) {
		return nil
	}
	return []string{"fabric"}
}

// Локальний парсер (parseJar) читає лише файли метаданих.
// verifyIncompatibleModsOnline звіряє через мережу лише ТІ моди зі списку.
func (a *App) verifyIncompatibleModsOnline(packID string, mods []model.ModEntry, buildLoader string, connectorPresent bool) {
	buildLoader = strings.ToLower(buildLoader)
	if buildLoader == "" {
		return
	}
	type target struct {
		idx  int
		path string
	}
	var targets []target
	modsDir := a.instanceModsDir(packID)
	for i := range mods {
		if !mods[i].Incompatible {
			continue
		}
		targets = append(targets, target{idx: i, path: a.modMgr.ResolveJarPath(modsDir, mods[i].FileName)})
	}
	if len(targets) == 0 {
		return
	}

	for _, tg := range targets {
		loaders := a.onlineLoadersForJar(tg.path)
		if len(loaders) == 0 {
			continue
		}
		for _, l := range loaders {
			if modmatch.LoadersCompatible(buildLoader, strings.ToLower(l), connectorPresent) {
				mods[tg.idx].Incompatible = false
				mods[tg.idx].IncompatibleReason = ""
				mods[tg.idx].ViaConnector = !modmatch.LoadersCompatible(buildLoader, strings.ToLower(l), false)
				mods[tg.idx].Loaders = modmatch.MergeLoaders(mods[tg.idx].Loaders, loaders)
				break
			}
		}
	}
}

// onlineLoadersForJar повертає список лоадерів файлу за даними Modrinth.
func (a *App) onlineLoadersForJar(jarPath string) []string {
	sha1hex, err := fsutil.SHA1File(jarPath)
	if err != nil || sha1hex == "" {
		return nil
	}
	sha1hex = strings.ToLower(sha1hex)

	if loaders, ok := a.caches().onlineLoaders.Get(sha1hex); ok {
		return loaders
	}

	var loaders []string

	if a.modrinth != nil {
		if v, err := a.modrinth.GetVersionByHash(sha1hex); err == nil && v != nil {
			loaders = append(loaders, v.Loaders...)
		}
	}

	if len(loaders) == 0 {
		if cf := a.cfClient(); cf != nil && cf.HasAPIKey() {
			if fp, err := export.Murmur2Fingerprint(jarPath); err == nil {
				if matches, err := cf.ResolveFingerprints([]string{fp}); err == nil {
					if m, ok := matches[fp]; ok {
						if info, err := cf.GetModFile(m.ProjectID, m.FileID); err == nil && info != nil {
							loaders = append(loaders, info.ModLoaders...)
						}
					}
				}
			}
		}
	}

	a.caches().onlineLoaders.Set(sha1hex, loaders)

	return loaders
}

// attachDuplicateFlags позначає IsDuplicate для всіх модів.
func (a *App) attachDuplicateFlags(mods []model.ModEntry) {
	counts := map[string]int{}
	for i := range mods {
		if mods[i].ID != "" {
			counts[mods[i].ID]++
		}
	}
	for i := range mods {
		mods[i].IsDuplicate = mods[i].ID != "" && counts[mods[i].ID] > 1
	}
}

// VerifyIncompatibleMods — друга, мережева хвиля перевірки сумісності.
func (a *App) VerifyIncompatibleMods(packID, mcVersion, loader string) []model.ModEntry {
	mods := a.ScanModsFull(packID)
	connectorPresent := modmatch.HasSinytraConnector(mods)
	modmatch.AttachLoaderCompat(mods, loader, connectorPresent)

	before := make(map[string]bool, len(mods))
	for i := range mods {
		before[mods[i].FileName] = mods[i].Incompatible
	}

	a.verifyIncompatibleModsOnline(packID, mods, loader, connectorPresent)

	changed := make([]model.ModEntry, 0)
	for i := range mods {
		if before[mods[i].FileName] != mods[i].Incompatible {
			changed = append(changed, mods[i])
		}
	}
	maybeReleaseMemory()
	return changed
}

// attachMissingDeps рахує відсутні залежності локально (без мережі).
func (a *App) attachMissingDeps(mods []model.ModEntry) {
	present := map[string]bool{}
	for i := range mods {
		if mods[i].ID != "" {
			present[mods[i].ID] = true
		}
		for _, p := range mods[i].Provides {
			if p != "" {
				present[p] = true
			}
		}
	}
	for i := range mods {
		if !mods[i].Enabled {
			continue
		}
		var missing []string
		for _, d := range mods[i].DependsOn {
			if !present[d] {
				missing = append(missing, d)
			}
		}
		mods[i].MissingDeps = missing
		mods[i].HasMissingDeps = len(missing) > 0
	}
}

// softSuggestDeps — залежності, які в mods.toml позначені обов'язковими, але мод без них запускається.
var softSuggestDeps = map[string]bool{"ponder": true}

// GetSuggestedMods — рекомендовані моди для вкладки «Контент» збірки.
func (a *App) GetSuggestedMods(packID, mcVersion, loader string) []model.SuggestedMod {
	if a.cfg.GetSettings().DisableModSuggestions {
		return nil
	}
	if mcVersion == "" || loader == "" {
		return nil
	}
	mods := a.ScanModsFull(packID)
	modmatch.AttachLoaderCompat(mods, loader, modmatch.HasSinytraConnector(mods))
	a.attachMissingDeps(mods)

	requiredBy := map[string][]string{}
	for _, m := range mods {
		if !m.Enabled {
			continue
		}
		for _, dep := range m.MissingDeps {
			if softSuggestDeps[dep] {
				continue
			}
			name := m.Name
			if name == "" {
				name = m.FileName
			}
			requiredBy[dep] = append(requiredBy[dep], name)
		}
	}
	if len(requiredBy) == 0 {
		return nil
	}

	depIDs := make([]string, 0, len(requiredBy))
	for id := range requiredBy {
		depIDs = append(depIDs, id)
	}
	sort.Strings(depIDs)
	if len(depIDs) > 6 {
		depIDs = depIDs[:6]
	}

	loaderLower := strings.ToLower(loader)
	out := make([]model.SuggestedMod, 0, len(depIDs))
	for _, depID := range depIDs {
		if cached, ok := a.caches().suggest.Get(depID); ok {
			if cached != nil {
				cached.RequiredBy = requiredBy[depID]
				out = append(out, *cached)
			}
			continue
		}
		info := a.modrinth.ResolveModInfo(depID, mcVersion, loaderLower)
		if info == nil {
			a.caches().suggest.Set(depID, nil)
			continue
		}
		sm := model.SuggestedMod{
			DepID: depID, ProjectID: info.ProjectID, Slug: info.Slug,
			Name: info.Title, IconURL: info.IconURL, RequiredBy: requiredBy[depID],
		}
		a.caches().suggest.Set(depID, &sm)
		out = append(out, sm)
	}
	return out
}

// InstallSuggestedMod встановлює одну рекомендацію з блоку «Рекомендовані моди» (вкладка Контент).
func (a *App) InstallSuggestedMod(packID, depID, mcVersion, loader string) model.DependencyResult {
	if err := a.errPackRunning(packID); err != nil {
		return model.DependencyResult{Success: false, Message: err.Error()}
	}
	if err := a.modsLockedErr(packID, ""); err != nil {
		return model.DependencyResult{Success: false, Message: err.Error()}
	}
	res := a.modrinth.ResolveDependency(depID, mcVersion, strings.ToLower(loader), a.instanceModsDir(packID))
	if res.Success {
	}
	return res
}

func (a *App) FindDuplicateMods(packID string) []model.DuplicateModGroup {
	return modmatch.DuplicateGroups(a.ScanModsFull(packID))
}

// CheckPreLaunchModIssues — перевірка дублікатів модів (без перевірки залежностей).
func (a *App) CheckPreLaunchModIssues(packID string) model.PreLaunchModIssues {
	var out model.PreLaunchModIssues
	mods, _ := a.modMgr.ListMods(a.instanceModsDir(packID))
	if mods == nil {
		mods = []model.ModEntry{}
	}
	out.Duplicates = modmatch.DuplicateGroups(mods)
	if cp, ok := a.customPacks.Get(packID); ok {
		for _, bm := range cp.BlockedMods {
			if !bm.Downloaded {
				out.BlockedMods = append(out.BlockedMods, bm.FileName)
			}
		}
	}
	if out.Duplicates == nil {
		out.Duplicates = []model.DuplicateModGroup{}
	}
	out.MissingDeps = []string{}
	if out.BlockedMods == nil {
		out.BlockedMods = []string{}
	}
	out.HasIssues = len(out.Duplicates) > 0 || len(out.BlockedMods) > 0
	return out
}
