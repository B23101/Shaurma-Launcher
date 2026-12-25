package main

import (
	"errors"
	"shaurma-launcher-backend/internal/installlog"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/fetch"
	"shaurma-launcher-backend/internal/imageconvert"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/safedel"
	"strconv"
	"strings"
)

type BrowserModpackAlreadyInstalledError struct {
	PackID   string
	PackName string
}

func (e *BrowserModpackAlreadyInstalledError) Error() string {
	return fmt.Sprintf("already-installed:%s:%s", e.PackID, e.PackName)
}

// BrowserModpackInstallCheck — результат CheckBrowserModpackInstalled.
type BrowserModpackInstallCheck struct {
	AlreadyInstalled bool   `json:"alreadyInstalled"`
	ExistingPackID   string `json:"existingPackId,omitempty"`
	ExistingPackName string `json:"existingPackName,omitempty"`
}

// CheckBrowserModpackInstalled перевіряє.
func (a *App) CheckBrowserModpackInstalled(source, projectID string) BrowserModpackInstallCheck {
	existing, ok := a.customPacks.FindBySource(source, projectID)
	if !ok {
		return BrowserModpackInstallCheck{}
	}
	return BrowserModpackInstallCheck{
		AlreadyInstalled: true,
		ExistingPackID:   existing.ID,
		ExistingPackName: existing.Name,
	}
}

func (a *App) GetInstalledBrowserModpacks() map[string][]string {
	out := make(map[string][]string)
	for _, pack := range a.customPacks.List() {
		if pack.Source != "" && pack.SourceProjectID != "" {
			out[pack.Source] = append(out[pack.Source], pack.SourceProjectID)
		}
	}
	return out
}

// CreateBrowserModpack створює з модпаку «інтернет-збірку» в стані «НЕ завантажено».
func (a *App) CreateBrowserModpack(source, projectID, versionID string, force bool) (custompack.Pack, error) {
	if !force {
		if existing, ok := a.customPacks.FindBySource(source, projectID); ok {
			return custompack.Pack{}, &BrowserModpackAlreadyInstalledError{PackID: existing.ID, PackName: existing.Name}
		}
	}
	detail, err := a.GetBrowserProjectDetail(source, projectID)
	if err != nil {
		return custompack.Pack{}, err
	}

	archiveURL, fileName, mcVersion, loader, err := a.browserVersionArchiveInfo(source, projectID, versionID)
	if err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося визначити посилання на архів модпаку: %w", err)
	}
	if archiveURL == "" {
		return custompack.Pack{}, fmt.Errorf("не вдалося визначити посилання на архів модпаку")
	}

	id, packName := a.customPacks.UniqueIDAndName(detail.Name)
	packDir := filepath.Join(a.cfg.InstancesDir(), id)
	if err := os.MkdirAll(packDir, 0755); err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося створити теку збірки: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(packDir, ".minecraft"), 0755); err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося створити .minecraft: %w", err)
	}

	iconPath, dominantColor := imageconvert.FetchIconToPNG(detail.IconURL, packDir)

	backgroundPath := ""
	if bgURL := browserBackgroundURL(detail); bgURL != "" {
		backgroundPath = imageconvert.FetchImageToPNG(bgURL, packDir, "background")
	}

	pack := custompack.Pack{
		ID:                id,
		Name:              packName,
		Color:             dominantColor,
		MCVersion:         mcVersion,
		Loader:            loader,
		Source:            detail.Source,
		SourceProjectID:   detail.ProjectID,
		SourceVersionID:   versionID,
		SourceProjectSlug: detail.Slug,
		SourceArchiveURL:  archiveURL,
		ImportFile:        fileName,
	}
	if iconPath != "" {
		if filepath.IsAbs(iconPath) {
			pack.IconPath = filepath.Base(iconPath)
		} else {
			pack.IconPath = iconPath
		}
	}
	if backgroundPath != "" {
		if filepath.IsAbs(backgroundPath) {
			pack.BackgroundPath = filepath.Base(backgroundPath)
		} else {
			pack.BackgroundPath = backgroundPath
		}
	}

	if err := a.customPacks.Save(pack); err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося створити збірку: %w", err)
	}
	a.emit("builds:changed", pack.ID)
	return pack, nil
}

