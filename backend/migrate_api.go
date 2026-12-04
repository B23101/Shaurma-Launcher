package main

import (
	"context"
	"fmt"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/launchermigrate"
	"shaurma-launcher-backend/internal/store"
)

// MigrateScan сканує інші лаунчери у їхніх стандартних теках даних.
func (a *App) MigrateScan() launchermigrate.ScanResult {
	res := launchermigrate.Scan()
	a.markAlreadyImported(&res)
	return res
}

// markAlreadyImported позначає збірки, які вже перенесені у цей лаунчер.
func (a *App) markAlreadyImported(res *launchermigrate.ScanResult) {
	if a.customPacks == nil {
		return
	}
	existing := a.customPacks.List()
	for li := range res.Launchers {
		l := &res.Launchers[li]
		for pi := range l.Packs {
			p := &l.Packs[pi]
			if p.AlreadyImported {
				continue
			}
			for _, e := range existing {
				if e.MigratedFrom != nil && e.MigratedFrom.Kind == string(p.Kind) && e.MigratedFrom.ID == p.ID {
					p.AlreadyImported = true
					break
				}
			}
		}
	}
}

// MigrateScanFolder шукає збірки CurseForge у теці, яку вибрав гравець (нестандартне місце інстансів, перенесений диск).
func (a *App) MigrateScanFolder(dir string) launchermigrate.ScanResult {
	res := launchermigrate.Scan()
	launchermigrate.MergeFolder(&res, dir)
	a.markAlreadyImported(&res)
	return res
}

// MigrateStatus — стан системи міграції для пост-логін вікна і віджета в Налаштуваннях.
type MigrateStatus struct {
	ShouldShow     bool                       `json:"shouldShow"`
	PromptShown    bool                       `json:"promptShown"`
	HasAccounts    bool                       `json:"hasAccounts"`
	FoundLaunchers int                        `json:"foundLaunchers"`
	PackCount      int                        `json:"packCount"`
	Launchers      []launchermigrate.Launcher `json:"launchers"`
}

// MigrateStatus повертає стан системи міграції.
func (a *App) MigrateStatus() MigrateStatus {
	s := a.cfg.GetSettings()
	scan := launchermigrate.Scan()
	a.markAlreadyImported(&scan)
	st := MigrateStatus{
		PromptShown:    s.MigrationPromptShown,
		FoundLaunchers: scan.FoundLaunchers,
		HasAccounts:    len(a.cfg.GetAccounts()) > 0,
		Launchers:      []launchermigrate.Launcher{},
	}
	for _, l := range scan.Launchers {
		if l.Found {
			st.Launchers = append(st.Launchers, l)
			for _, p := range l.Packs {
				if !p.AlreadyImported {
					st.PackCount++
				}
			}
		}
	}
	st.ShouldShow = !s.MigrationPromptShown && st.PackCount > 0 && st.HasAccounts
	return st
}

// MigrateDismiss позначає, що вікно міграції вже показувалось (галочка «ми показали» у БД).
func (a *App) MigrateDismiss() error {
	s := a.cfg.GetSettings()
	if !s.MigrationPromptShown {
		s.MigrationPromptShown = true
		return a.cfg.UpdateSettings(s)
	}
	return nil
}

// MigrateImportRequest — вибір користувача у модалці: збірки одного лаунчера (вкладка), які треба перенести.
type MigrateImportRequest struct {
	Launcher string   `json:"launcher"`
	PackIDs  []string `json:"packIds"`
	// Folder — тека, вибрана гравцем вручну (збірки шукаються в ній, а не у стандартних місцях).
	Folder string `json:"folder,omitempty"`
}

// MigrateImportResult — підсумок імпорту вибраних збірок.
type MigrateImportResult struct {
	Imported []string          `json:"imported"`
	Failed   []string          `json:"failed"`
	Errors   map[string]string `json:"errors"`
}

// MigrateImport переносить вибрані збірки з іншого лаунчера.
func (a *App) MigrateImport(req MigrateImportRequest) (MigrateImportResult, error) {
	res := MigrateImportResult{Imported: []string{}, Failed: []string{}, Errors: map[string]string{}}
	if len(req.PackIDs) == 0 {
		return res, nil
	}
	scan := launchermigrate.Scan()
	if req.Folder != "" {
		launchermigrate.MergeFolder(&scan, req.Folder)
	}
	var src *launchermigrate.Launcher
	for i := range scan.Launchers {
		if string(scan.Launchers[i].Kind) == req.Launcher {
			src = &scan.Launchers[i]
			break
		}
	}
	if src == nil || !src.Found {
		return res, fmt.Errorf("лаунчер %s не знайдено", req.Launcher)
	}

	byID := map[string]launchermigrate.Pack{}
	for _, p := range src.Packs {
		byID[p.ID] = p
	}

	settings := a.cfg.GetSettings()
	for _, packID := range req.PackIDs {
		pack, ok := byID[packID]
		if !ok {
			res.Failed = append(res.Failed, packID)
			res.Errors[packID] = "збірку не знайдено при повторному скануванні"
			continue
		}
		newPack, err := launchermigrate.Import(pack, launchermigrate.ImportOptions{
			Store:       a.customPacks,
			InstanceDir: settings.InstanceDir,
			Suggest:     a.migrateSuggestStyle,
			OnProgress: func(p launchermigrate.ImportProgress) {
				p.Launcher = req.Launcher
				a.emit("migrate:progress", p)
			},
		})
		if err != nil {
			res.Failed = append(res.Failed, packID)
			res.Errors[packID] = err.Error()
			continue
		}
		a.applyMigratedConfig(newPack.ID, pack)
		a.buildsReg.SetInstalled(newPack.ID, builds.KindCustom, "")
		a.emit("builds:changed", newPack.ID)
		res.Imported = append(res.Imported, newPack.ID)
	}

	_ = a.MigrateDismiss()
	a.emit("migrate:done", res)
	return res, nil
}

// migrateSuggestStyle — призначення пресет-іконки+кольору збірці без PNG-іконки через Groq.
func (a *App) migrateSuggestStyle(name, mcVersion, loader string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	style := a.groqClient().SuggestPackStyle(ctx, name, mcVersion, loader)
	return style.Icon, style.Color
}

// applyMigratedConfig переносить налаштування збірки.
func (a *App) applyMigratedConfig(newPackID string, src launchermigrate.Pack) {
	cfg := a.cfg.GetInstanceConfig(newPackID)
	changed := false
	if src.MaxRAMMB > 0 {
		cfg.MaxRAMOverride = src.MaxRAMMB
		cfg.MinRAMOverride = src.MinRAMMB
		changed = true
	}
	if src.JvmArgs != "" {
		cfg.JavaArgsOverride = src.JvmArgs
		changed = true
	}
	if changed {
		_ = a.cfg.SaveInstanceConfig(cfg)
	}
}

// MigrateIconDataURL читає PNG-іконку збірки іншого лаунчера.
func (a *App) MigrateIconDataURL(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return a.wardrobe.TextureDataURL(path)
}

// GetDBHealth повертає стан здоров'я бази даних (відновлення з резервної копії / навмисне скидання).
func (a *App) GetDBHealth() store.DBHealth {
	if st := a.cfg.Store(); st != nil {
		return st.Health()
	}
	return store.DBHealth{}
}

// emitDBHealth шле подію db:health одразу після старту (ServiceStartup).
func (a *App) emitDBHealth() {
	h := a.GetDBHealth()
	if h.RestoredFromBackup || h.ErasedIntentionally {
		a.emit("db:health", h)
	}
}
