package main

import (
	"errors"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	syncengine "shaurma-launcher-backend/internal/sync"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// filterCompatibleEntries перевіряє кожен хіт пошуку на реальну сумісність з (mcVersion, loader).
func (a *App) filterCompatibleEntries(entries []model.BrowserEntry, projectType, mcVersion, loader string, extraLoaders []string) []model.BrowserEntry {
	if len(entries) == 0 {
		return entries
	}
	if loader != "" && !catalog.LoaderApplies(projectType) {
		loader = ""
		extraLoaders = nil
	}
	loader = strings.ToLower(loader)

	keep := make([]bool, len(entries))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, e := range entries {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, e model.BrowserEntry) {
			defer crashguard.Recover("filterCompatibleEntries")
			defer wg.Done()
			defer func() { <-sem }()
			ok, _ := a.browserEntryCompatibility(e, mcVersion, loader, extraLoaders)
			keep[i] = ok
		}(i, e)
	}
	wg.Wait()

	out := make([]model.BrowserEntry, 0, len(entries))
	for i, e := range entries {
		if keep[i] {
			e.CompatibilityUnconfirmed = false
			out = append(out, e)
		}
	}
	return out
}

func (a *App) filterCompatibleEntriesAsync(entries []model.BrowserEntry, projectType, mcVersion, loader string, extraLoaders []string) {
	if len(entries) == 0 || mcVersion == "" {
		return
	}
	if loader != "" && !catalog.LoaderApplies(projectType) {
		loader = ""
		extraLoaders = nil
	}
	loader = strings.ToLower(loader)
	go func() {
		defer crashguard.Recover("filterCompatibleEntriesAsync")
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for _, e := range entries {
			wg.Add(1)
			sem <- struct{}{}
			go func(e model.BrowserEntry) {
				defer crashguard.Recover("filterCompatibleEntriesAsync")
				defer wg.Done()
				defer func() { <-sem }()
				ok, confirmed := a.browserEntryCompatibilityCached(e, mcVersion, loader, extraLoaders)
				a.emit("browser:compat", map[string]interface{}{
					"source":      e.Source,
					"projectId":   e.ProjectID,
					"compatible":  ok,
					"unconfirmed": !confirmed,
				})
			}(e)
		}
		wg.Wait()
	}()
}

// compatResult — закешована відповідь «чи є в проєкту версія для збірки».
type compatResult struct {
	ok, confirmed bool
}

func compatCacheKey(source, projectID, mcVersion, loader string, extraLoaders []string) string {
	key := source + "|" + projectID + "|" + mcVersion + "|" + loader
	if len(extraLoaders) > 0 {
		key += "|+" + strings.Join(extraLoaders, ",")
	}
	return key
}

func (a *App) browserEntryCompatibilityCached(e model.BrowserEntry, mcVersion, loader string, extraLoaders []string) (ok bool, confirmed bool) {
	key := compatCacheKey(e.Source, e.ProjectID, mcVersion, loader, extraLoaders)
	if c, found := a.caches().compat.Get(key); found {
		return c.ok, c.confirmed
	}

	ok, confirmed = a.browserEntryCompatibility(e, mcVersion, loader, extraLoaders)

	if confirmed {
		a.caches().compat.Set(key, compatResult{ok: ok, confirmed: confirmed})
	}
	return ok, confirmed
}

// browserEntryCompatible — чи має проєкт хоч одну версію під (mcVersion, loader).
func (a *App) browserEntryCompatible(e model.BrowserEntry, mcVersion, loader string, extraLoaders []string) bool {
	ok, _ := a.browserEntryCompatibility(e, mcVersion, loader, extraLoaders)
	return ok
}

