package main

import (
	"shaurma-launcher-backend/internal/installlog"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/safedel"
)

// BrowseModpackArchive відкриває діалог вибору файлу модпаку для імпорту.
func (a *App) BrowseModpackArchive() (string, error) {
	return bridgeDialogOpenFile("Виберіть файл модпаку", false, map[string][]string{
		"Модпаки (*.mrpack;*.zip;*.shaurmpack;*.shaurmbundle)": {"mrpack", "zip", "shaurmpack", "shaurmbundle"},
	}), nil
}

// DetectModpackArchive розпізнає обраний файл без довантаження файлів.
func (a *App) DetectModpackArchive(archivePath string) (*custompack.DetectedPack, error) {
	return custompack.DetectArchive(archivePath)
}

// customImportProgressToBuildsProgress мапить custompack.ImportProgress у той самий builds.Progress.
func customImportProgressToBuildsProgress(ip custompack.ImportProgress) *builds.Progress {
	return &builds.Progress{
		Percent:     percentOf(ip.BytesDownloaded, ip.BytesTotal, ip.FilesCompleted, ip.FilesTotal),
		BytesDone:   ip.BytesDownloaded,
		BytesTotal:  ip.BytesTotal,
		FilesDone:   ip.FilesCompleted,
		FilesTotal:  ip.FilesTotal,
		CurrentFile: ip.CurrentFile,
		SpeedBPS:    int64(ip.SpeedBPS),
		Mode:        "running",
		Stage:       ip.Stage,
	}
}

func percentOf(bytesDone, bytesTotal int64, filesDone, filesTotal int) int {
	if bytesTotal > 0 {
		return int(bytesDone * 100 / bytesTotal)
	}
	if filesTotal > 0 {
		return filesDone * 100 / filesTotal
	}
	return 0
}

// customSyncProgressPayload — рівно той JSON-контракт, що фронтендний тип SyncProgress (types.ts).
type customSyncProgressPayload struct {
	PackID          string  `json:"packId"`
	PackName        string  `json:"packName"`
	Mode            string  `json:"mode"`
	FilesTotal      int     `json:"filesTotal"`
	FilesCompleted  int     `json:"filesCompleted"`
	BytesTotal      int64   `json:"bytesTotal"`
	BytesDownloaded int64   `json:"bytesDownloaded"`
	OverallPercent  int     `json:"overallPercent"`
	CurrentFile     string  `json:"currentFile"`
	SpeedBps        float64 `json:"speedBps"`
	Stage           string  `json:"stage"`
	NoInternet      bool    `json:"noInternet"`
	Done            bool    `json:"done"`
	ErrorMsg        string  `json:"errorMsg,omitempty"`
	IconURL         string  `json:"iconUrl,omitempty"`
}

func customImportProgressToSyncPayload(ip custompack.ImportProgress, packName string) customSyncProgressPayload {
	mode := "running"
	if ip.Error != nil {
		mode = "error"
	} else if ip.Done {
		mode = "complete"
	}
	errMsg := ""
	if ip.Error != nil {
		errMsg = ip.Error.Error()
	}
	return customSyncProgressPayload{
		PackID:          ip.PackID,
		PackName:        packName,
		Mode:            mode,
		FilesTotal:      ip.FilesTotal,
		FilesCompleted:  ip.FilesCompleted,
		BytesTotal:      ip.BytesTotal,
		BytesDownloaded: ip.BytesDownloaded,
		OverallPercent:  percentOf(ip.BytesDownloaded, ip.BytesTotal, ip.FilesCompleted, ip.FilesTotal),
		CurrentFile:     ip.CurrentFile,
		SpeedBps:        ip.SpeedBPS,
		Stage:           ip.Stage,
		Done:            ip.Done,
		ErrorMsg:        errMsg,
	}
}

