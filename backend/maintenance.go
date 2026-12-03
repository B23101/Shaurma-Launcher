// maintenance.go — бот-прибиральник (garbage collector) лаунчера.
package main

import (
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/store"
)

// AI-кеш: переклади і відгуки живуть 3 дні (користувач: «ШІ у базу даних з очищенням, якщо воно більше 3 днів»).
const aiCacheTTL = 3 * 24 * time.Hour

// maintenanceInt — період між проходами прибиральника.
const maintenanceInt = 1 * time.Hour

// textureCacheTTL — «свіжість» закешованих текстур голів/скінів.
const textureCacheTTL = 30 * 24 * time.Hour

// startMaintenance запускає фоновий цикл прибиральника.
func (a *App) startMaintenance() {
	go func() {
		defer crashguard.Recover("startMaintenance")
		a.runMaintenance()
		ticker := time.NewTicker(maintenanceInt)
		defer ticker.Stop()
		for range ticker.C {
			a.runMaintenance()
		}
	}()
}

// runMaintenance виконує один прохід прибирання.
func (a *App) runMaintenance() {
	a.cleanupInstallDirGarbage()
	st := a.cfg.Store()
	if st == nil {
		return
	}
	a.cleanupAICache(st)
	a.cleanupInstallState(st)
	a.cleanupExportSettings(st)
	a.cleanupDuplicateSettings(st)
	a.cleanupShortcutIcons()
	a.cleanupCacheTextures()
	a.cleanupGalleryOrphans(st)
	a.cleanupExpiredTempMods()
}

// installDirGarbageTTL — вік, після якого службові файли апдейтера в теці встановлення вважаються сміттям.
const installDirGarbageTTL = 7 * 24 * time.Hour

// cleanupInstallDirGarbage прибирає з теки встановлення.
func (a *App) cleanupInstallDirGarbage() {
	dir := a.cfg.ConfigDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-installDirGarbageTTL)
	removed := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		isGarbage := strings.HasSuffix(name, ".previous") ||
			strings.HasSuffix(name, ".part") ||
			strings.HasSuffix(name, ".new") ||
			strings.HasSuffix(name, "~")
		if !isGarbage {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if os.Remove(filepath.Join(dir, name)) == nil {
				removed++
			}
		}
	}
	if removed > 0 {
		log.Printf("maintenance: видалено %d службових файлів апдейтера з %s", removed, dir)
	}
}

// cleanupAICache видаляє ШІ-переклади/відгуки старші за TTL.
func (a *App) cleanupAICache(st *store.Store) {
	for _, kind := range []string{aiCacheKindTranslation, aiCacheKindReview} {
		n, err := st.DeleteAICacheKindOlderThan(kind, aiCacheTTL)
		if err != nil {
			log.Printf("maintenance: очищення ШІ-кешу (%s): %v", kind, err)
			continue
		}
		if n > 0 {
			log.Printf("maintenance: видалено %d застарілих ШІ-%s з кешу", n, kind)
		}
	}
}

// cleanupInstallState прибирає стан встановлення збірок.
func (a *App) cleanupInstallState(st *store.Store) {
	syncStore := a.syncStateStore()
	removed := syncStore.CleanupOrphaned(func() map[string]bool {
		active := make(map[string]bool)
		for _, id := range a.buildsReg.AllIDs() {
			active[id] = true
		}
		return active
	})
	if removed > 0 {
		log.Printf("maintenance: прибрано %d install_state видалених збірок", removed)
	}
}

// cleanupExportSettings прибирає export_settings для видалених збірок.
func (a *App) cleanupExportSettings(st *store.Store) {
	keys, err := st.LoadAllExportSettingsKeys()
	if err != nil {
		log.Printf("maintenance: export_settings keys: %v", err)
		return
	}
	removed := 0
	for _, packID := range keys {
		if _, ok := a.buildsReg.Get(packID); !ok {
			if err := st.DeleteExportSettings(packID); err == nil {
				removed++
			}
		}
	}
	if removed > 0 {
		log.Printf("maintenance: прибрано %d export_settings видалених збірок", removed)
	}
}

func (a *App) cleanupDuplicateSettings(st *store.Store) {
	keys, err := st.LoadAllDuplicateSettingsKeys()
	if err != nil {
		log.Printf("maintenance: duplicate_settings keys: %v", err)
		return
	}
	removed := 0
	for _, packID := range keys {
		if _, ok := a.buildsReg.Get(packID); !ok {
			if err := st.DeleteDuplicateSettings(packID); err == nil {
				removed++
			}
		}
	}
	if removed > 0 {
		log.Printf("maintenance: прибрано %d duplicate_settings видалених збірок", removed)
	}
}