func (a *App) browserEntryCompatibility(e model.BrowserEntry, mcVersion, loader string, extraLoaders []string) (ok bool, confirmed bool) {
	ok, confirmed = a.browserEntryCompatibilitySingle(e, mcVersion, loader)
	if ok || !confirmed {
		return ok, confirmed
	}
	for _, extra := range extraLoaders {
		extra = strings.TrimSpace(extra)
		if extra == "" || strings.EqualFold(extra, loader) {
			continue
		}
		extraOk, extraConfirmed := a.browserEntryCompatibilitySingle(e, mcVersion, extra)
		if extraOk {
			return true, true
		}
		if !extraConfirmed {
			confirmed = false
		}
	}
	return false, confirmed
}

// browserEntryCompatibilitySingle перевіряє сумісність з одним конкретним лоадером.
func (a *App) browserEntryCompatibilitySingle(e model.BrowserEntry, mcVersion, loader string) (ok bool, confirmed bool) {
	const attempts = 4
	switch e.Source {
	case "modrinth":
		var lastErr error
		for i := 0; i < attempts; i++ {
			vs, err := a.modrinth.GetProjectVersions(e.ProjectID, mcVersion, loader)
			if err == nil {
				return len(vs) > 0, true
			}
			lastErr = err
			time.Sleep(time.Duration(i+1) * 400 * time.Millisecond)
		}
		_ = lastErr
		return compatFromEntryMeta(e, mcVersion, loader), true
	case "curseforge":
		id, err := strconv.Atoi(e.ProjectID)
		if err != nil {
			return false, true
		}
		for i := 0; i < attempts; i++ {
			files, err := a.cfClient().GetModFiles(id, mcVersion, loader)
			if err == nil {
				return len(files) > 0, true
			}
			if errors.Is(err, custompack.ErrCurseForgeKey) {
				break
			}
			time.Sleep(time.Duration(i+1) * 400 * time.Millisecond)
		}
		return compatFromEntryMeta(e, mcVersion, loader), true
	default:
		return true, true
	}
}

func compatFromEntryMeta(e model.BrowserEntry, mcVersion, loader string) bool {
	if loader == "" || len(e.Loaders) == 0 {
		return true
	}
	for _, l := range e.Loaders {
		if strings.EqualFold(l, loader) {
			return true
		}
	}
	return false
}

func browserEntryDuplicateName(name string, list []model.BrowserEntry) bool {
	if name == "" {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(name))
	for _, e := range list {
		if strings.ToLower(strings.TrimSpace(e.Name)) == target {
			return true
		}
	}
	return false
}

type BrowserCompatiblePack struct {
	PackID            string `json:"packId"`
	Name              string `json:"name"`
	IconURL           string `json:"iconUrl"`
	Icon              string `json:"icon,omitempty"`
	Color             string `json:"color"`
	MCVersion         string `json:"mcVersion"`
	Loader            string `json:"loader"`
	AlreadyInstalled  bool   `json:"alreadyInstalled"`
	InstalledFileName string `json:"installedFileName,omitempty"`
	Whitelisted       bool   `json:"whitelisted,omitempty"`
	Unconfirmed       bool   `json:"unconfirmed,omitempty"`
}

