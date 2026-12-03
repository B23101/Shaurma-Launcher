package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fetch"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
	"shaurma-launcher-backend/internal/mods"
	"strings"
	"sync"
	"time"
)

const modUpdateConcurrency = 6

// mergeCachedUpdateInfo підмішує в щойно відскановані моди.
func (a *App) mergeCachedUpdateInfo(packID, mcVersion, loader string, mods []model.ModEntry) []model.ModEntry {
	if mcVersion == "" || loader == "" {
		return mods
	}
	entry, ok := a.caches().updates.Get(modUpdateCacheKey(packID, mcVersion, loader))
	if !ok {
		return mods
	}
	for i := range mods {
		idx, found := entry.byFile[modCacheFileKey(mods[i].FileName)]
		if !found {
			continue
		}
		c := entry.mods[idx]
		mods[i].HasUpdate = c.HasUpdate
		mods[i].LatestVersion = c.LatestVersion
		mods[i].LatestURL = c.LatestURL
		mods[i].Source = c.Source
		mods[i].ProjectID = c.ProjectID
		mods[i].ProjectSlug = c.ProjectSlug
		if c.IconURL != "" {
			mods[i].IconURL = c.IconURL
		}
		applyRemoteMeta(&mods[i], c.Name, c.Author, c.Version)
		mods[i].Status = "done"
	}
	return mods
}

// ScanModsWithCachedUpdates — те, що фронтенд викликає при відкритті сторінки збірки.
func (a *App) ScanModsWithCachedUpdates(packID, mcVersion, loader string) []model.ModEntry {
	mods := a.ScanModsFull(packID)
	mods = a.mergeCachedUpdateInfo(packID, mcVersion, loader, mods)
	modmatch.AttachLoaderCompat(mods, loader, modmatch.HasSinytraConnector(mods))
	maybeReleaseMemory()
	return mods
}

// RefreshModUpdates — примусова мережева перевірка оновлень (кнопка "Перевірити оновлення" в UI).
func (a *App) RefreshModUpdates(packID, mcVersion, loader string) []model.ModEntry {
	return a.CheckModUpdates(packID, mcVersion, loader)
}