// ImportModpackArchive виконує повний імпорт (розпаковка + довантаження модів) у фоні.
func (a *App) ImportModpackArchive(archivePath string, detected *custompack.DetectedPack, name, color, iconSrcPath, icon string) (custompack.Pack, error) {
	settings := a.cfg.GetSettings()
	packName := firstNonEmpty(name, detected.SuggestedName)

	preID := a.customPacks.UniqueID(packName)
	a.installs().Begin(installlog.Event{Kind: installlog.KindPack, Target: preID, Title: packName,
		Retry: &installlog.Retry{Archive: archivePath, Name: packName, Color: color, Icon: icon}})
	ctx, cancel := context.WithCancel(context.Background())
	packIDCh := make(chan string, 1)
	resultCh := make(chan struct {
		pack custompack.Pack
		err  error
	}, 1)

	endRun := a.beginCustomImportRun(preID)
	go func() {
		defer crashguard.Recover("ImportModpackArchive")
		defer endRun()
		pack, err := custompack.ImportArchive(
			ctx, a.customPacks, a.cfg.InstancesDir(), archivePath, detected,
			custompack.ImportParams{
				Name: name, Color: color, IconSrcPath: iconSrcPath, Icon: icon, ArchivePath: archivePath,
				PreassignedID:         preID,
				BlockedHandler:        a.blockedModsHandler(preID),
				UseModrinthForBlocked: settings.UseModrinthForBlocked,
			},
			settings.MaxConcurrentDownloads,
			func(ip custompack.ImportProgress) {
				select {
				case packIDCh <- ip.PackID:
				default:
				}
				if ctx.Err() != nil {
					return
				}
				a.recordCustomImportProgress(ip)
				payload := customImportProgressToSyncPayload(ip, packName)
				if cp, ok := a.customPacks.Get(ip.PackID); ok && cp.IconPath != "" {
					payload.IconURL = a.packAssetURL(cp, cp.IconPath)
				}
				a.emit("sync:progress", payload)
			},
		)
		resultCh <- struct {
			pack custompack.Pack
			err  error
		}{pack, err}
	}()

	select {
	case id := <-packIDCh:
		a.customImportMu.Lock()
		a.customImportCancel[id] = cancel
		a.customImportMu.Unlock()
		go func() {
			defer crashguard.Recover("ImportModpackArchive")
			res := <-resultCh
			a.customImportMu.Lock()
			delete(a.customImportCancel, id)
			a.customImportMu.Unlock()
			if res.err != nil {
				if ctx.Err() == nil {
					packName := id
					if cp, ok := a.customPacks.Get(id); ok && cp.Name != "" {
						packName = cp.Name
					}
					a.dlTransientMu.Lock()
					delete(a.dlTransient, id)
					a.dlTransientMu.Unlock()
					a.clearCustomImportState(id)
					a.emit("sync:progress", customSyncProgressPayload{
						PackID: id, PackName: packName, Mode: "error",
						Done: true, ErrorMsg: res.err.Error(),
					})
					if cp, ok := a.customPacks.Get(id); ok && cp.Source == "import" {
						_ = a.customPacks.Delete(id)
					}
					a.emit("download:error", map[string]string{"packId": id, "message": res.err.Error()})
				} else {
					a.finalizeCustomPaused(id)
				}
			} else {
				a.customImportMu.Lock()
				delete(a.customImportPaused, id)
				a.customImportMu.Unlock()
				if checked := a.popBlockedCheckedMods(id); len(checked) > 0 {
					checkedSet := make(map[string]bool, len(checked))
					for _, fn := range checked {
						checkedSet[fn] = true
					}
					_, _, _ = a.customPacks.Update(id, func(cp *custompack.Pack) error {
						for i := range cp.BlockedMods {
							if checkedSet[cp.BlockedMods[i].FileName] {
								cp.BlockedMods[i].Downloaded = true
							}
						}
						return nil
					})
				}
				a.applyMinecraftDefaultsNow(id)
				a.emit("builds:changed", res.pack.ID)
			}
		}()
		return custompack.Pack{ID: id, Name: firstNonEmpty(name, detected.SuggestedName)}, nil
	case res := <-resultCh:
		cancel()
		if res.err != nil {
			a.installs().Observe(installlog.Event{Kind: installlog.KindPack, Target: preID, State: installlog.Failed, Err: res.err.Error()})
			return custompack.Pack{}, res.err
		}
		a.applyMinecraftDefaultsNow(res.pack.ID)
		a.emit("builds:changed", res.pack.ID)
		return res.pack, nil
	}
}

// customImportRun — лічильник активних фонових конвеєрів імпорту одного packID.
type customImportRun struct {
	n    int
	idle chan struct{}
}