// GetBrowserCompatiblePacks повертає кастомні збірки, у які можна встановити контент проєкту.
func (a *App) GetBrowserCompatiblePacks(source, projectID, projectType, contentDir, versionID string) []BrowserCompatiblePack {
	packs := a.customPacks.List()
	var version *catalog.Version
	if versionID != "" {
		if all, err := a.GetBrowserProjectVersions(source, projectID, projectType, "", ""); err == nil {
			for i := range all {
				if all[i].ID == versionID {
					version = &all[i]
					break
				}
			}
		}
		if version == nil {
			return nil
		}
	}

	var whitelisted []BrowserCompatiblePack
	var wlDone chan struct{}
	if projectType == "mod" || projectType == "resourcepack" || projectType == "shader" {
		wlDone = make(chan struct{})
		go func() {
			defer crashguard.Recover("GetBrowserCompatiblePacks")
			defer close(wlDone)
			if projectType == "mod" {
				whitelisted = a.whitelistedShaurmaPacks(source, projectID, contentDir)
			} else {
				whitelisted = a.shaurmaPacksForLooks(source, projectID, projectType, contentDir, version)
			}
		}()
	}

	type candidate struct {
		pack   int
		loader string
		key    string
	}
	var cands []candidate
	for i, p := range packs {
		if p.MCVersion == "" {
			continue
		}
		if catalog.LoaderApplies(projectType) {
			pl := strings.ToLower(p.Loader)
			if pl == "" || pl == "vanilla" || pl == "datapack" {
				continue
			}
		}
		loader := catalog.EffectiveLoader(projectType, p.Loader)

		if version != nil {
			if !slices.Contains(version.GameVersions, p.MCVersion) {
				continue
			}
			if catalog.LoaderApplies(projectType) && p.Loader != "" && p.Loader != "vanilla" && p.Loader != "datapack" {
				if !api.LoaderFits(version.Loaders, p.Loader) && !catalog.MatchesAny(version.Loaders, a.extraLoadersForPack(p.ID, p.Loader)) {
					continue
				}
			}
		}
		if contentDir == "mods" && a.modsLockedErr(p.ID, "") != nil {
			continue
		}
		cands = append(cands, candidate{pack: i, loader: loader, key: p.MCVersion + "|" + strings.ToLower(loader)})
	}

	results := versionsForTargets(a, source, projectID, projectType, cands, func(c candidate) (string, string, string) {
		return c.key, packs[c.pack].MCVersion, c.loader
	})

	out := make([]BrowserCompatiblePack, 0, len(cands))
	for _, c := range cands {
		p := packs[c.pack]
		r := results[c.key]
		if r.err == nil && len(r.versions) == 0 {
			r.versions, _, r.err = a.versionsForPack(p.ID, source, projectID, projectType, p.MCVersion, c.loader)
		}
		if r.err == nil && len(r.versions) == 0 {
			continue
		}
		cp := BrowserCompatiblePack{
			PackID:      p.ID,
			Name:        p.Name,
			IconURL:     a.packAssetURL(p, p.IconPath),
			Icon:        p.Icon,
			Color:       p.Color,
			MCVersion:   p.MCVersion,
			Loader:      p.Loader,
			Unconfirmed: r.err != nil,
		}
		if contentDir != "" && len(r.versions) > 0 {
			if fileName := r.versions[0].FileName; fileName != "" {
				abs := filepath.Join(a.gameDir(p.ID), contentDir, fileName)
				if st, err := os.Stat(abs); err == nil && !st.IsDir() {
					cp.AlreadyInstalled = true
					cp.InstalledFileName = fileName
				}
			}
		}
		out = append(out, cp)
	}

	if wlDone != nil {
		<-wlDone
		out = append(out, whitelisted...)
	}
	return out
}

// targetVersions — версії проєкту під одну пару (mc, loader) цілі.
type targetVersions struct {
	versions []catalog.Version
	err      error
}

// browserCompatWorkers — скільки пар (mc, loader) перевіряємо одночасно.
const browserCompatWorkers = 6