// CheckModUpdates — перевірка оновлень модів збірки.
func (a *App) CheckModUpdates(packID, mcVersion, loader string) []model.ModEntry {
	mods := a.ScanModsFull(packID)
	modmatch.AttachLoaderCompat(mods, loader, modmatch.HasSinytraConnector(mods))
	if mcVersion == "" || loader == "" {
		for i := range mods {
			mods[i].Status = "done"
		}
		return mods
	}
	loaderLow := strings.ToLower(loader)
	cacheKey := modUpdateCacheKey(packID, mcVersion, loaderLow)

	prev, hasPrev := a.caches().updates.Get(cacheKey)

	var mu sync.Mutex
	done := 0
	total := len(mods)
	emit := func() {
		mu.Lock()
		done++
		d := done
		mu.Unlock()
		a.emitModsUpdateProgress(map[string]any{"packId": packID, "done": d, "total": total})
	}
	emitOne := func(m *model.ModEntry) {
		cp := *m
		a.emitModsUpdateOne(map[string]any{"packId": packID, "fileName": cp.FileName, "mod": &cp})
	}

	type pendingMod struct {
		m *model.ModEntry
	}
	var pending []pendingMod
	for i := range mods {
		m := &mods[i]
		if hasPrev {
			if idx, ok := prev.byFile[modCacheFileKey(m.FileName)]; ok {
				c := prev.mods[idx]
				m.HasUpdate = c.HasUpdate
				m.LatestVersion = c.LatestVersion
				m.LatestURL = c.LatestURL
				m.Source = c.Source
				m.ProjectID = c.ProjectID
				m.ProjectSlug = c.ProjectSlug
				m.IconURL = c.IconURL
				applyRemoteMeta(m, c.Name, c.Author, c.Version)
				m.Status = "done"
				emit()
				continue
			}
		}
		if m.Sha1 != "" {
			if cached, ok := a.getModResolveCache(m.Sha1); ok {
				applyModResolveEntry(m, cached)
				m.Status = "done"
				emit()
				continue
			}
		}
		m.Status = "checking"
		emitOne(m)
		pending = append(pending, pendingMod{m})
	}

	var hashes []string
	seenHash := map[string]bool{}
	for _, p := range pending {
		h := p.m.Sha1
		if h != "" && !seenHash[h] {
			seenHash[h] = true
			hashes = append(hashes, h)
		}
	}
	latestByHash := map[string]*api.FullVersion{}
	batchOK := true
	if len(hashes) > 0 {
		types := []string{"release", "beta", "alpha"}
		if !a.cfg.GetSettings().AllowAlphaBetaModUpdates {
			types = []string{"release"}
		}
		if res, err := a.modrinth.GetLatestVersionsByHashesFiltered(hashes, []string{loaderLow}, []string{mcVersion}, types); err == nil {
			latestByHash = res
		} else {
			batchOK = false
		}
	}
	projIDs := []string{}
	seenProj := map[string]bool{}
	for _, fv := range latestByHash {
		if fv != nil && fv.ProjectID != "" && !seenProj[fv.ProjectID] {
			seenProj[fv.ProjectID] = true
			projIDs = append(projIDs, fv.ProjectID)
		}
	}
	projects := map[string]*api.ModrinthProjectInfo{}
	if len(projIDs) > 0 {
		projects, _ = a.modrinth.GetProjectsBatch(projIDs)
	}

	// Моди без назви/версії/автора в jar: версія саме цього файлу (не остання) — до порівняння з останньою.
	var weak []*model.ModEntry
	for _, p := range pending {
		if fv := latestByHash[p.m.Sha1]; fv != nil && fv.ProjectID != "" && modMetaWeak(p.m) {
			weak = append(weak, p.m)
		}
	}
	exactByHash := a.modrinthExactVersions(weak)

	resolved := make([]bool, len(pending))
	for i, p := range pending {
		m := p.m
		fv, ok := latestByHash[m.Sha1]
		if !ok || fv == nil || fv.ProjectID == "" {
			continue
		}
		m.Source = "modrinth"
		m.ProjectID = fv.ProjectID
		title := ""
		if pr := projects[fv.ProjectID]; pr != nil {
			m.IconURL = pr.IconURL
			m.ProjectSlug = pr.Slug
			title = pr.Title
		}
		if modMetaWeak(m) {
			exact := ""
			if ev := exactByHash[m.Sha1]; ev != nil {
				exact = ev.VersionNumber
			}
			author := ""
			if strings.TrimSpace(m.Author) == "" {
				author = a.modrinthProjectAuthor(fv.ProjectID)
			}
			applyRemoteMeta(m, title, author, exact)
		}
		latest := api.FullVersionFile{}
		if pf := fv.PrimaryFile(); pf != nil {
			latest = *pf
		}
		if m.Version != "" && fv.VersionNumber != "" &&
			!modmatch.SameVersion(m.FileName, m.Version, latest.Filename, fv.VersionNumber) {
			m.HasUpdate = true
			m.LatestVersion = fv.VersionNumber
			m.LatestURL = latest.URL
		}
		if m.Sha1 != "" {
			a.setModResolveCache(m.Sha1, m)
		}
		m.Status = "done"
		emit()
		emitOne(m)
		resolved[i] = true
	}

	if batchOK {
		for i, p := range pending {
			if resolved[i] {
				continue
			}
			p.m.Status = "done"
			emit()
			emitOne(p.m)
			resolved[i] = true
		}
	}

	{
		var idx []int
		var items []*model.ModEntry
		for i, p := range pending {
			if !resolved[i] {
				idx = append(idx, i)
				items = append(items, p.m)
			}
		}
		if len(items) > 0 {
			got := a.identifyOnCurseForgeByFingerprint(packID, items, mcVersion, loaderLow)
			for k, ok := range got {
				if !ok {
					continue
				}
				m := items[k]
				if m.Sha1 != "" {
					a.setModResolveCache(m.Sha1, m)
				}
				m.Status = "done"
				emit()
				emitOne(m)
				resolved[idx[k]] = true
			}
		}
	}

	sem := make(chan struct{}, modUpdateConcurrency)
	var wg sync.WaitGroup
	for i, p := range pending {
		if resolved[i] {
			continue
		}
		m := p.m
		wg.Add(1)
		go func() {
			defer crashguard.Recover("CheckModUpdates")
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if projID, ok := a.findModOnModrinth(m, mcVersion, loaderLow); ok {
				m.Source = "modrinth"
				m.ProjectID = projID
				if opt := a.modrinthLatest(projID, mcVersion, loaderLow); opt != nil {
					if m.Version != "" && opt.VersionNumber != "" && !modmatch.SameVersion(m.FileName, m.Version, opt.Filename, opt.VersionNumber) {
						m.HasUpdate = true
						m.LatestVersion = opt.VersionNumber
						m.LatestURL = opt.URL
					}
				}
				if p2, err := a.modrinth.GetProject(projID); err == nil && p2 != nil {
					m.IconURL = p2.IconURL
					m.ProjectSlug = p2.Slug
					if modMetaWeak(m) {
						applyRemoteMeta(m, p2.Title, a.modrinthProjectAuthor(projID), "")
					}
				}
			} else if cf, err := a.findModOnCurseForge(m, mcVersion, loaderLow); err == nil && cf != nil {
				m.Source = "curseforge"
				m.ProjectID = fmt.Sprintf("%d", cf.ID)
				m.IconURL = cf.LogoURL
				m.ProjectSlug = cf.Slug
				if m.Version != "" && cf.FileName != "" && !modmatch.SameVersion(m.FileName, m.Version, cf.FileName, cf.FileName) {
					m.HasUpdate = true
					m.LatestVersion = cf.FileName
					m.LatestURL = cf.DownloadURL
				}
			}
			if m.Sha1 != "" {
				a.setModResolveCache(m.Sha1, m)
			}
			m.Status = "done"
			emit()
			emitOne(m)
		}()
	}
	wg.Wait()

	cached := modmatch.LeanCopy(mods)
	byFile := make(map[string]int, len(cached))
	for i, m := range cached {
		if m.FileName != "" {
			byFile[modCacheFileKey(m.FileName)] = i
		}
	}
	a.caches().updates.Set(cacheKey, modUpdateCacheEntry{mods: cached, byFile: byFile})
	maybeReleaseMemory()
	return mods
}

