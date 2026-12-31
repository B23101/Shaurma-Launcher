package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/store"
)

// retryRemoveAll видаляє теку з кількома спробами.
func retryRemoveAll(dir string) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if err := safedel.RemoveAll(dir); err == nil {
			return nil
		} else {
			if errors.Is(err, safedel.ErrProtected) {
				return err
			}
			lastErr = err
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return lastErr
}

// GetBuilds повертає всі збірки (Шаурма-каталог + локальні кастомні) зі станами для поточного акаунта.
func (a *App) GetBuilds() []builds.View {
	acc := a.cfg.ActiveAccount()
	var accID string
	if acc.ID != "" {
		accID = acc.ID
	}

	var index []api.PackIndexEntry = a.packIndexForView()

	views := make([]builds.View, 0, len(index))
	seen := make(map[string]bool, len(index))
	for i := range index {
		views = append(views, a.buildView(index[i], accID))
		seen[index[i].ID] = true
	}

	autoHidden := a.autoPacksDisabledSet()
	if a.customPacks != nil {
		for _, cp := range a.customPacks.List() {
			if seen[cp.ID] || autoHidden[cp.ID] || !a.isRealPack(cp) {
				continue
			}
			views = append(views, a.customBuildView(cp, accID))
			seen[cp.ID] = true
		}
	}

	if a.buildsReg != nil {
		for _, id := range a.buildsReg.AllIDs() {
			if seen[id] || autoHidden[id] {
				continue
			}
			a.addOrphanedBuild(&views, id, accID)
		}
	}
	countVariants(views)

	return views
}

// isRealPack — чи це збірка, а не тека, у якій бракує конфігурації: відома версія гри, джерело чи триває встановлення.
func (a *App) isRealPack(cp custompack.Pack) bool {
	if cp.MCVersion != "" || cp.Source != "" || cp.ImportState != nil || cp.Multi != nil || a.isShaurmaRegistered(cp.ID) {
		return true
	}
	a.dlTransientMu.Lock()
	defer a.dlTransientMu.Unlock()
	return a.dlTransient[cp.ID] != nil
}

// addOrphanedBuild додає збірку з реєстру, якої немає серед власних. Без версії гри в instance.json це просто тека, її пропускаємо.
func (a *App) addOrphanedBuild(views *[]builds.View, packID, accID string) {
	entryKind := builds.KindCustom
	if a.isShaurmaRegistered(packID) {
		entryKind = builds.KindShaurma
	}

	instDir := a.packDir(packID, string(entryKind))
	cfgPath := filepath.Join(instDir, "instance.json")
	var icfg model.InstanceConfig

	if data, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(data, &icfg)
	}
	if entryKind == builds.KindCustom && icfg.MCVersion == "" {
		return
	}
	if icfg.ID == "" {
		icfg.ID = packID
	}
	if icfg.Name == "" {
		icfg.Name = packID
	}

	mcDir := filepath.Join(instDir, ".minecraft")
	installed := dirExists(mcDir)
	changed := false

	if icfg.Loader == "" {
		icfg.Loader = "vanilla"
		changed = true
	}

	if icfg.MCVersion == "" {
		if mcV, ld, ldV := detectMinecraftInfo(mcDir); mcV != "" {
			icfg.MCVersion = mcV
			if icfg.Loader == "" || icfg.Loader == "vanilla" {
				icfg.Loader = ld
			}
			icfg.LoaderVersion = ldV
			changed = true
			log.Printf("builds: авто-детекція %s → MC=%s loader=%s %s", packID, mcV, ld, ldV)
		}
	}

	if icfg.IconPath == "" {
		for _, name := range []string{"icon.png", "pack.png"} {
			p := filepath.Join(instDir, name)
			if _, err := os.Stat(p); err == nil {
				icfg.IconPath = name
				changed = true
				break
			}
		}
	}
	if icfg.BackgroundPath == "" {
		p := filepath.Join(instDir, "background.png")
		if _, err := os.Stat(p); err == nil {
			icfg.BackgroundPath = "background.png"
			changed = true
		}
	}

	if changed {
		_ = store.WriteInstanceOverlay(cfgPath, icfg)
	}

	build := builds.Build{
		ID:            packID,
		Kind:          entryKind,
		Name:          icfg.Name,
		MCVersion:     icfg.MCVersion,
		Loader:        icfg.Loader,
		LoaderVersion: icfg.LoaderVersion,
		Color:         icfg.Color,
		Description:   icfg.Description,
		Source:        icfg.Source,
	}

	if icfg.IconPath != "" {
		absPath := filepath.Join(instDir, icfg.IconPath)
		if _, err := os.Stat(absPath); err == nil {
			build.IconURL = localFileURL(absPath)
		}
	}
	if icfg.BackgroundPath != "" {
		absPath := filepath.Join(instDir, icfg.BackgroundPath)
		if _, err := os.Stat(absPath); err == nil {
			build.BackgroundURL = localFileURL(absPath)
		}
	}

	var status builds.Status
	if installed {
		status = builds.StatusReady
	} else {
		status = builds.StatusNotInstalled
	}
	v := builds.View{
		Build:     build,
		Status:    status,
		Installed: installed,
	}
	if a.sessionsM != nil {
		for _, s := range a.sessionsM.Snapshot() {
			if s.BuildID == packID {
				if s.AccountID != accID {
					v.RunningOn = append(v.RunningOn, builds.RunningAccount{
						AccountID:   s.AccountID,
						AccountName: s.AccountName,
					})
				} else {
					v.Status = builds.StatusRunning
				}
			}
		}
	}

	if a.customPacks != nil && entryKind == builds.KindCustom {
		if _, exists := a.customPacks.Get(packID); !exists {
			pack := custompack.Pack{
				ID:             packID,
				Name:           icfg.Name,
				Description:    icfg.Description,
				MCVersion:      icfg.MCVersion,
				Loader:         icfg.Loader,
				LoaderVersion:  icfg.LoaderVersion,
				Color:          icfg.Color,
				IconPath:       icfg.IconPath,
				BackgroundPath: icfg.BackgroundPath,
				Source:         icfg.Source,
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			}
			if err := a.customPacks.Save(pack); err != nil {
				log.Printf("builds: помилка реєстрації %s в customPacks: %v", packID, err)
			}
		}
	}

	*views = append(*views, v)
}

