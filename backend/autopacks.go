package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/imagemime"
	"time"

	"shaurma-launcher-backend/internal/autopacks"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
)

// autoPacksView — рядок розділу налаштувань «Автозбірки».
type autoPacksView struct {
	Kind          string `json:"kind"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	Created       bool   `json:"created"`
	MCVersion     string `json:"mcVersion,omitempty"`
	Loader        string `json:"loader,omitempty"`
	IconURL       string `json:"iconUrl,omitempty"`
	Icon          string `json:"icon,omitempty"`
	Color         string `json:"color,omitempty"`
	TargetVersion string `json:"targetVersion,omitempty"`
	HasNewVersion bool   `json:"hasNewVersion"`
}

const autoCheckStartupAttempts = 3

// isAutoPackID каже, якій автозбірці належить ID.
func (a *App) isAutoPackID(packID string) (autopacks.Kind, bool) {
	return a.autoPackStore().KindOf(packID)
}

// EnsureAutoVersionPacks створює автозбірки, яких ще немає.
func (a *App) EnsureAutoVersionPacks(vanillaIconDataURL, snapshotIconDataURL string, force bool) ([]autoPacksView, error) {
	var changed []string
	err := a.autoPackStore().Update(func(d *autopacks.File) error {
		if d.CreatedOnce && !force {
			return errSkip
		}
		if len(a.customPacks.List()) == 0 {
			return fmt.Errorf("авто-збірки створюються після першої збірки користувача")
		}
		release, snapshot, err := autopacks.LatestVersions()
		if err != nil {
			return fmt.Errorf("не вдалось отримати актуальні версії Minecraft: %w", err)
		}
		d.CreatedOnce = true
		icons := map[autopacks.Kind]string{autopacks.Release: vanillaIconDataURL, autopacks.Snapshot: snapshotIconDataURL}
		for _, kind := range autopacks.Kinds {
			rec := d.Record(kind)
			target := autopacks.TargetFor(kind, release, snapshot)
			if rec.ID != "" || target == "" {
				continue
			}
			newRec, err := a.createAutoPack(kind, target, icons[kind])
			if err != nil {
				return err
			}
			*rec = newRec
		}
		for _, kind := range autopacks.Kinds {
			if id := d.Record(kind).ID; id != "" {
				changed = append(changed, id)
			}
		}
		return nil
	})
	if err != nil && err != errSkip {
		return nil, err
	}
	for _, id := range changed {
		a.emit("builds:changed", id)
	}
	return a.autoPackViews(), nil
}

// createAutoPack створює ванільну збірку для заданого виду й версії.
func (a *App) createAutoPack(kind autopacks.Kind, mcVersion, iconDataURL string) (autopacks.Record, error) {
	rec := autopacks.Record{Name: kind.DefaultName(), Enabled: true, Target: mcVersion}
	if a.customPacks == nil {
		return rec, fmt.Errorf("сховище збірок не ініціалізовано")
	}
	pack, err := custompack.Create(a.customPacks, a.cfg.InstancesDir(), custompack.CreateParams{
		Name:      rec.Name,
		MCVersion: mcVersion,
		Loader:    custompack.LoaderVanilla,
	})
	if err != nil {
		return rec, err
	}
	if _, icon, ok := imagemime.ParseDataURL(iconDataURL); ok {
		iconAbs := filepath.Join(a.packDir(pack.ID, string(builds.KindCustom)), "icon.png")
		if os.WriteFile(iconAbs, icon, 0o644) == nil {
			_, _, _ = a.customPacks.Update(pack.ID, func(cp *custompack.Pack) error {
				cp.IconPath = "icon.png"
				return nil
			})
		}
	}
	rec.ID = pack.ID
	a.buildsReg.SetInstalled(pack.ID, builds.KindCustom, mcVersion)
	return rec, nil
}

func (a *App) autoPackViews() []autoPacksView {
	views := make([]autoPacksView, 0, len(autopacks.Kinds))
	for _, kind := range autopacks.Kinds {
		views = append(views, a.autoPackView(kind, a.autoPackStore().Get(kind)))
	}
	return views
}

func (a *App) autoPackView(kind autopacks.Kind, rec autopacks.Record) autoPacksView {
	v := autoPacksView{Kind: string(kind), ID: rec.ID, Name: rec.Name, Enabled: rec.Enabled,
		TargetVersion: rec.Target, Created: rec.ID != ""}
	if v.Name == "" {
		v.Name = kind.DefaultName()
	}
	if rec.ID == "" {
		return v
	}
	if cp, ok := a.customPacks.Get(rec.ID); ok {
		v.MCVersion = cp.MCVersion
		v.Loader = string(cp.Loader)
		v.Icon = cp.Icon
		v.Color = cp.Color
		if cp.IconPath != "" {
			v.IconURL = a.packAssetURL(cp, cp.IconPath)
		}
	}
	v.HasNewVersion = rec.Target != "" && v.MCVersion != "" && rec.Target != v.MCVersion
	return v
}

// GetAutoPacks повертає обидві автозбірки для налаштувань.
func (a *App) GetAutoPacks() []autoPacksView {
	a.maybeCheckAutoVersions()
	return a.autoPackViews()
}

// SetAutoPackEnabled вмикає чи вимикає автозбірку; при першому ввімкненні створює її.
func (a *App) SetAutoPackEnabled(kind string, enabled bool, iconDataURL string) error {
	apk := autopacks.Kind(kind)
	if !apk.Valid() {
		return fmt.Errorf("невідомий тип авто-збірки: %s", kind)
	}
	var id string
	err := a.autoPackStore().Update(func(d *autopacks.File) error {
		rec := d.Record(apk)
		if enabled && rec.ID == "" {
			release, snapshot, err := autopacks.LatestVersions()
			if err != nil {
				return fmt.Errorf("не вдалось отримати актуальні версії Minecraft: %w", err)
			}
			target := autopacks.TargetFor(apk, release, snapshot)
			if target == "" {
				return fmt.Errorf("зараз немає тижневого снапшота Minecraft")
			}
			created, err := a.createAutoPack(apk, target, iconDataURL)
			if err != nil {
				return err
			}
			rec.ID, rec.Name, rec.Target = created.ID, created.Name, created.Target
		}
		if rec.ID == "" {
			return fmt.Errorf("авто-збірку ще не створено")
		}
		rec.Enabled = enabled
		id = rec.ID
		return nil
	})
	if err != nil {
		return err
	}
	a.emit("builds:changed", id)
	return nil
}

// RefreshAutoPackFiles встановлює компоненти поточної версії автозбірки.
func (a *App) RefreshAutoPackFiles(packID string) error {
	kind, ok := a.isAutoPackID(packID)
	if !ok {
		return fmt.Errorf("збірка %s не є авто-збіркою", packID)
	}
	if !a.autoPackStore().Enabled(kind) {
		return fmt.Errorf("авто-збірку вимкнено в налаштуваннях")
	}
	cp, ok := a.customPacks.Get(packID)
	if !ok {
		return fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if err := a.errPackRunning(packID); err != nil {
		return err
	}
	if !a.autoPackStore().BeginRefresh(packID) {
		return fmt.Errorf("оновлення авто-збірки вже йде")
	}
	go func() {
		defer crashguard.Recover("RefreshAutoPackFiles")
		defer a.autoPackStore().EndRefresh(packID)
		installedVersion := cp.MCVersion
		a.prepareCustomPackComponents(cp, func() {
			a.buildsReg.SetInstalled(packID, builds.KindCustom, installedVersion)
			a.emit("builds:changed", packID)
		})
	}()
	return nil
}

// maybeCheckAutoVersions запускає фонову перевірку версій, коли настав час.
func (a *App) maybeCheckAutoVersions() {
	if !a.autoPackStore().CheckDue() {
		return
	}
	go func() {
		defer crashguard.Recover("checkAutoVersionPacks")
		a.checkAutoVersionPacks()
	}()
}

// ensureAutoVersionsAtStartup перевіряє нові версії Minecraft і повторює спробу, поки Mojang недоступний.
func (a *App) ensureAutoVersionsAtStartup() {
	go func() {
		defer crashguard.Recover("ensureAutoVersionsAtStartup")
		for attempt := 0; attempt < autoCheckStartupAttempts; attempt++ {
			if attempt > 0 {
				time.Sleep(autopacks.RetryDelay)
			}
			if !a.autoPackStore().CheckDue() {
				return
			}
			if a.checkAutoVersionPacks() {
				return
			}
		}
	}()
}

// ensureAutoVersionSync перед запуском переводить автозбірку на найновішу версію.
func (a *App) ensureAutoVersionSync(packID string) {
	kind, ok := a.isAutoPackID(packID)
	if !ok || !a.autoPackStore().Enabled(kind) {
		return
	}
	release, snapshot, err := autopacks.LatestVersions()
	if err != nil {
		return
	}
	target := autopacks.TargetFor(kind, release, snapshot)
	if target == "" {
		return
	}
	changed := false
	_ = a.autoPackStore().Update(func(d *autopacks.File) error {
		rec := d.Record(kind)
		if rec.ID != packID || !rec.Enabled {
			return errSkip
		}
		var err error
		changed, err = a.setAutoPackVersion(packID, target)
		if err != nil {
			return err
		}
		rec.Target = target
		return nil
	})
	if changed {
		a.emit("builds:changed", packID)
	}
}

// errSkip — вийти без збереження файлу автозбірок.
var errSkip = errors.New("skip")

// setAutoPackVersion задає версію Minecraft збірки й каже, чи вона змінилася.
func (a *App) setAutoPackVersion(packID, version string) (bool, error) {
	cp, ok := a.customPacks.Get(packID)
	if !ok {
		return false, errSkip
	}
	if cp.MCVersion == version {
		return false, nil
	}
	_, _, err := a.customPacks.Update(packID, func(cp *custompack.Pack) error {
		cp.MCVersion = version
		return nil
	})
	return err == nil, err
}

// checkAutoVersionPacks переводить увімкнені автозбірки на найновіші версії; повертає false, якщо Mojang недоступний.
func (a *App) checkAutoVersionPacks() bool {
	var changedIDs []string
	reached := true
	_ = a.autoPackStore().Update(func(d *autopacks.File) error {
		if !d.CreatedOnce {
			return errSkip
		}
		release, snapshot, err := autopacks.LatestVersions()
		if err != nil {
			reached = false
			return err
		}
		defer a.autoPackStore().MarkChecked()
		for _, kind := range autopacks.Kinds {
			rec := d.Record(kind)
			target := autopacks.TargetFor(kind, release, snapshot)
			if rec.ID == "" || !rec.Enabled || target == "" {
				continue
			}
			if _, ok := a.customPacks.Get(rec.ID); !ok {
				continue
			}
			rec.Target = target
			if changed, err := a.setAutoPackVersion(rec.ID, target); err == nil && changed {
				changedIDs = append(changedIDs, rec.ID)
			}
		}
		return nil
	})
	for _, id := range changedIDs {
		a.emit("builds:changed", id)
	}
	return reached
}

// autoFileTarget повертає версію, якій мають відповідати файли автозбірки, або "" для звичайних збірок.
func (a *App) autoFileTarget(cp custompack.Pack) string {
	kind, ok := a.isAutoPackID(cp.ID)
	if !ok || !a.autoPackStore().Enabled(kind) {
		return ""
	}
	return cp.MCVersion
}

// autoPacksDisabledSet повертає ID автозбірок, вимкнених у налаштуваннях.
func (a *App) autoPacksDisabledSet() map[string]bool {
	return a.autoPackStore().DisabledIDs()
}

// forgetAutoPackID прибирає запис збірки, яку гравець видалив.
func (a *App) forgetAutoPackID(packID string) {
	a.autoPackStore().Forget(packID)
}