// identifyOnCurseForgeByFingerprint розпізнає моди на CurseForge за Murmur2 fingerprint.
func (a *App) identifyOnCurseForgeByFingerprint(packID string, items []*model.ModEntry, mcVersion, loaderLow string) []bool {
	res := make([]bool, len(items))
	if len(items) == 0 {
		return res
	}
	dir := a.instanceModsDir(packID)
	prints := make([]string, len(items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, m := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, name string) {
			defer crashguard.Recover("identifyOnCurseForgeByFingerprint")
			defer wg.Done()
			defer func() { <-sem }()
			if fp, err := export.Murmur2Fingerprint(filepath.Join(dir, name)); err == nil {
				prints[i] = fp
			}
		}(i, m.FileName)
	}
	wg.Wait()

	byPrint := map[string][]int{}
	var list []string
	for i, fp := range prints {
		if fp == "" {
			continue
		}
		if _, ok := byPrint[fp]; !ok {
			list = append(list, fp)
		}
		byPrint[fp] = append(byPrint[fp], i)
	}
	if len(list) == 0 {
		return res
	}
	client := custompack.NewCurseForgeClient()
	matches := map[string]custompack.CFFingerprintMatch{}
	for start := 0; start < len(list); start += 100 {
		end := start + 100
		if end > len(list) {
			end = len(list)
		}
		if ms, err := client.ResolveFingerprints(list[start:end]); err == nil {
			for k, v := range ms {
				matches[k] = v
			}
		}
	}
	if len(matches) == 0 {
		return res
	}
	idSet := map[int]bool{}
	var ids []int
	for _, mt := range matches {
		if !idSet[mt.ProjectID] {
			idSet[mt.ProjectID] = true
			ids = append(ids, mt.ProjectID)
		}
	}
	projects, _ := client.GetProjectsByIDs(ids)

	latest := map[int]*custompack.CFFileHit{}
	var lmu sync.Mutex
	lsem := make(chan struct{}, modUpdateConcurrency)
	var lwg sync.WaitGroup
	for _, id := range ids {
		lwg.Add(1)
		lsem <- struct{}{}
		go func(id int) {
			defer crashguard.Recover("identifyOnCurseForgeByFingerprint")
			defer lwg.Done()
			defer func() { <-lsem }()
			if f, err := a.findCurseForgeFile(client, id, mcVersion, loaderLow); err == nil && f != nil {
				lmu.Lock()
				latest[id] = f
				lmu.Unlock()
			}
		}(id)
	}
	lwg.Wait()

	for fp, mt := range matches {
		for _, i := range byPrint[fp] {
			m := items[i]
			m.Source = "curseforge"
			m.ProjectID = fmt.Sprintf("%d", mt.ProjectID)
			if p, ok := projects[mt.ProjectID]; ok {
				m.IconURL = p.CFLogoURL()
				m.ProjectSlug = p.Slug
			}
			if f := latest[mt.ProjectID]; f != nil && f.ID > mt.FileID {
				m.HasUpdate = true
				m.LatestVersion = f.FileName
				m.LatestURL = f.DownloadURL
			}
			res[i] = true
		}
	}
	return res
}