// dirExists перевіряє чи існує і є директорією.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// detectMinecraftInfo автоматично визначає MCVersion та Loader.
func detectMinecraftInfo(mcDir string) (mcVersion, loader, loaderVersion string) {
	loader = "vanilla"

	versionsDir := filepath.Join(mcDir, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		profileID := strings.TrimSuffix(name, ".json")
		lower := strings.ToLower(profileID)

		if strings.HasPrefix(lower, "fabric-loader-") {
			loader = "fabric"
			parts := strings.SplitN(profileID, "-", 4)
			if len(parts) >= 4 {
				loaderVersion = parts[2]
				mcVersion = parts[3]
			}
			return
		}
		if strings.HasPrefix(lower, "quilt-loader-") {
			loader = "quilt"
			parts := strings.SplitN(profileID, "-", 4)
			if len(parts) >= 4 {
				loaderVersion = parts[2]
				mcVersion = parts[3]
			}
			return
		}
		if strings.HasPrefix(lower, "neoforge-") {
			loader = "neoforge"
			parts := strings.SplitN(profileID, "-", 2)
			if len(parts) >= 2 {
				loaderVersion = parts[1]
			}
			mcVersion = detectMCVersionFromJSON(filepath.Join(versionsDir, name))
			return
		}
		if strings.HasPrefix(lower, "forge-") {
			loader = "forge"
			parts := strings.SplitN(profileID, "-", 2)
			if len(parts) >= 2 {
				loaderVersion = parts[1]
			}
			mcVersion = detectMCVersionFromJSON(filepath.Join(versionsDir, name))
			return
		}
		if strings.Contains(lower, "-forge-") {
			loader = "forge"
			idx := strings.Index(lower, "-forge-")
			loaderVersion = profileID[idx+7:]
			mcVersion = profileID[:idx]
			return
		}
		if strings.HasPrefix(profileID, "1.") || strings.HasPrefix(profileID, "2.") {
			mcVersion = profileID
			return
		}
	}
	return
}

// detectMCVersionFromJSON читає inheritsFrom з profile JSON (Forge/NeoForge).
func detectMCVersionFromJSON(jsonPath string) string {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return ""
	}
	var profile struct {
		InheritsFrom string `json:"inheritsFrom"`
	}
	if json.Unmarshal(data, &profile) != nil {
		return ""
	}
	return profile.InheritsFrom
}