// beginCustomImportRun реєструє запуск фонового конвеєра імпорту для packID.
func (a *App) beginCustomImportRun(packID string) func() {
	a.customImportMu.Lock()
	r := a.customImportRuns[packID]
	if r == nil || r.n == 0 {
		r = &customImportRun{idle: make(chan struct{})}
		a.customImportRuns[packID] = r
	}
	r.n++
	a.customImportMu.Unlock()
	return func() {
		a.customImportMu.Lock()
		r.n--
		if r.n == 0 {
			close(r.idle)
			if a.customImportRuns[packID] == r {
				delete(a.customImportRuns, packID)
			}
		}
		a.customImportMu.Unlock()
	}
}

// waitCustomImportStopped чекає (до timeout), поки фоновий імпорт packID реально завершиться після cancel().
func (a *App) waitCustomImportStopped(packID string, timeout time.Duration) {
	a.customImportMu.Lock()
	r := a.customImportRuns[packID]
	a.customImportMu.Unlock()
	if r == nil {
		return
	}
	select {
	case <-r.idle:
	case <-time.After(timeout):
		log.Printf("DeletePack: імпорт %s не зупинився за %s, продовжуємо видалення", packID, timeout)
	}
}

// pauseModpackImport — м'яка зупинка активного імпорту модпаку (кнопка «Зупинити»).
func (a *App) pauseModpackImport(packID string) {
	a.customImportMu.Lock()
	cancel, ok := a.customImportCancel[packID]
	if ok {
		a.customImportPaused[packID] = true
	}
	a.customImportMu.Unlock()
	if ok {
		cancel()
		a.emitCustomPaused(packID)
	}
}

// emitCustomPaused виставляє стан збірки в dlTransient з Mode="paused" і емітить sync:progress з mode='paused'.
func (a *App) emitCustomPaused(packID string) {
	packName := packID
	if cp, ok := a.customPacks.Get(packID); ok && cp.Name != "" {
		packName = cp.Name
	}
	payload := customSyncProgressPayload{PackID: packID, PackName: packName, Mode: "paused", Stage: custompack.StageDownloading}
	a.dlTransientMu.Lock()
	p, ok := a.dlTransient[packID]
	if !ok {
		p = &builds.Progress{Mode: "paused", Stage: custompack.StageDownloading}
		a.dlTransient[packID] = p
	}
	p.Mode = "paused"
	payload.FilesTotal = p.FilesTotal
	payload.FilesCompleted = p.FilesDone
	payload.BytesTotal = p.BytesTotal
	payload.BytesDownloaded = p.BytesDone
	payload.OverallPercent = p.Percent
	payload.CurrentFile = p.CurrentFile
	payload.SpeedBps = float64(p.SpeedBPS)
	payload.Stage = p.Stage
	a.saveCustomImportStateLocked(custompack.ImportProgress{
		PackID:          packID,
		Stage:           p.Stage,
		FilesCompleted:  p.FilesDone,
		FilesTotal:      p.FilesTotal,
		BytesDownloaded: p.BytesDone,
		BytesTotal:      p.BytesTotal,
	})
	a.refreshTaskbarProgressLocked()
	a.dlTransientMu.Unlock()
	a.emit("sync:progress", payload)
}

// finalizeCustomPaused — «останнє слово» паузи після повного завершення конвеєра імпорту (result-горутина).
func (a *App) finalizeCustomPaused(packID string) {
	a.customImportMu.Lock()
	paused := a.customImportPaused[packID]
	delete(a.customImportPaused, packID)
	a.customImportMu.Unlock()
	if paused {
		a.emitCustomPaused(packID)
	}
}

// CancelModpackImport скасовує активний імпорт.
func (a *App) CancelModpackImport(packID string) {
	a.cancelCustomImport(packID)
}