// cfProjectIDByFingerprint — точний projectId мода на CurseForge за відбитком.
func (a *App) cfProjectIDByFingerprint(packID, fileName string) int {
	fp, err := export.Murmur2Fingerprint(filepath.Join(a.instanceModsDir(packID), fileName))
	if err != nil {
		return 0
	}
	ms, err := custompack.NewCurseForgeClient().ResolveFingerprints([]string{fp})
	if err != nil {
		return 0
	}
	if mt, ok := ms[fp]; ok {
		return mt.ProjectID
	}
	return 0
}

func (a *App) findModOnModrinth(m *model.ModEntry, mcVersion, loader string) (string, bool) {
	if m.Sha1 != "" {
		if v, err := a.modrinth.GetVersionByHash(m.Sha1); err == nil && v != nil && v.ProjectID != "" {
			return v.ProjectID, true
		}
	}
	if m.Name == "" {
		return "", false
	}
	for _, q := range []string{m.Name, modmatch.CleanSearchName(m.Name)} {
		if q == "" {
			continue
		}
		hits, err := a.modrinth.SearchMods(q, mcVersion, loader, 5, 0)
		if err != nil || len(hits) == 0 {
			continue
		}
		best := api.BestModrinthMatch(hits, q)
		if best != nil && best.ProjectID != "" {
			return best.ProjectID, true
		}
	}
	return "", false
}

func (a *App) modrinthLatest(projectID, mcVersion, loader string) *model.ModVersionOption {
	opt, err := a.modrinth.LatestVersionFor(projectID, mcVersion, loader, a.cfg.GetSettings().AllowAlphaBetaModUpdates)
	if err != nil || opt == nil {
		return nil
	}
	return opt
}