// DeletePack повністю видаляє збірку з локальної машини (ануінстал).
func (a *App) DeletePack(packID string) error {
	if packID == "" {
		return nil
	}
	if cancelVariant(packID) { // ще створюється: скасування саме прибирає все за собою
		return nil
	}
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	if handled, err := a.deleteMultiMember(packID); handled {
		return err
	}
	if a.syncMgr != nil {
		a.syncMgr.Cancel(packID)
	}
	a.dropTwins(packID)
	for _, s := range a.sessionsM.Snapshot() {
		if s.BuildID == packID {
			_ = a.sessionsM.Stop(s.AccountID, s.BuildID)
		}
	}
	a.runningGamesMu.Lock()
	stale := a.readRunningGamesLocked()
	a.runningGamesMu.Unlock()
	for _, e := range stale {
		if e.BuildID == packID {
			killProcess(e.PID)
			a.clearRunningGame(e.BuildID, e.AccountID)
		}
	}

	a.CancelModpackImport(packID)
	a.waitCustomImportStopped(packID, 20*time.Second)

	paths := map[string]bool{
		a.packDir(packID, string(builds.KindCustom)):           true,
		a.packDir(packID, string(builds.KindShaurma)):          true,
		filepath.Join(a.cfg.GetSettings().InstanceDir, packID): true,
	}
	for instDir := range paths {
		if instDir == "" {
			continue
		}
		if err := a.saveLostVariants(packID, instDir); err != nil {
			return err
		}
		if err := retryRemoveAll(instDir); err != nil {
			log.Printf("DeletePack: не вдалось видалити теку %s після повторних спроб: %v", instDir, err)
		}
	}

	a.buildsReg.Remove(packID)
	_ = a.cfg.DeleteInstanceConfig(packID)
	if a.cfg.GetSettings().CleanupAfterPackDelete {
		a.cleanupVersionsAfterPackDelete()
	} else {
		invalidateStorageSizes()
	}
	if st := a.syncStateStore(); st != nil {
		_ = st.Delete(packID)
	}
	if a.customPacks != nil {
		if _, ok := a.customPacks.Get(packID); ok {
			_ = a.customPacks.Delete(packID)
		}
	}
	a.forgetAutoPackID(packID)

	a.dlTransientMu.Lock()
	delete(a.dlTransient, packID)
	a.dlTransientMu.Unlock()

	if a.isCustomPack(packID) {
		_ = a.RemoveDesktopShortcut(packID)
	}

	a.emit("builds:changed", packID)
	return nil
}

// buildView будує View однієї Шаурма-збірки для вказаного акаунта.
func (a *App) buildView(e api.PackIndexEntry, accID string) builds.View {
	build := builds.Build{
		ID:             e.ID,
		Kind:           builds.KindShaurma,
		Name:           e.Name,
		Description:    e.Description,
		MCVersion:      e.MCVersion,
		Loader:         e.LoaderType,
		LoaderVersion:  e.LoaderVersion,
		IconURL:        e.IconURL,
		BackgroundURL:  e.BackgroundURL,
		Color:          e.Color,
		Version:        firstNonEmpty(e.Version, e.UpdatedAt),
		Source:         e.MrpackURL,
		Tags:           e.Tags,
		ServerIP:       e.ServerIP,
		FolderID:       e.FolderID,
		FolderName:     e.FolderName,
		FolderColor:    e.FolderColor,
		FolderOrder:    e.FolderOrder,
		FolderPosition: e.FolderPosition,
	}

	entry, installed := a.buildsReg.Get(e.ID)

	status := builds.StatusReady
	var progress *builds.Progress
	a.dlTransientMu.Lock()
	if p, ok := a.dlTransient[e.ID]; ok {
		progress = p
		if installed {
			status = builds.StatusUpdating
		} else {
			status = builds.StatusDownloading
		}
	} else {
		status = builds.ComputeFileStatus(installed, entry.InstalledVersion, build.Version)
	}
	a.dlTransientMu.Unlock()

	view := builds.View{
		Build:     build,
		Status:    status,
		Installed: installed,
		Progress:  progress,
	}

	for _, s := range a.sessionsM.RunningOnBuildAccounts(e.ID) {
		if s.AccountID == accID {
			view.Status = builds.StatusRunning
			view.StartedAtMs = s.StartedAt.UnixMilli()
		} else {
			view.RunningOn = append(view.RunningOn, builds.RunningAccount{AccountID: s.AccountID, AccountName: s.AccountName})
		}
	}
	return view
}