// browserBackgroundURL обирає зображення галереї проєкту для фону збірки.
func browserBackgroundURL(detail *BrowserProjectDetail) string {
	if detail == nil || len(detail.Gallery) == 0 {
		return ""
	}
	for _, g := range detail.Gallery {
		if g.Featured {
			return g.URL
		}
	}
	return detail.Gallery[0].URL
}

// browserVersionArchiveInfo повертає.
func (a *App) browserVersionArchiveInfo(source, projectID, versionID string) (string, string, string, string, error) {
	var (
		archiveURL, fileName string
		mcVersions           []string
		loaders              []string
	)
	switch source {
	case "modrinth":
		versions, err := a.GetBrowserProjectVersions(source, projectID, "modpack", "", "")
		if err != nil {
			return "", "", "", "", fmt.Errorf("не вдалося отримати версії з Modrinth: %w", err)
		}
		found := false
		for i := range versions {
			if versions[i].ID == versionID {
				archiveURL = versions[i].FileURL
				fileName = versions[i].FileName
				mcVersions = versions[i].GameVersions
				loaders = versions[i].Loaders
				found = true
				break
			}
		}
		if !found {
			return "", "", "", "", fmt.Errorf("версію %s не знайдено серед версій Modrinth-проєкту %s", versionID, projectID)
		}
		if archiveURL == "" {
			return "", "", "", "", fmt.Errorf("версія %s не має файлу для завантаження (Modrinth)", versionID)
		}
	case "curseforge":
		if !custompack.CurseForgeAvailable() {
			return "", "", "", "", custompack.KeyError("CurseForge API-ключ не налаштовано у цій збірці лаунчера — встановлення модпаків з CurseForge недоступне")
		}
		fileID, err := strconv.Atoi(versionID)
		if err != nil {
			return "", "", "", "", fmt.Errorf("некоректний ID файлу CurseForge: %s", versionID)
		}
		info, err := a.cfClient().GetModFile(atoiOr0(projectID), fileID)
		if err != nil {
			return "", "", "", "", err
		}
		archiveURL = info.DownloadURL
		fileName = info.FileName
		mcVersions = custompack.CFVersionsOnly(info.GameVersions)
		loaders = info.ModLoaders
	default:
		return "", "", "", "", fmt.Errorf("невідоме джерело контенту: %s", source)
	}
	mc := ""
	if len(mcVersions) > 0 {
		mc = mcVersions[0]
	}
	ld := ""
	if len(loaders) > 0 {
		ld = strings.ToLower(loaders[0])
	}
	return archiveURL, fileName, mc, ld, nil
}