// cfModVersion — знайдений на CurseForge мод з його найсвіжішим файлом.
type cfModVersion struct {
	ID          int
	Name        string
	Slug        string
	LogoURL     string
	FileName    string
	DownloadURL string
}

// findCurseForgeProject знаходить сам мод (проєкт CurseForge) за назвою.
func (a *App) findCurseForgeProject(m *model.ModEntry, mcVersion, loader string) (*custompack.CFSearchHit, error) {
	client := custompack.NewCurseForgeClient()
	if !client.HasAPIKey() {
		return nil, fmt.Errorf("CurseForge API-ключ не налаштовано у цій збірці лаунчера")
	}
	query := m.Name
	if query == "" {
		return nil, fmt.Errorf("немає назви мода для пошуку на CurseForge")
	}
	queries := []string{query}
	if clean := modmatch.CleanSearchName(query); clean != "" && clean != query {
		queries = append(queries, clean)
	}
	for _, q := range queries {
		if hits, err := client.SearchMods(q, "", ""); err == nil {
			if hit := modmatch.StrictCurseForgeMatch(hits, q); hit != nil {
				return hit, nil
			}
		}
	}
	for _, q := range queries {
		if hits, err := client.SearchMods(q, mcVersion, loader); err == nil {
			if hit := modmatch.BestCurseForgeMatch(hits, q); hit != nil {
				return hit, nil
			}
		}
	}
	return nil, fmt.Errorf("не знайдено на CurseForge")
}

// findCurseForgeFile шукає сумісний файл (версію) знайденого проєкту CurseForge.
func (a *App) findCurseForgeFile(client *custompack.CurseForgeClient, projectID int, mcVersion, loader string) (*custompack.CFFileHit, error) {
	files, err := client.GetModFiles(projectID, mcVersion, loader)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("немає файлів, сумісних з цією версією гри/лоадером")
	}
	settings := a.cfg.GetSettings()
	if best := custompack.CFLatestFile(files, settings.AllowAlphaBetaModUpdates, settings.AllowAlphaBetaModUpdates); best != nil {
		return best, nil
	}
	return nil, nil
}

func (a *App) findModOnCurseForge(m *model.ModEntry, mcVersion, loader string) (*cfModVersion, error) {
	hit, err := a.findCurseForgeProject(m, mcVersion, loader)
	if err != nil {
		return nil, err
	}
	client := custompack.NewCurseForgeClient()
	f, ferr := a.findCurseForgeFile(client, hit.ID, mcVersion, loader)
	out := &cfModVersion{ID: hit.ID, Name: hit.Name, Slug: hit.Slug, LogoURL: hit.Logo.URL}
	if ferr == nil && f != nil {
		out.FileName = f.FileName
		out.DownloadURL = f.DownloadURL
	}
	return out, nil
}

// mcVersion/loader — версія гри та лоадер поточної збірки.
func (a *App) GetModVersions(packID, fileName, mcVersion, loader string) []model.ModVersionOption {
	opts, _ := a.getModVersionsEx(packID, fileName, mcVersion, loader)
	return opts
}