// customBuildView будує View однієї кастомної (не-Shaurma) збірки для вказаного акаунта.
func (a *App) customBuildView(cp custompack.Pack, accID string) builds.View {
	kind := builds.KindCustom
	if a.isShaurmaRegistered(cp.ID) {
		kind = builds.KindShaurma
	}
	build := builds.Build{
		ID:              cp.ID,
		Kind:            kind,
		Name:            cp.Name,
		Description:     cp.Description,
		MCVersion:       cp.MCVersion,
		Loader:          cp.Loader,
		LoaderVersion:   cp.LoaderVersion,
		Icon:            cp.Icon,
		Color:           cp.Color,
		Source:          cp.Source,
		SourceProjectID: cp.SourceProjectID,
		SourceVersionID: cp.SourceVersionID,
	}
	if cp.Multi != nil {
		build.Group, build.VariantLabel = cp.Multi.Group, cp.Multi.Label
		build.InSidebar = cp.Multi.Sidebar && !cp.Multi.Root
	}
	if cp.IconPath != "" {
		build.IconURL = a.packAssetURL(cp, cp.IconPath)
	}
	if cp.BackgroundPath != "" {
		build.BackgroundURL = a.packAssetURL(cp, cp.BackgroundPath)
	}

	entry, installed := a.buildsReg.Get(cp.ID)

	status := builds.StatusReady
	var progress *builds.Progress
	a.dlTransientMu.Lock()
	if p, ok := a.dlTransient[cp.ID]; ok {
		progress = p
		if installed {
			status = builds.StatusUpdating
		} else {
			status = builds.StatusDownloading
		}
	} else if !installed && cp.ImportState != nil {
		st := cp.ImportState
		progress = &builds.Progress{
			Percent:    percentOf(st.BytesDownloaded, st.BytesTotal, st.FilesCompleted, st.FilesTotal),
			BytesDone:  st.BytesDownloaded,
			BytesTotal: st.BytesTotal,
			FilesDone:  st.FilesCompleted,
			FilesTotal: st.FilesTotal,
			Stage:      st.Stage,
			Mode:       "paused",
		}
		status = builds.StatusDownloading
	} else if !installed {
		status = builds.StatusNotInstalled
	} else {
		status = builds.ComputeFileStatus(installed, entry.InstalledVersion, a.autoFileTarget(cp))
	}
	a.dlTransientMu.Unlock()

	view := builds.View{
		Build:     build,
		Status:    status,
		Installed: installed,
		Progress:  progress,
	}

	for _, s := range a.sessionsM.RunningOnBuildAccounts(cp.ID) {
		if s.AccountID == accID {
			view.Status = builds.StatusRunning
			view.StartedAtMs = s.StartedAt.UnixMilli()
		} else {
			view.RunningOn = append(view.RunningOn, builds.RunningAccount{AccountID: s.AccountID, AccountName: s.AccountName})
		}
	}
	return view
}

// firstNonEmpty повертає перший непорожній рядок зі списку.
func firstNonEmpty(parts ...string) string {
	for _, p := range parts {
		if p != "" {
			return p
		}
	}
	return ""
}

// packAssetURL повертає "local-file://..." URL для відносного шляху (icon/background) кастомної збірки.
func (a *App) packAssetURL(cp custompack.Pack, relPath string) string {
	if relPath == "" {
		return ""
	}
	return localFileURL(filepath.Join(a.packDir(cp.ID, string(builds.KindCustom)), relPath))
}

// localFileURL — адреса локального асета з «версією» = час зміни файла.
func localFileURL(absPath string) string {
	if fi, err := os.Stat(absPath); err == nil {
		return fmt.Sprintf("local-file://%s?v=%d", absPath, fi.ModTime().UnixNano())
	}
	return "local-file://" + absPath
}

// localFilePath — шлях на диску з адреси local-file:// (без «?v=…»).
func localFilePath(u string) string {
	p := strings.TrimPrefix(u, "local-file://")
	if i := strings.LastIndex(p, "?v="); i >= 0 {
		p = p[:i]
	}
	return p
}
