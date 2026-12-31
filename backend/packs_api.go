package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/imagemime"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/packdir"
	syncengine "shaurma-launcher-backend/internal/sync"
	"strings"
)

// SetPackRAM встановлює RAM саме для цієї збірки (MaxRAMOverride).
func (a *App) SetPackRAM(packID string, ramMB int) error {
	if ramMB < 1024 {
		return fmt.Errorf("RAM замала: %d МБ", ramMB)
	}
	icfg := a.cfg.GetInstanceConfig(packID)
	icfg.ID = packID
	icfg.MaxRAMOverride = ramMB
	return a.cfg.SaveInstanceConfig(icfg)
}

// applyDownloadLimits переносить ліміт одночасних завантажень (вкладка «Завдання») у download-engine.
func (a *App) applyDownloadLimits() {
	s := a.cfg.GetSettings()
	a.dl.SetLimits(s.MaxConcurrentDownloads)
}

func (a *App) GetPackIndex() ([]api.PackIndexEntry, error) {
	return a.packs.GetPackIndex()
}

// PauseDownload — м'яка зупинка якання конкретної збірки.
func (a *App) PauseDownload(packID string) {
	a.sourceOf(packID).pause(packID)
}

// getActiveSyncPackIDs повертає ID усіх збірок, що зараз синхронізуються (кілька одночасно).
func (a *App) getActiveSyncPackIDs() []string {
	if a.syncMgr == nil {
		return nil
	}
	return a.syncMgr.ActivePackIDs()
}

// syncStateStore повертає сховище InstallState для V2-системи синхронізації.
func (a *App) syncStateStore() *syncengine.StateStore {
	return syncengine.NewStateStore(a.cfg.Dir())
}

func (a *App) DownloadPack(packID string) {
	a.sourceOf(packID).download(packID)
}