func (a *App) getModVersionsEx(packID, fileName, mcVersion, loader string) (opts []model.ModVersionOption, strict bool) {
	mods := a.ScanModsFull(packID)
	var mod *model.ModEntry
	for i := range mods {
		if mods[i].FileName == fileName {
			mod = &mods[i]
			break
		}
	}
	if mod == nil {
		return nil, false
	}
	loader = strings.ToLower(loader)
	if projID, ok := a.findModOnModrinth(mod, mcVersion, loader); ok {
		if opts, err := a.modrinth.AllVersionsFor(projID, mcVersion, loader); err == nil && len(opts) > 0 {
			modmatch.MarkCurrentVersion(opts, mod)
			return opts, true
		}
	}
	var cfHit *custompack.CFSearchHit
	if id := a.cfProjectIDByFingerprint(packID, fileName); id > 0 {
		cfHit = &custompack.CFSearchHit{ID: id, Name: mod.Name}
	} else if h, err := a.findCurseForgeProject(mod, mcVersion, loader); err == nil {
		cfHit = h
	}
	if hit := cfHit; hit != nil {
		client := custompack.NewCurseForgeClient()
		files, ferr := client.GetModFiles(hit.ID, mcVersion, loader)
		cfStrict := ferr == nil && len(files) > 0
		if !cfStrict {
			files, ferr = client.GetModFiles(hit.ID, "", "")
		}
		if ferr == nil && len(files) > 0 {
			opts := make([]model.ModVersionOption, 0, len(files))
			for _, f := range files {
				opts = append(opts, model.ModVersionOption{
					ID: fmt.Sprintf("%d", f.ID), Name: hit.Name, VersionNumber: f.FileName,
					URL: f.DownloadURL, Filename: f.FileName, DatePublished: f.FileDate, Sha1: f.SHA1(),
				})
			}
			modmatch.MarkCurrentVersion(opts, mod)
			return opts, cfStrict
		}
	}
	return nil, false
}

// InstallModVersion завантажує обрану версію і замінює нею поточний файл (стан «вимкнено» зберігається).
func (a *App) InstallModVersion(packID, fileName string, opt model.ModVersionOption) error {
	if err := a.modsBusyErr(packID); err != nil {
		return err
	}
	if err := a.modsLockedErr(packID, fileName); err != nil {
		return err
	}
	modsDir := a.instanceModsDir(packID)
	if opt.URL == "" || opt.Filename == "" {
		return fmt.Errorf("немає посилання на файл версії")
	}
	opt.Filename = mods.SafeFileName(opt.Filename)
	tmp := filepath.Join(modsDir, "."+opt.Filename+".part")
	if err := downloadModFile(opt.URL, tmp, opt.Sha1); err != nil {
		return err
	}
	disabled := strings.HasSuffix(fileName, ".jar.disabled")
	_ = os.Remove(filepath.Join(modsDir, fileName))
	_ = os.Remove(strings.TrimSuffix(fileName, ".disabled"))
	newName := opt.Filename
	if disabled {
		newName = opt.Filename + ".disabled"
	}
	if err := os.Rename(tmp, filepath.Join(modsDir, newName)); err != nil {
		os.Remove(tmp)
		return err
	}
	a.invalidateModUpdateCache(packID, fileName, newName)
	return nil
}

func (a *App) UpdateAllMods(packID, mcVersion, loader string, backup bool) model.ModUpdateResult {
	res := model.EmptyModUpdateResult()
	if err := a.modsBusyErr(packID); err != nil {
		res.Failed = append(res.Failed, err.Error())
		return res
	}
	mods := a.ScanModsWithCachedUpdates(packID, mcVersion, loader)
	var toUpdate []model.ModEntry
	for _, m := range mods {
		if m.SourceKind != "" {
			continue
		}
		if m.Enabled && m.HasUpdate && m.LatestURL != "" {
			toUpdate = append(toUpdate, m)
		}
	}
	if len(toUpdate) == 0 {
		return res
	}
	backupsDir := a.modsBackupsDir(packID)
	if backup {
		stamp := time.Now().Format("20060102-150405")
		if err := os.MkdirAll(filepath.Join(backupsDir, stamp), 0755); err == nil {
			for _, m := range toUpdate {
				if data, err := os.ReadFile(filepath.Join(a.instanceModsDir(packID), m.FileName)); err == nil {
					bak := filepath.Join(stamp, m.FileName)
					if os.WriteFile(filepath.Join(backupsDir, bak), data, 0644) == nil {
						a.appendBackupEntry(packID, m, bak)
					}
				}
			}
			res.BackedUp = true
		}
	}
	for _, m := range toUpdate {
		if m.ID == "" {
			continue
		}
		for _, other := range mods {
			if other.ID == m.ID && other.FileName != m.FileName {
				removeModFileName(a.instanceModsDir(packID), other.FileName)
			}
		}
	}
	for i, m := range toUpdate {
		a.emitModsUpdateProgress(map[string]any{
			"packId": packID, "phase": "update", "current": i + 1, "total": len(toUpdate), "fileName": m.FileName,
		})
		cur := i + 1
		err := a.installModUpdate(packID, m, func(done, size int64) {
			a.emitModsUpdateProgress(map[string]any{
				"packId": packID, "phase": "update", "current": cur, "total": len(toUpdate), "fileName": m.FileName,
				"bytes": done, "size": size,
			})
		})
		if err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", m.Name, err))
		} else {
			res.Updated = append(res.Updated, m.Name)
		}
	}
	updatedFiles := make([]string, 0, len(toUpdate))
	for _, m := range toUpdate {
		updatedFiles = append(updatedFiles, m.FileName)
	}
	a.invalidateModUpdateCache(packID, updatedFiles...)
	return res
}