// cleanupShortcutIcons — обслуговування ярликів.
func (a *App) cleanupShortcutIcons() {
	if n := a.repairShortcuts(); n > 0 {
		log.Printf("maintenance: відновлено ярликів: %d", n)
	}
}

// cleanupCacheTextures видаляє з cache/avatars файли.
func (a *App) cleanupCacheTextures() {
	cutoff := time.Now().Add(-textureCacheTTL)
	for _, dir := range []string{
		filepath.Join(a.cfg.CacheDir(), "avatars"),
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		removed := 0
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if info.ModTime().Before(cutoff) {
				if os.Remove(filepath.Join(dir, e.Name())) == nil {
					removed++
				}
			}
		}
		if removed > 0 {
			log.Printf("maintenance: видалено %d застарілих файлів з %s", removed, dir)
		}
	}
}

// cleanupGalleryOrphans прибирає метадані галереї для скріншотів.
func (a *App) cleanupGalleryOrphans(_ *store.Store) {
	if a.customPacks == nil {
		return
	}
	removed := 0
	for _, cp := range a.customPacks.List() {
		gallery := a.gallery.GetAll(cp.ID)
		if len(gallery) == 0 {
			continue
		}
		screensDir := filepath.Join(a.gameDir(cp.ID), "screenshots")
		for fileName := range gallery {
			if _, err := os.Stat(filepath.Join(screensDir, fileName)); err != nil {
				_ = a.gallery.Delete(cp.ID, fileName)
				removed++
			}
		}
	}
	if removed > 0 {
		log.Printf("maintenance: прибрано %d записів галереї без файлів скріншотів", removed)
	}
}

// cleanupExpiredTempMods обробляє тимчасові моди («становлення на строк»), чий строк уже настав.
func (a *App) cleanupExpiredTempMods() {
	if a.customPacks == nil {
		return
	}
	byPack := a.customPacks.AllPacksWithTempMods()
	now := time.Now()
	totalProcessed := 0

	for packID, entries := range byPack {
		modsDir := a.instanceModsDir(packID)
		var expiredParents []string

		for fileName, e := range entries {
			if now.Before(e.ExpiresAt) {
				continue
			}
			if a.applyExpiredTempMod(packID, modsDir, fileName, e) {
				totalProcessed++
				if !e.AddedByDependency {
					expiredParents = append(expiredParents, fileName)
				}
			}
		}

		if len(expiredParents) > 0 {
			a.cleanupOrphanedTempDeps(packID, modsDir, expiredParents)
			a.invalidateModUpdateCache(packID)
			a.InvalidateBrowserInstalledCache(packID)
			a.emit("mods:changed", packID)
		}
	}

	if totalProcessed > 0 {
		log.Printf("maintenance: оброблено %d прострочених тимчасових модів", totalProcessed)
	}
}

// applyExpiredTempMod застосовує дію.
func (a *App) applyExpiredTempMod(packID, modsDir, fileName string, e custompack.TempModEntry) bool {
	var err error
	switch e.Action {
	case "delete":
		err = a.modMgr.DeleteMod(modsDir, fileName)
	default:
		err = a.modMgr.DisableMod(modsDir, fileName)
	}
	if err != nil && !os.IsNotExist(err) {
		log.Printf("maintenance: тимчасовий мод %s (%s, збірка %s): %v", fileName, e.Action, packID, err)
	}
	if rmErr := a.customPacks.RemoveTempMod(packID, fileName); rmErr != nil {
		log.Printf("maintenance: зняття мітки тимчасового мода %s (збірка %s): %v", fileName, packID, rmErr)
	}
	return true
}

// cleanupOrphanedTempDeps перевіряє залежності.
func (a *App) cleanupOrphanedTempDeps(packID, modsDir string, expiredParents []string) {
	remaining := a.customPacks.GetTempMods(packID)
	if len(remaining) == 0 {
		return
	}
	expiredSet := map[string]bool{}
	for _, p := range expiredParents {
		expiredSet[p] = true
	}

	all, err := a.modMgr.ScanModsFull(modsDir)
	if err != nil {
		return
	}
	stillNeeded := map[string]bool{}
	for _, m := range all {
		for _, dep := range m.DependsOn {
			stillNeeded[dep] = true
		}
	}

	for fileName, e := range remaining {
		if !e.AddedByDependency || !expiredSet[e.RequiredBy] {
			continue
		}
		var modID string
		var provides []string
		for _, m := range all {
			if m.FileName == fileName {
				modID = m.ID
				provides = m.Provides
				break
			}
		}
		needed := stillNeeded[modID]
		for _, p := range provides {
			if stillNeeded[p] {
				needed = true
			}
		}
		if needed {
			continue
		}
		if a.applyExpiredTempMod(packID, modsDir, fileName, e) {
			log.Printf("maintenance: прибрано осиротілу залежність %s (збірка %s)", fileName, packID)
		}
	}
}