// versionsForTargets робить один запит версій на кожну унікальну пару.
func versionsForTargets[T any](a *App, source, projectID, projectType string, targets []T, keyOf func(T) (string, string, string)) map[string]targetVersions {
	type job struct{ key, mc, loader string }
	seen := map[string]bool{}
	var jobs []job
	for _, t := range targets {
		key, mc, loader := keyOf(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		jobs = append(jobs, job{key, mc, loader})
	}
	out := make(map[string]targetVersions, len(jobs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, browserCompatWorkers)
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer crashguard.Recover("versionsForTargets")
			defer wg.Done()
			defer func() { <-sem }()
			versions, err := a.GetBrowserProjectVersions(source, projectID, projectType, j.mc, j.loader)
			for retry := 1; err != nil && retry < 3 && !errors.Is(err, custompack.ErrCurseForgeKey); retry++ {
				time.Sleep(time.Duration(retry) * 300 * time.Millisecond)
				versions, err = a.GetBrowserProjectVersions(source, projectID, projectType, j.mc, j.loader)
			}
			mu.Lock()
			out[j.key] = targetVersions{versions: versions, err: err}
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	return out
}

// shaurmaPacksForLooks — завантажені шаурма-збірки, куди підходить ресурспак чи шейдер. На гру вони не
// впливають, тож білий список їм не потрібен, а перевірка файлів чужого в цих теках не чіпає.
func (a *App) shaurmaPacksForLooks(source, projectID, projectType, contentDir string, version *catalog.Version) []BrowserCompatiblePack {
	if a.packs == nil {
		return nil
	}
	index, err := a.packs.GetPackIndex()
	if err != nil {
		return nil
	}
	var mine []api.PackIndexEntry
	for _, p := range index {
		if p.MCVersion != "" && a.shaurmaPackInstalled(p.ID) && (version == nil || slices.Contains(version.GameVersions, p.MCVersion)) {
			mine = append(mine, p)
		}
	}
	results := versionsForTargets(a, source, projectID, projectType, mine, func(p api.PackIndexEntry) (string, string, string) {
		return p.MCVersion, p.MCVersion, ""
	})
	var out []BrowserCompatiblePack
	for _, p := range mine {
		r := results[p.MCVersion]
		if r.err == nil && len(r.versions) == 0 {
			continue
		}
		cp := BrowserCompatiblePack{PackID: p.ID, Name: p.Name, IconURL: p.IconURL, Color: p.Color, MCVersion: p.MCVersion, Loader: p.LoaderType,
			Whitelisted: true, Unconfirmed: r.err != nil}
		if len(r.versions) > 0 && r.versions[0].FileName != "" {
			if st, err := os.Stat(filepath.Join(a.gameDir(p.ID), contentDir, r.versions[0].FileName)); err == nil && !st.IsDir() {
				cp.AlreadyInstalled, cp.InstalledFileName = true, r.versions[0].FileName
			}
		}
		out = append(out, cp)
	}
	return out
}

// whitelistedShaurmaPacks повертає шаурма-збірки.
func (a *App) whitelistedShaurmaPacks(source, projectID, contentDir string) []BrowserCompatiblePack {
	if a.packs == nil {
		return nil
	}
	index, err := a.packs.GetPackIndex()
	if err != nil || len(index) == 0 {
		return nil
	}
	out := make([]BrowserCompatiblePack, 0, 4)
	for _, p := range index {
		entries, err := a.packs.GetPackWhitelist(p.ID)
		if err != nil {
			continue
		}
		var matched *syncengine.WhitelistEntry
		for i := range entries {
			e := &entries[i]
			if e.Platform == source && e.ProjectID == projectID {
				matched = e
				break
			}
		}
		if matched == nil {
			continue
		}
		cp := BrowserCompatiblePack{
			PackID:      p.ID,
			Name:        p.Name,
			IconURL:     p.IconURL,
			Color:       p.Color,
			MCVersion:   p.MCVersion,
			Loader:      p.LoaderType,
			Whitelisted: true,
		}
		if contentDir != "" {
			loader := catalog.EffectiveLoader("mod", p.LoaderType)
			fileName := a.browserLatestFileName(source, projectID, "mod", p.MCVersion, loader)
			if fileName != "" {
				abs := filepath.Join(a.gameDir(p.ID), contentDir, fileName)
				if st, err := os.Stat(abs); err == nil && !st.IsDir() {
					cp.AlreadyInstalled = true
					cp.InstalledFileName = fileName
				}
			}
		}
		out = append(out, cp)
	}
	return out
}

// browserLatestFileName — ім'я файлу останньої версії проєкту під (mc, loader) для даного типу контенту.
func (a *App) browserLatestFileName(source, projectID, projectType, mcVersion, loader string) string {
	versions, err := a.GetBrowserProjectVersions(source, projectID, projectType, mcVersion, loader)
	if err != nil || len(versions) == 0 {
		return ""
	}
	return versions[0].FileName
}