// cancelCustomImport — спільна частина повного скасування імпорту.
func (a *App) cancelCustomImport(packID string) {
	packName := packID
	if cp, ok := a.customPacks.Get(packID); ok && cp.Name != "" {
		packName = cp.Name
	}
	a.customImportMu.Lock()
	cancel, ok := a.customImportCancel[packID]
	delete(a.customImportPaused, packID)
	a.customImportMu.Unlock()
	if ok {
		cancel()
	}
	a.dlTransientMu.Lock()
	delete(a.dlTransient, packID)
	a.refreshTaskbarProgressLocked()
	a.dlTransientMu.Unlock()

	a.clearCustomImportState(packID)
	packDir := a.packDir(packID, "")
	cp, _ := a.customPacks.Get(packID)
	if cp.Source == "import" {
		_ = retryRemoveAll(packDir)
		_ = a.customPacks.Delete(packID)
	} else {
		removePartFiles(filepath.Join(packDir, ".minecraft"))
		_ = safedel.RemoveAll(filepath.Join(packDir, ".download"))
	}
	a.emit("sync:progress", customSyncProgressPayload{PackID: packID, PackName: packName, Mode: "cancelled", Done: true})
}

func (a *App) blockedModsHandler(packID string) custompack.BlockedHandlerFunc {
	return func(ctx context.Context, blocked []custompack.BlockedCFMod, allowModrinth bool) (custompack.BlockedModsDecision, error) {
		ch := make(chan custompack.BlockedModsDecision, 1)
		a.customImportMu.Lock()
		a.blockedWaiters[packID] = ch
		a.customImportMu.Unlock()
		defer func() {
			a.customImportMu.Lock()
			delete(a.blockedWaiters, packID)
			a.customImportMu.Unlock()
		}()

		packName := packID
		if cp, ok := a.customPacks.Get(packID); ok && cp.Name != "" {
			packName = cp.Name
		}
		a.emit("sync:progress", customSyncProgressPayload{
			PackID: packID, PackName: packName, Mode: "running",
			Stage:       custompack.StageDownloading,
			CurrentFile: "Очікуємо рішення щодо заблокованих модів…",
		})
		a.emit("import:blocked", map[string]any{"packId": packID, "mods": blocked, "allowModrinth": allowModrinth})

		select {
		case d := <-ch:
			return d, nil
		case <-ctx.Done():
			return custompack.BlockedDecisionCancel, ctx.Err()
		}
	}
}

// RespondBlockedMods — відповідь фронтенду на діалог заблокованих модів (подія import:blocked).
func (a *App) RespondBlockedMods(packID, decision string, checkedMods string) {
	if checkedMods != "" {
		a.customImportMu.Lock()
		if a.blockedCheckedMods == nil {
			a.blockedCheckedMods = make(map[string][]string)
		}
		a.blockedCheckedMods[packID] = strings.Split(checkedMods, ",")
		a.customImportMu.Unlock()
	}

	a.customImportMu.Lock()
	ch, ok := a.blockedWaiters[packID]
	a.customImportMu.Unlock()
	if !ok {
		return
	}
	sendDecision := func(d custompack.BlockedModsDecision) {
		select {
		case ch <- d:
		default:
		}
	}
	switch custompack.BlockedModsDecision(decision) {
	case custompack.BlockedDecisionModrinth, custompack.BlockedDecisionSkip, custompack.BlockedDecisionManual:
		sendDecision(custompack.BlockedModsDecision(decision))
	case custompack.BlockedDecisionCancel:
		sendDecision(custompack.BlockedDecisionCancel)
	}
}

// customImportStateSaveInterval — мінімальний інтервал між записами стану імпорту у custom-packs.json.
const customImportStateSaveInterval = 700 * time.Millisecond

// saveCustomImportStateLocked зберігає персистентний стан імпорту.
func (a *App) saveCustomImportStateLocked(ip custompack.ImportProgress) {
	if ip.PackID == "" {
		return
	}
	a.customImportStateMu.Lock()
	if last, ok := a.customImportStateAt[ip.PackID]; ok && time.Since(last) < customImportStateSaveInterval {
		a.customImportStateMu.Unlock()
		return
	}
	a.customImportStateAt[ip.PackID] = time.Now()
	a.customImportStateMu.Unlock()

	_, _, _ = a.customPacks.Update(ip.PackID, func(p *custompack.Pack) error {
		st := p.ImportState
		if st == nil {
			st = &custompack.ImportState{}
		}
		st.Stage = ip.Stage
		st.FilesCompleted = ip.FilesCompleted
		st.FilesTotal = ip.FilesTotal
		st.BytesDownloaded = ip.BytesDownloaded
		st.BytesTotal = ip.BytesTotal
		st.ArchivePath = p.ArchivePath
		st.UpdatedAt = time.Now()
		p.ImportState = st
		return nil
	})
}