// resumeModpackImport продовжує завантаження кастомної збірки після паузи (кнопка «Продовжити»).
func (a *App) resumeModpackImport(packID string) (custompack.Pack, error) {
	pack, ok := a.customPacks.Get(packID)
	if !ok {
		return custompack.Pack{}, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	a.customImportMu.Lock()
	delete(a.customImportPaused, packID)
	a.customImportMu.Unlock()
	if pack.ArchivePath == "" {
		return a.DownloadBrowserModpack(packID)
	}
	if strings.EqualFold(filepath.Ext(pack.ArchivePath), shaurmpackExt) {
		return a.resumeShaurmpackImport(pack)
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.customImportMu.Lock()
	a.customImportCancel[packID] = cancel
	a.customImportMu.Unlock()
	packName := pack.Name
	archivePath := pack.ArchivePath
	endRun := a.beginCustomImportRun(packID)

	go func() {
		defer crashguard.Recover("ResumeModpackImport")
		defer endRun()
		defer func() {
			cancel()
			a.customImportMu.Lock()
			delete(a.customImportCancel, packID)
			a.customImportMu.Unlock()
		}()
		detected, err := custompack.DetectArchive(archivePath)
		if err != nil {
			a.emit("download:error", map[string]string{"packId": packID, "message": err.Error()})
			return
		}
		res, err := a.importBrowserArchiveInto(ctx, archivePath, detected, pack, pack.SourceVersionID)
		if err != nil {
			if ctx.Err() == nil {
				a.emit("download:error", map[string]string{"packId": packID, "message": err.Error()})
			}
			return
		}
		a.applyMinecraftDefaultsNow(res.ID)
		a.emit("builds:changed", res.ID)
	}()

	return custompack.Pack{ID: packID, Name: packName}, nil
}

// CancelDownload — повне скасування якання конкретної збірки.
func (a *App) CancelDownload(packID string) {
	a.sourceOf(packID).cancel(packID)
}

// isCustomPack — чи збірка з цим ID належить кастомному сховищу.
func (a *App) isCustomPack(packID string) bool {
	if a.isShaurmaRegistered(packID) {
		return false
	}
	_, ok := a.customPacks.Get(packID)
	return ok
}

// packDir повертає теку збірки залежно від типу.
func (a *App) packDir(packID, kind string) string {
	if t, ok := a.serverForModTarget(packID); ok {
		return t.srv.Dir
	}
	if kind == "" {
		if a.buildsReg != nil {
			if entry, ok := a.buildsReg.Get(packID); ok {
				kind = string(entry.Kind)
			}
		}
		if kind == "" {
			kind = string(builds.KindCustom)
		}
	}
	if kind == string(builds.KindShaurma) {
		newDir := filepath.Join(a.cfg.ShaurmaPacksDir(), packID)
		if _, err := os.Stat(newDir); err == nil {
			return newDir
		}
		oldDir := filepath.Join(a.cfg.InstancesDir(), packID)
		if _, err := os.Stat(oldDir); err == nil {
			return oldDir
		}
		return newDir
	}
	return packdir.Dir(a.cfg.InstancesDir(), packID)
}

// gameDir повертає .minecraft теку збірки (авто-детект kind).
func (a *App) gameDir(packID string) string {
	if t, ok := a.serverForModTarget(packID); ok {
		return t.srv.Dir
	}
	return filepath.Join(a.packDir(packID, ""), ".minecraft")
}

// packByID повертає Шаурма-збірку за ID.
func (a *App) packByID(id string) (*api.PackIndexEntry, error) {
	return a.packs.GetPackByID(id)
}

// GetPackAsset повертає data URL асета збірки (іконка/фон) через бекенд.
func (a *App) GetPackAsset(assetURL string) (string, error) {
	if strings.HasPrefix(assetURL, "local-file://") {
		return localFileDataURL(localFilePath(assetURL))
	}
	if a.packs == nil {
		return "", fmt.Errorf("pack provider unavailable")
	}
	return a.packs.AssetDataURL(assetURL)
}

func (a *App) GetPackWiki(packID string) (*syncengine.PackWikiDoc, error) {
	return a.packs.GetPackWiki(packID)
}

// GetPackWhitelist повертає повні записи білого списку моду.
func (a *App) GetPackWhitelist(packID string) ([]syncengine.WhitelistEntry, error) {
	if a.packs == nil {
		return nil, fmt.Errorf("pack provider unavailable")
	}
	return a.packs.GetPackWhitelist(packID)
}

// localFileDataURL читає локальний файл іконки/фону кастомної збірки і повертає його як data.
func localFileDataURL(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("не вдалося прочитати локальний асет: %w", err)
	}
	return imagemime.DataURL(data, path), nil
}

// GetInstanceConfig повертає редаговані параметри збірки (RAM, JVM-аргументи, вікно гри, команди, сервери).
func (a *App) GetInstanceConfig(id string) model.InstanceConfig {
	return a.cfg.GetInstanceConfig(id)
}

// SaveInstanceConfig зберігає редаговані параметри однієї збірки.
func (a *App) SaveInstanceConfig(cfg model.InstanceConfig) error {
	if err := a.cfg.SaveInstanceConfig(cfg); err != nil {
		return err
	}
	a.emit("sandbox:changed", cfg.ID)
	return nil
}

func (a *App) SearchContent(query string) ([]model.BrowserEntry, error) {
	return a.modrinth.Search(query, 20)
}

func (a *App) GetMods(instanceID string) ([]model.ModEntry, error) {
	return a.modMgr.ListMods(a.instanceModsDir(instanceID))
}

func (a *App) ToggleMod(instanceID, fileName string, enabled bool) error {
	if err := a.shareLockErr("build", instanceID); err != nil {
		return err
	}
	// Моди з джерела можна тимчасово вимкнути: синхронізація лишає їх вимкненими.
	st, dir := a.packSourceStore(instanceID), a.instanceModsDir(instanceID)
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	if enabled {
		if _, err := st.CancelPending(fileName); err != nil {
			return err
		}
	}
	err := a.modMgr.ToggleMod(dir, fileName, enabled)
	if err != nil && !enabled && !os.IsNotExist(err) && a.modTargetRunning(instanceID) {
		// Гра тримає jar відкритим: мод вимкнеться після її зупинки.
		return st.Postpone(dir, fileName, modsource.PendingDisable)
	}
	return err
}

// recordSyncProgress наповнює dlTransient-канал прогресу.
func (a *App) recordSyncProgress(sp syncengine.RunnerProgress) {
	p := &builds.Progress{
		Percent:     sp.OverallPercent,
		BytesDone:   sp.BytesDownloaded,
		BytesTotal:  sp.BytesTotal,
		FilesDone:   sp.FilesCompleted,
		FilesTotal:  sp.FilesTotal,
		CurrentFile: sp.CurrentFile,
		SpeedBPS:    int64(sp.SpeedBPS),
		Mode:        string(sp.Mode),
		Stage:       string(sp.Stage),
		NoInternet:  sp.NoInternet,
	}
	a.dlTransientMu.Lock()
	defer a.dlTransientMu.Unlock()

	if a.isLaunchTracked(sp.PackID) && (sp.Mode == syncengine.ModeRunning || sp.Mode == syncengine.ModePaused) {
		a.emitLaunchProgressPct(sp.PackID, LaunchStageWorkerUpdate, sp.CurrentFile, sp.OverallPercent)
	}

	switch sp.Mode {
	case syncengine.ModeRunning:
		a.dlTransient[sp.PackID] = p
	case syncengine.ModePaused:
		a.dlTransient[sp.PackID] = p
	case syncengine.ModeCancelled:
		delete(a.dlTransient, sp.PackID)
	case syncengine.ModeComplete:
		delete(a.dlTransient, sp.PackID)
		version := ""
		if e, err := a.packs.GetPackByID(sp.PackID); err == nil && e != nil {
			version = firstNonEmpty(e.Version, e.UpdatedAt)
		}
		a.buildsReg.SetInstalled(sp.PackID, builds.KindShaurma, version)
		a.emit("builds:changed", sp.PackID)
	case syncengine.ModeError:
		delete(a.dlTransient, sp.PackID)
	default:
		a.dlTransient[sp.PackID] = p
	}
	a.refreshTaskbarProgressLocked()
}

// refreshTaskbarProgressLocked перемальовує прогрес у панелі завдань за поточним станом усіх активних операцій.
func (a *App) refreshTaskbarProgressLocked() {
	a.drawTaskbarLocked()
	a.activityNotify()
}