// DownloadBrowserModpack встановлює «не завантажений» модпак (створений CreateBrowserModpack).
func (a *App) DownloadBrowserModpack(packID string) (custompack.Pack, error) {
	pack, ok := a.customPacks.Get(packID)
	if !ok {
		return custompack.Pack{}, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if pack.SourceArchiveURL == "" {
		return custompack.Pack{}, fmt.Errorf("збірка %s не має посилання на архів модпаку", packID)
	}

	ctx, cancel := context.WithCancel(context.Background())
	packDir := a.packDir(packID, "")
	dlDir := filepath.Join(packDir, ".download")
	if err := os.MkdirAll(dlDir, 0755); err != nil {
		cancel()
		return custompack.Pack{}, err
	}
	archivePath := filepath.Join(dlDir, mods.SafeFileNameOr(pack.ImportFile, "modpack.mrpack"))

	a.customImportMu.Lock()
	a.customImportCancel[packID] = cancel
	a.customImportMu.Unlock()

	packName := pack.Name
	endRun := a.beginCustomImportRun(packID)

	go func() {
		defer crashguard.Recover("DownloadBrowserModpack")
		defer endRun()
		defer func() {
			cancel()
			a.customImportMu.Lock()
			delete(a.customImportCancel, packID)
			a.customImportMu.Unlock()
		}()

		reportArchive := func(done, total int64) {
			pct := 0
			if total > 0 {
				pct = int(done * 100 / total)
			}
			a.recordCustomImportProgress(custompack.ImportProgress{
				PackID:          packID,
				BytesTotal:      total,
				BytesDownloaded: done,
				SpeedBPS:        0,
				Stage:           custompack.StageDownloading,
				CurrentFile:     "модпак " + filepath.Base(archivePath),
			})
			a.emit("sync:progress", customSyncProgressPayload{
				PackID:          packID,
				PackName:        packName,
				Mode:            "running",
				BytesTotal:      total,
				BytesDownloaded: done,
				OverallPercent:  pct,
				CurrentFile:     "модпак " + filepath.Base(archivePath),
				Stage:           custompack.StageDownloading,
			})
		}
		if err := fetch.File(ctx, pack.SourceArchiveURL, archivePath, fetch.Options{Resume: true, KeepExisting: true, Progress: reportArchive}); err != nil {
			if ctx.Err() == nil {
				a.clearCustomImportState(packID)
				a.emit("download:error", map[string]string{"packId": packID, "message": fmt.Sprintf("не вдалося завантажити модпак: %v", err)})
			}
			return
		}

		detected, err := custompack.DetectArchive(archivePath)
		if err != nil {
			a.emit("download:error", map[string]string{"packId": packID, "message": err.Error()})
			return
		}
		res, err := a.importBrowserArchiveInto(ctx, archivePath, detected, pack, pack.SourceVersionID)
		if err != nil {
			if ctx.Err() == nil {
				a.clearCustomImportState(packID)
				a.emit("download:error", map[string]string{"packId": packID, "message": err.Error()})
			} else {
				a.finalizeCustomPaused(packID)
			}
			return
		}
		safedel.RemoveAll(dlDir)
		ensureBuildsRegistered(a, res.ID)
		a.emit("builds:changed", res.ID)
	}()

	return custompack.Pack{ID: packID, Name: packName}, nil
}

func (a *App) importBrowserArchiveInto(ctx context.Context, archivePath string, detected *custompack.DetectedPack, pack custompack.Pack, versionID string) (custompack.Pack, error) {
	settings := a.cfg.GetSettings()
	pack, err := custompack.ImportArchive(
		ctx, a.customPacks, a.cfg.InstancesDir(), archivePath, detected,
		custompack.ImportParams{
			Name:                  pack.Name,
			Color:                 pack.Color,
			IconSrcPath:           pack.IconPath,
			BackgroundSrcPath:     pack.BackgroundPath,
			Source:                pack.Source,
			SourceProjectID:       pack.SourceProjectID,
			SourceVersionID:       versionID,
			SourceProjectSlug:     pack.SourceProjectSlug,
			SourceArchiveURL:      pack.SourceArchiveURL,
			ExistingID:            pack.ID,
			BlockedHandler:        a.blockedModsHandler(pack.ID),
			UseModrinthForBlocked: settings.UseModrinthForBlocked,
		},
		settings.MaxConcurrentDownloads,
		func(ip custompack.ImportProgress) {
			if ctx.Err() != nil {
				return
			}
			a.recordCustomImportProgress(ip)
			payload := customImportProgressToSyncPayload(ip, pack.Name)
			if cp, ok := a.customPacks.Get(ip.PackID); ok && cp.IconPath != "" {
				payload.IconURL = a.packAssetURL(cp, cp.IconPath)
			}
			a.emit("sync:progress", payload)
		},
	)
	if err != nil {
		a.clearCustomImportState(pack.ID)
		return custompack.Pack{}, err
	}
	ensureBuildsRegistered(a, pack.ID)
	a.emit("builds:changed", pack.ID)
	return pack, nil
}

// GetPackSourceVersions повертає версії модпаку для збірки-«інтернет-збірки» (кнопка «Оновити з джерела»).
func (a *App) GetPackSourceVersions(packID string) ([]catalog.Version, error) {
	pack, ok := a.customPacks.Get(packID)
	if !ok {
		return nil, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if pack.Source != "modrinth" && pack.Source != "curseforge" {
		return nil, fmt.Errorf("збірка %s не є інтернет-збіркою (джерело: %s)", packID, pack.Source)
	}
	versions, err := a.GetBrowserProjectVersions(pack.Source, pack.SourceProjectID, "modpack", "", "")
	if err != nil {
		return nil, err
	}
	return versions, nil
}

// UpdatePackFromSource оновлює «інтернет-збірку» до вказаної версії.
func (a *App) UpdatePackFromSource(packID, versionID string) (custompack.Pack, error) {
	if cur, ok := a.customPacks.Get(packID); ok && cur.SourceVersionID != versionID {
		a.installs().Begin(installlog.Event{Kind: installlog.KindUpdate, Target: packID, Title: cur.Name, Retry: &installlog.Retry{VersionID: versionID}})
	}
	p, err := a.updatePackFromSource(packID, versionID)
	ev := installlog.Event{Kind: installlog.KindUpdate, Target: packID, State: installlog.Done}
	if err != nil {
		ev.State, ev.Err = installlog.Failed, err.Error()
	}
	a.installs().Observe(ev)
	var rb *custompack.RolledBackError
	if errors.As(err, &rb) {
		a.installs().MarkRolledBack(packID)
	}
	return p, err
}

func (a *App) updatePackFromSource(packID, versionID string) (custompack.Pack, error) {
	pack, ok := a.customPacks.Get(packID)
	if !ok {
		return custompack.Pack{}, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if err := a.errPackRunning(packID); err != nil {
		return custompack.Pack{}, err
	}
	if pack.Source != "modrinth" && pack.Source != "curseforge" {
		return custompack.Pack{}, fmt.Errorf("збірка %s не є інтернет-збіркою", packID)
	}
	if pack.SourceVersionID == versionID {
		return pack, nil
	}

	var archiveURL, fileName string
	switch pack.Source {
	case "modrinth":
		versions, err := a.GetBrowserProjectVersions(pack.Source, pack.SourceProjectID, "modpack", "", "")
		if err != nil {
			return custompack.Pack{}, err
		}
		found := false
		for i := range versions {
			if versions[i].ID == versionID {
				archiveURL = versions[i].FileURL
				fileName = versions[i].FileName
				found = true
				break
			}
		}
		if !found {
			return custompack.Pack{}, fmt.Errorf("версію %s не знайдено в проєкті %s", versionID, pack.SourceProjectID)
		}
	case "curseforge":
		if !custompack.CurseForgeAvailable() {
			return custompack.Pack{}, custompack.ErrNoCurseForgeKey
		}
		fileID, err := strconv.Atoi(versionID)
		if err != nil {
			return custompack.Pack{}, err
		}
		info, err := a.cfClient().GetModFile(atoiOr0(pack.SourceProjectID), fileID)
		if err != nil {
			return custompack.Pack{}, err
		}
		archiveURL = info.DownloadURL
		fileName = info.FileName
	}

	tmpDir, err := os.MkdirTemp("", "shaurma-update-*")
	if err != nil {
		return custompack.Pack{}, err
	}
	defer safedel.RemoveAll(tmpDir)
	archivePath := filepath.Join(tmpDir, mods.SafeFileNameOr(fileName, "modpack.mrpack"))
	if err := fetch.File(context.Background(), archiveURL, archivePath, fetch.Options{Resume: true, KeepExisting: true}); err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося завантажити нову версію: %w", err)
	}
	detected, err := custompack.DetectArchive(archivePath)
	if err != nil {
		return custompack.Pack{}, err
	}

	if _, err := a.CreatePackWorldSnapshot(packID); err != nil {
		return custompack.Pack{}, fmt.Errorf("не вдалося зберегти світи; оновлення скасовано: %w", err)
	}

	settings := a.cfg.GetSettings()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resultCh := make(chan struct {
		pack custompack.Pack
		err  error
	}, 1)
	go func() {
		defer crashguard.Recover("UpdatePackFromSource")
		updated, err := custompack.UpdatePackFromSource(
			ctx, a.customPacks, a.cfg.InstancesDir(), pack, archivePath, detected, versionID,
			settings.MaxConcurrentDownloads,
			a.blockedModsHandler(packID),
			settings.UseModrinthForBlocked,
			func(ip custompack.ImportProgress) {
				a.recordCustomImportProgress(ip)
				a.emitSkippedProtectedFiles(ip.SkippedPaths)
				select {
				case <-ctx.Done():
				default:
					payload := customImportProgressToSyncPayload(ip, pack.Name)
					if cp, ok := a.customPacks.Get(ip.PackID); ok && cp.IconPath != "" {
						payload.IconURL = a.packAssetURL(cp, cp.IconPath)
					}
					a.emit("sync:progress", payload)
				}
			},
		)
		resultCh <- struct {
			pack custompack.Pack
			err  error
		}{updated, err}
	}()
	res := <-resultCh
	if res.err != nil {
		a.emit("download:error", map[string]string{"packId": packID, "message": res.err.Error()})
		return custompack.Pack{}, res.err
	}
	ensureBuildsRegistered(a, res.pack.ID)
	a.applyDefaultServers(res.pack.ID, res.pack.MCVersion)
	a.emit("builds:changed", res.pack.ID)
	return res.pack, nil
}

func ensureBuildsRegistered(a *App, packID string) {
	if a.buildsReg != nil {
		a.buildsReg.SetInstalled(packID, builds.KindCustom, "")
	}
}
