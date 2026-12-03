package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/mods"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
)

// GetMigrationPacks повертає список усіх збірок (Shaurma-каталог + кастомні).
func (a *App) GetMigrationPacks(excludePackID string) []model.MigrationPack {
	out := []model.MigrationPack{}
	seen := map[string]bool{}
	add := func(id, name, mcVersion, loader, iconURL, icon, color string) {
		if id == "" || seen[id] || id == excludePackID {
			return
		}
		seen[id] = true
		count := a.countEnabledJars(id)
		out = append(out, model.MigrationPack{
			PackID: id, Name: name, MCVersion: mcVersion, Loader: loader,
			IconURL: iconURL, Icon: icon, Color: color, ModCount: count,
		})
	}

	if a.packs != nil {
		if list, err := a.packs.GetPackIndex(); err == nil {
			for _, e := range list {
				if _, inst := a.buildsReg.Get(e.ID); inst {
					add(e.ID, e.Name, e.MCVersion, e.LoaderType, e.IconURL, "", e.Color)
				}
			}
		}
	}
	if a.customPacks != nil {
		for _, cp := range a.customPacks.List() {
			iconURL := ""
			if cp.IconPath != "" {
				iconURL = a.packAssetURL(cp, cp.IconPath)
			}
			add(cp.ID, cp.Name, cp.MCVersion, cp.Loader, iconURL, cp.Icon, cp.Color)
		}
	}
	order := a.packLayoutOrder()
	pinned := a.packLayoutPinned()
	byID := map[string]model.MigrationPack{}
	for _, p := range out {
		byID[p.PackID] = p
	}
	pinnedSet := map[string]bool{}
	for _, id := range pinned {
		pinnedSet[id] = true
	}
	sorted := make([]model.MigrationPack, 0, len(out))
	for _, id := range pinned {
		if p, ok := byID[id]; ok {
			sorted = append(sorted, p)
		}
	}
	for _, id := range order {
		if pinnedSet[id] {
			continue
		}
		if p, ok := byID[id]; ok {
			sorted = append(sorted, p)
		}
	}
	for _, p := range out {
		if pinnedSet[p.PackID] {
			continue
		}
		known := false
		for _, id := range order {
			if id == p.PackID {
				known = true
				break
			}
		}
		if !known {
			sorted = append(sorted, p)
		}
	}
	if len(sorted) != len(out) {
		sorted = append([]model.MigrationPack{}, out...)
		sort.Slice(sorted, func(i, j int) bool {
			return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name)
		})
	}
	return append(sorted, a.serverMigrationTargets(excludePackID)...)
}

func (a *App) serverMigrationTargets(excludeID string) []model.MigrationPack {
	out := []model.MigrationPack{}
	if a.srvAPI == nil {
		return out
	}
	list, err := a.srvAPI.ListServers()
	if err != nil {
		return out
	}
	for _, srv := range list {
		prefix := modTargetServerMods
		if isPluginCore(srv.Core) {
			prefix = modTargetServerPlugins
		}
		id := prefix + srv.ID
		t, ok := a.serverForModTarget(id)
		if !ok || id == excludeID || t.loader() == "" {
			continue
		}
		icon := srv.Icon
		if icon == "" {
			icon = "ti-server-2"
		}
		iconURL := srv.LauncherIconData
		if iconURL == "" {
			iconURL = srv.IconData
		}
		out = append(out, model.MigrationPack{
			PackID: id, Name: srv.Name, MCVersion: srv.MCVersion, Loader: t.loader(),
			IconURL: iconURL, Icon: icon, Color: srv.Color, ModCount: a.countEnabledJars(id),
			Kind: "server",
		})
	}
	return out
}

// packLayoutOrder повертає збережений порядок збірок (settings.PackOrder).
func (a *App) packLayoutOrder() []string {
	s := a.cfg.GetSettings()
	if s.PackOrder == nil {
		return nil
	}
	return s.PackOrder
}