// saveCustomImportState — те саме, але для виклику без захопленого dlTransientMu (сама бере м'ютекс).
func (a *App) saveCustomImportState(ip custompack.ImportProgress) {
	a.dlTransientMu.Lock()
	defer a.dlTransientMu.Unlock()
	a.saveCustomImportStateLocked(ip)
}

// clearCustomImportState прибирає персистентний стан імпорту з запису збірки.
func (a *App) clearCustomImportState(packID string) {
	if packID == "" {
		return
	}
	a.customImportStateMu.Lock()
	delete(a.customImportStateAt, packID)
	a.customImportStateMu.Unlock()
	_, _, _ = a.customPacks.Update(packID, func(p *custompack.Pack) error {
		p.ImportState = nil
		return nil
	})
}

// removePartFiles рекурсивно видаляє *.part файли в теці — частково скачані моди при імпорті.
func removePartFiles(dir string) {
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(info.Name(), ".part") {
			_ = os.Remove(path)
		}
		return nil
	})
}

func (a *App) recordCustomImportProgress(ip custompack.ImportProgress) {
	a.dlTransientMu.Lock()
	defer a.dlTransientMu.Unlock()

	if ip.Error != nil {
		delete(a.dlTransient, ip.PackID)
		a.clearCustomImportState(ip.PackID)
		a.refreshTaskbarProgressLocked()
		return
	}
	if ip.Done {
		delete(a.dlTransient, ip.PackID)
		a.buildsReg.SetInstalled(ip.PackID, builds.KindCustom, "")
		if p, ok := a.customPacks.Get(ip.PackID); ok {
			go a.applyDefaultServers(ip.PackID, p.MCVersion) // поза блокуванням: пише servers.dat
		}
		a.clearCustomImportState(ip.PackID)
		a.refreshTaskbarProgressLocked()
		return
	}
	a.dlTransient[ip.PackID] = customImportProgressToBuildsProgress(ip)
	a.saveCustomImportStateLocked(ip)
	a.refreshTaskbarProgressLocked()
}

// ToggleBlockedModDownloaded позначає/знімає позначку «скачано» для мода з BlockedMods.
func (a *App) ToggleBlockedModDownloaded(packID, fileName string, downloaded bool) error {
	_, found, err := a.customPacks.Update(packID, func(p *custompack.Pack) error {
		for i := range p.BlockedMods {
			if p.BlockedMods[i].FileName == fileName {
				p.BlockedMods[i].Downloaded = downloaded
				break
			}
		}
		return nil
	})
	if !found {
		return fmt.Errorf("кастомну збірку не знайдено: %s", packID)
	}
	return err
}

// popBlockedCheckedMods витягує та видаляє список позначених галочками модів для даної збірки.
func (a *App) popBlockedCheckedMods(packID string) []string {
	a.customImportMu.Lock()
	defer a.customImportMu.Unlock()
	checked := a.blockedCheckedMods[packID]
	delete(a.blockedCheckedMods, packID)
	return checked
}

// PreparePackwizImport завантажує збірку packwiz за посиланням на pack.toml і перетворює її на .mrpack
// у кеші лаунчера. Повертає шлях до архіву: далі його ставить звичайний імпорт (DetectModpackArchive/ImportModpackArchive).
// Прогрес — подія "packwiz:progress".
func (a *App) PreparePackwizImport(packURL string) (string, error) {
	dir := filepath.Join(a.cfg.CacheDir(), "packwiz")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if old, _ := filepath.Glob(filepath.Join(dir, "*.mrpack")); len(old) > 0 {
		for _, p := range old {
			if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
				_ = os.Remove(p)
			}
		}
	}
	f, err := os.CreateTemp(dir, "packwiz-*.mrpack")
	if err != nil {
		return "", err
	}
	out := f.Name()
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	err = custompack.ConvertPackwizToMrpack(ctx, packURL, out, custompack.NewCurseForgeClient(), func(p custompack.PackwizProgress) {
		a.emit("packwiz:progress", p)
	})
	if err != nil {
		_ = os.Remove(out)
		return "", err
	}
	return out, nil
}