// installModUpdate замінює мод на нову версію (нова назва файлу з URL).
// progress (може бути nil) отримує завантажені байти й розмір файлу (-1, якщо невідомий).
func (a *App) installModUpdate(packID string, m model.ModEntry, progress func(done, size int64)) error {
	modsDir := a.instanceModsDir(packID)
	if m.LatestURL == "" || m.LatestVersion == "" {
		return fmt.Errorf("немає даних оновлення")
	}
	newName := urlLastSegment(m.LatestURL)
	if newName == "" || !strings.HasSuffix(strings.ToLower(newName), ".jar") {
		newName = fileSlug(m.ProjectSlug) + "-" + fileSlug(m.LatestVersion) + ".jar"
	}
	if newName == "" {
		newName = fileSlug(m.Name) + ".jar"
	}
	removeModFileName(modsDir, m.FileName)
	tmp := filepath.Join(modsDir, "."+newName+".part")
	if err := downloadModFileProgress(m.LatestURL, tmp, "", progress); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(modsDir, newName))
}

// UpdateOneMod оновлює один мод до LatestVersion/LatestURL (вже відомих зі сканування/перевірки оновлень).
func (a *App) UpdateOneMod(packID string, m model.ModEntry, backup bool) error {
	if err := a.modsBusyErr(packID); err != nil {
		return err
	}
	if err := a.modsLockedErr(packID, m.FileName); err != nil {
		return err
	}
	step := func(phase string, done, size int64) {
		a.emitModsUpdateProgress(map[string]any{
			"packId": packID, "phase": "one-" + phase, "fileName": m.FileName, "bytes": done, "size": size,
		})
	}
	if backup {
		step("backup", 0, -1)
		if err := a.updateOneModBackup(packID, m); err != nil {
			return err
		}
	}
	step("download", 0, -1)
	a.removeModFilesByID(a.instanceModsDir(packID), m.ID, m.FileName)
	if err := a.installModUpdate(packID, m, func(done, size int64) { step("download", done, size) }); err != nil {
		return err
	}
	step("finish", 0, -1)
	a.invalidateModUpdateCache(packID, m.FileName)
	return nil
}

// downloadModFile завантажує jar мода; для посилань CDN CurseForge додає API-ключ.
func downloadModFile(url, dest, sha1 string) error {
	return downloadModFileProgress(url, dest, sha1, nil)
}

// downloadModFileProgress — як downloadModFile, але повідомляє про завантажені байти.
func downloadModFileProgress(url, dest, sha1 string, progress func(done, size int64)) error {
	opt := fetch.Options{SHA1: sha1, Progress: progress}
	if custompack.IsCurseForgeCDNURL(url) && custompack.HasCurseForgeAPIKey() {
		opt.Header = http.Header{"X-Api-Key": {custompack.CurseForgeAPIKeyValue()}}
	}
	return fetch.File(context.Background(), url, dest, opt)
}