// packLayoutPinned повертає закріплені збірки (settings.PackPinned).
func (a *App) packLayoutPinned() []string {
	s := a.cfg.GetSettings()
	if s.PackPinned == nil {
		return nil
	}
	return s.PackPinned
}

func (a *App) countEnabledJars(packID string) int {
	dir := a.instanceModsDir(packID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".jar") && !strings.HasSuffix(name, ".disabled") {
			n++
		}
	}
	return n
}

// migrationStatus — статуси звіту міграції.
const (
	migrationStatusFound    = "found"
	migrationStatusNotFound = "not-found"
	migrationStatusAlready  = "already"
	migrationStatusUpdate   = "update"
)

// AnalyzeModMigration будує звіт міграції модів зі збірки-джерела в цільову.
func (a *App) AnalyzeModMigration(sourcePackID, targetPackID, targetMCVersion, targetLoader string) (model.ModMigrationReport, error) {
	report, err := a.analyzeModMigration(sourcePackID, targetPackID, targetMCVersion, targetLoader)
	if err == nil && isServerModTarget(targetPackID) {
		a.attachModSides(sourcePackID, report.Items)
	}
	return report, err
}

func (a *App) analyzeModMigration(sourcePackID, targetPackID, targetMCVersion, targetLoader string) (model.ModMigrationReport, error) {
	var report model.ModMigrationReport
	srcMods := a.scanMigrationSource(sourcePackID)
	if len(srcMods) == 0 {
		report.Items = []model.MigrationItem{}
		report.TargetMCVersion = targetMCVersion
		report.TargetLoader = targetLoader
		if srcPack, ok := a.migrationPackByID(sourcePackID); ok {
			report.SourcePackName = srcPack.Name
		}
		return report, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.migrateAnalyzeMu.Lock()
	if a.migrateAnalyzeCancel == nil {
		a.migrateAnalyzeCancel = map[string]context.CancelFunc{}
	}
	a.migrateAnalyzeCancel[targetPackID] = cancel
	a.migrateAnalyzeMu.Unlock()
	defer func() {
		a.migrateAnalyzeMu.Lock()
		delete(a.migrateAnalyzeCancel, targetPackID)
		a.migrateAnalyzeMu.Unlock()
		cancel()
	}()

	report.TargetMCVersion = targetMCVersion
	report.TargetLoader = targetLoader
	if srcPack, ok := a.migrationPackByID(sourcePackID); ok {
		report.SourcePackName = srcPack.Name
	}

	targetSha1s := map[string]bool{}
	targetModIDs := map[string]bool{}
	if targetPackID != "" && targetPackID != modTargetNewServer {
		if tmods, err := a.modMgr.ScanModsFull(a.instanceModsDir(targetPackID)); err == nil {
			for i := range tmods {
				if tmods[i].Sha1 != "" {
					targetSha1s[strings.ToLower(tmods[i].Sha1)] = true
				}
				if tmods[i].ID != "" {
					targetModIDs[tmods[i].ID] = true
				}
			}
		}
	}

	if srcPack, ok := a.migrationPackByID(sourcePackID); ok &&
		srcPack.Loader != "" && targetLoader != "" &&
		strings.EqualFold(srcPack.Loader, targetLoader) &&
		srcPack.MCVersion != "" && srcPack.MCVersion == targetMCVersion {
		items := make([]model.MigrationItem, 0, len(srcMods))
		for _, m := range srcMods {
			item := model.MigrationItem{
				SourceName:       m.Name,
				SourceFileName:   m.FileName,
				SourceSha1:       m.Sha1,
				SourceModID:      m.ID,
				ResolvedName:     m.Name,
				ResolvedFilename: m.FileName,
				LocalCopy:        true,
				SourcePackID:     sourcePackID,
			}
			switch {
			case m.Sha1 != "" && targetSha1s[strings.ToLower(m.Sha1)]:
				item.Status = migrationStatusAlready
			case m.ID != "" && targetModIDs[m.ID]:
				item.Status = migrationStatusUpdate
				item.WillReplace = true
			default:
				item.Status = migrationStatusFound
			}
			items = append(items, item)
		}
		sort.SliceStable(items, func(i, j int) bool {
			return migrationStatusOrder(items[i].Status) < migrationStatusOrder(items[j].Status)
		})
		report.Items = items
		for _, it := range items {
			switch it.Status {
			case migrationStatusFound:
				report.Found++
			case migrationStatusAlready:
				report.Already++
			case migrationStatusUpdate:
				report.NeedsUpdate++
			}
		}
		return report, nil
	}

	var hashes []string
	for _, m := range srcMods {
		if m.Sha1 != "" {
			hashes = append(hashes, strings.ToLower(m.Sha1))
		}
	}
	versionsByHash, batchErr := a.modrinth.GetVersionsByHashes(hashes)
	if batchErr != nil {
		return report, fmt.Errorf("Modrinth batch resolve: %w", batchErr)
	}

	projIDs := []string{}
	seenProj := map[string]bool{}
	for _, v := range versionsByHash {
		if v.ProjectID != "" && !seenProj[v.ProjectID] {
			seenProj[v.ProjectID] = true
			projIDs = append(projIDs, v.ProjectID)
		}
	}
	projects, _ := a.modrinth.GetProjectsBatch(projIDs)

	items := make([]model.MigrationItem, 0, len(srcMods))
	var mu sync.Mutex
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup

	total := len(srcMods)
	done := 0
	a.emit("mods:migrate-analyze", map[string]any{
		"packId": targetPackID,
		"total":  total,
		"phase":  "start",
	})

	for i := range srcMods {
		m := &srcMods[i]
		wg.Add(1)
		go func() {
			defer crashguard.Recover("analyzeModMigration")
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			select {
			case <-ctx.Done():
				return
			default:
			}

			item := model.MigrationItem{
				SourceName:     m.Name,
				SourceFileName: m.FileName,
				SourceSha1:     m.Sha1,
				SourceModID:    m.ID,
			}

			if v, ok := versionsByHash[strings.ToLower(m.Sha1)]; ok {
				a.fillResolvedFromFull(&item, v, projects)
				if !fullVersionCompatible(v, targetMCVersion, targetLoader) {
					if opt := a.modrinthLatest(item.ProjectID, targetMCVersion, targetLoader); opt != nil {
						item.ResolvedVersion = opt.VersionNumber
						item.ResolvedFilename = mods.SafeFileName(opt.Filename)
						item.ResolvedURL = opt.URL
						item.ResolvedSha1 = opt.Sha1
					} else {
						item.ResolvedVersion = ""
						item.ResolvedFilename = ""
						item.ResolvedURL = ""
						item.ResolvedSha1 = ""
					}
				}
			} else {
				a.resolveMigrationByName(&item, m, targetMCVersion, targetLoader)
			}

			select {
			case <-ctx.Done():
				return
			default:
			}

			if item.ProjectID == "" || item.ResolvedURL == "" {
				item.Status = migrationStatusNotFound
			} else if item.ResolvedSha1 != "" && targetSha1s[strings.ToLower(item.ResolvedSha1)] {
				item.Status = migrationStatusAlready
			} else if m.ID != "" && targetModIDs[m.ID] {
				item.Status = migrationStatusUpdate
				item.WillReplace = true
			} else {
				item.Status = migrationStatusFound
				if targetPackID != "" && item.ResolvedFilename != "" {
					if _, err := os.Stat(filepath.Join(a.instanceModsDir(targetPackID), item.ResolvedFilename)); err == nil {
						item.WillReplace = true
					}
				}
			}

			mu.Lock()
			items = append(items, item)
			done++
			cur, tot := done, total
			name, fileName, st := item.SourceName, item.SourceFileName, item.Status
			iconURL, src, resolvedName := item.IconURL, item.Source, item.ResolvedName
			mu.Unlock()

			a.emit("mods:migrate-analyze", map[string]any{
				"packId":         targetPackID,
				"sourceName":     name,
				"sourceFileName": fileName,
				"status":         st,
				"current":        cur,
				"total":          tot,
				"phase":          "item",
				"iconUrl":        iconURL,
				"source":         src,
				"resolvedName":   resolvedName,
			})
		}()
	}
	wg.Wait()

	report.Cancelled = ctx.Err() != nil

	sort.SliceStable(items, func(i, j int) bool {
		return migrationStatusOrder(items[i].Status) < migrationStatusOrder(items[j].Status)
	})
	report.Items = items
	for _, it := range items {
		switch it.Status {
		case migrationStatusFound:
			report.Found++
		case migrationStatusNotFound:
			report.NotFound++
		case migrationStatusAlready:
			report.Already++
		case migrationStatusUpdate:
			report.NeedsUpdate++
		}
	}
	if report.Items == nil {
		report.Items = []model.MigrationItem{}
	}
	return report, nil
}

// CancelModMigrationAnalysis зупиняє активний аналіз міграції для вказаної цільової збірки.
func (a *App) CancelModMigrationAnalysis(packID string) {
	a.migrateAnalyzeMu.Lock()
	cancel := a.migrateAnalyzeCancel[packID]
	a.migrateAnalyzeMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// migrationStatusOrder — порядок сортування рядків звіту (знайдені зверху).
func migrationStatusOrder(s string) int {
	switch s {
	case migrationStatusFound:
		return 0
	case migrationStatusUpdate:
		return 1
	case migrationStatusAlready:
		return 2
	default:
		return 3
	}
}

// fullVersionCompatible — чи версія проєкту підходить під цільову MC і лоадер.
func fullVersionCompatible(v *api.FullVersion, mcVersion, loader string) bool {
	if v == nil {
		return false
	}
	if loader == "" || strings.EqualFold(loader, "vanilla") {
	} else if len(v.Loaders) > 0 {
		ok := false
		for _, l := range v.Loaders {
			if strings.EqualFold(l, loader) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if mcVersion != "" && len(v.GameVersions) > 0 {
		for _, gv := range v.GameVersions {
			if gv == mcVersion {
				return true
			}
		}
		return false
	}
	return true
}

// fillResolvedFromFull заповнює item зі знайденої за sha1 версії + batch-інфо проєкту.
func (a *App) fillResolvedFromFull(item *model.MigrationItem, v *api.FullVersion, projects map[string]*api.ModrinthProjectInfo) {
	if v == nil || v.ProjectID == "" {
		return
	}
	item.ProjectID = v.ProjectID
	item.ResolvedVersion = v.VersionNumber
	item.Source = "modrinth"
	if p, ok := projects[v.ProjectID]; ok {
		item.ProjectSlug = p.Slug
		item.ResolvedName = p.Title
		if p.IconURL != "" {
			item.IconURL = p.IconURL
		}
	}
	if item.ResolvedName == "" {
		item.ResolvedName = v.VersionNumber
	}
	for _, f := range v.Files {
		if f.Primary || item.ResolvedURL == "" {
			item.ResolvedFilename = mods.SafeFileName(f.Filename)
			item.ResolvedURL = f.URL
			item.ResolvedSha1 = f.Sha1
		}
		if f.Primary {
			break
		}
	}
}

// resolveMigrationByName шукає мод за назвою.
func (a *App) resolveMigrationByName(item *model.MigrationItem, m *model.ModEntry, mcVersion, loader string) {
	if m.Name == "" {
		return
	}
	if projID, ok := a.findModOnModrinth(m, mcVersion, loader); ok {
		item.ProjectID = projID
		item.Source = "modrinth"
		if p, err := a.modrinth.GetProject(projID); err == nil && p != nil {
			item.ProjectSlug = p.Slug
			item.IconURL = p.IconURL
			item.ResolvedName = p.Title
		}
		if opt := a.modrinthLatest(projID, mcVersion, loader); opt != nil {
			item.ResolvedVersion = opt.VersionNumber
			item.ResolvedFilename = mods.SafeFileName(opt.Filename)
			item.ResolvedURL = opt.URL
			item.ResolvedSha1 = opt.Sha1
		}
		return
	}
	if cf, err := a.findModOnCurseForge(m, mcVersion, loader); err == nil && cf != nil {
		item.ProjectID = fmt.Sprintf("%d", cf.ID)
		item.Source = "curseforge"
		item.ProjectSlug = cf.Slug
		item.IconURL = cf.LogoURL
		item.ResolvedName = cf.Name
		item.ResolvedVersion = cf.FileName
		item.ResolvedFilename = mods.SafeFileName(cf.FileName)
		item.ResolvedURL = cf.DownloadURL
	}
}

// scanMigrationSource сканує теки модів джерела (увімкнені jar).
func (a *App) scanMigrationSource(packID string) []model.ModEntry {
	mods, err := a.modMgr.ScanModsFull(a.instanceModsDir(packID))
	if err != nil {
		return nil
	}
	out := make([]model.ModEntry, 0, len(mods))
	for _, m := range mods {
		if !m.Enabled {
			continue
		}
		out = append(out, m)
	}
	return out
}

// migrationPackByID повертає назву збірки за ID (для звіту).
func (a *App) migrationPackByID(packID string) (model.MigrationPack, bool) {
	for _, p := range a.GetMigrationPacks("") {
		if p.PackID == packID {
			return p, true
		}
	}
	return model.MigrationPack{}, false
}

// MigrateMods виконує міграцію синхронно.
func (a *App) MigrateMods(targetPackID string, items []model.MigrationItem) model.ModMigrationResult {
	return a.migrateModsInternal(targetPackID, items)
}

// StartModMigration запускає міграцію модів асинхронно (сценарій «створення збірки»).
func (a *App) StartModMigration(targetPackID string, items []model.MigrationItem) string {
	a.emit("mods:migrate-progress", map[string]any{
		"packId":  targetPackID,
		"current": 0,
		"total":   len(items),
	})
	go func() {
		defer crashguard.Recover("StartModMigration")
		res := a.migrateModsInternal(targetPackID, items)
		total := len(res.Migrated) + len(res.Failed) + res.Skipped
		a.emit("mods:migrate-done", map[string]any{
			"packId":   targetPackID,
			"migrated": res.Migrated,
			"failed":   res.Failed,
			"skipped":  res.Skipped,
			"total":    total,
			"hasError": len(res.Failed) > 0,
		})
	}()
	return "started"
}

// migrateModsInternal — тіло міграції (спільне для MigrateMods і StartModMigration).
func (a *App) migrateModsInternal(targetPackID string, items []model.MigrationItem) model.ModMigrationResult {
	var res model.ModMigrationResult
	targetDir := a.instanceModsDir(targetPackID)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		res.Failed = append(res.Failed, fmt.Sprintf("не вдалось створити теку: %v", err))
		return res
	}

	var todo []model.MigrationItem
	for _, it := range items {
		if it.Status == migrationStatusAlready {
			continue
		}
		if !it.LocalCopy && it.ResolvedURL == "" {
			continue
		}
		if it.Status == migrationStatusFound || it.Status == migrationStatusUpdate {
			todo = append(todo, it)
		}
	}

	backupsDir := a.modsBackupsDir(targetPackID)
	stamp := ""
	if len(todo) > 0 {
		stamp = "migration-" + time.Now().Format("20060102-150405")
		os.MkdirAll(filepath.Join(backupsDir, stamp), 0755)
	}

	res.Skipped = len(items) - len(todo)
	// Міграція модів на сервер — крок «Моди» встановлення: картка сервера показує її хід (InstallSteps).
	srvID := strings.TrimPrefix(targetPackID, "server:")
	toServer := srvID != targetPackID && a.srvAPI != nil && len(todo) > 0
	if toServer {
		a.srvAPI.Manager().NotifyInstallStatus(srvID, "installing")
		defer a.srvAPI.Manager().NotifyInstallStatus(srvID, "stopped")
	}
	for i, it := range todo {
		if toServer {
			a.srvAPI.Manager().NotifyInstallProgress(srvID, servers.ServerInstallProgress{
				Stage: "mods", Percent: i * 100 / len(todo),
				Message: fmt.Sprintf("Міграція модів: %d з %d · %s", i+1, len(todo), it.SourceName),
			})
		}
		installErr := a.installMigratedMod(targetDir, backupsDir, stamp, it)
		if installErr != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", it.SourceName, installErr))
		} else {
			if stamp != "" && it.WillReplace {
				if _, err := os.Stat(filepath.Join(backupsDir, stamp, it.ResolvedFilename)); err == nil {
					a.appendBackupEntry(targetPackID, model.ModEntry{
						ID: it.SourceModID, Name: it.SourceName, Version: it.ResolvedVersion, FileName: it.ResolvedFilename,
					}, filepath.Join(stamp, it.ResolvedFilename))
				}
			}
			res.Migrated = append(res.Migrated, it.SourceName)
		}
	}
	a.invalidateModUpdateCache(targetPackID)
	if res.Migrated == nil {
		res.Migrated = []string{}
	}
	if res.Failed == nil {
		res.Failed = []string{}
	}
	return res
}

// installMigratedMod качає мод у цільову збірку.
func (a *App) installMigratedMod(targetDir, backupsDir, stamp string, it model.MigrationItem) error {
	if stamp != "" && it.WillReplace && it.ResolvedFilename != "" {
		if old, err := os.ReadFile(filepath.Join(targetDir, it.ResolvedFilename)); err == nil {
			os.WriteFile(filepath.Join(backupsDir, stamp, it.ResolvedFilename), old, 0644)
		}
	}

	a.removeModFilesForMigration(targetDir, it.SourceModID, it.ProjectID)
	if it.ResolvedFilename != "" {
		_ = os.Remove(filepath.Join(targetDir, it.ResolvedFilename))
		_ = os.Remove(filepath.Join(targetDir, it.ResolvedFilename+".disabled"))
	}

	tmp := filepath.Join(targetDir, "."+it.ResolvedFilename+".part")

	if it.LocalCopy {
		if it.SourcePackID == "" || it.SourceFileName == "" {
			return fmt.Errorf("немає джерела для локального копіювання")
		}
		srcPath := filepath.Join(a.instanceModsDir(it.SourcePackID), it.SourceFileName)
		src, err := os.Open(srcPath)
		if err != nil {
			return fmt.Errorf("не вдалося відкрити файл джерела: %w", err)
		}
		defer src.Close()
		dst, err := os.Create(tmp)
		if err != nil {
			return fmt.Errorf("не вдалося створити файл цілі: %w", err)
		}
		if _, err := io.Copy(dst, src); err != nil {
			dst.Close()
			os.Remove(tmp)
			return fmt.Errorf("копіювання не вдалося: %w", err)
		}
		if err := dst.Close(); err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, filepath.Join(targetDir, it.ResolvedFilename))
	}

	if err := downloadModFile(it.ResolvedURL, tmp, it.ResolvedSha1); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(targetDir, it.ResolvedFilename))
}

// removeModFilesForMigration видаляє файли мода з цим modId.
func (a *App) removeModFilesForMigration(modsDir, modID, projectID string) {
	if modID == "" && projectID == "" {
		return
	}
	mods, err := a.modMgr.ScanModsFull(modsDir)
	if err != nil {
		return
	}
	for _, m := range mods {
		match := (modID != "" && m.ID == modID) ||
			(modID == "" && (m.ProjectID == projectID || m.ProjectSlug == projectID))
		if match {
			_ = os.Remove(filepath.Join(modsDir, m.FileName))
			_ = os.Remove(filepath.Join(modsDir, m.FileName+".disabled"))
		}
	}
}
