// migration.go — одноразова міграція даних зі старих JSON-файлів у shaurma.json.
package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/gallery"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/store"
)

// metaFilesMigrated — ключ прапорця «файлова міграція виконана» в app_meta.
const metaFilesMigrated = "files_migrated"

// runFilesMigration виконує одноразове перенесення даних зі старих JSON-файлів у shaurma.json.
func (a *App) runFilesMigration() {
}

// migrateBuildsRegistry переносить builds.json → builds_registry.
func (a *App) migrateBuildsRegistry(st *store.Store) {
	path := filepath.Join(a.cfg.Dir(), "builds.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var list []struct {
		ID               string `json:"id"`
		Kind             string `json:"kind"`
		InstalledVersion string `json:"installedVersion"`
		InstalledAt      string `json:"installedAt"`
	}
	if json.Unmarshal(data, &list) != nil {
		log.Printf("migration: builds.json не розпізнано, файл видаляється без імпорту")
		_ = os.Remove(path)
		return
	}
	rows := make([]store.RegistryEntry, 0, len(list))
	for _, e := range list {
		at := time.Now().Unix()
		if t, err := time.Parse(time.RFC3339, e.InstalledAt); err == nil {
			at = t.Unix()
		}
		rows = append(rows, store.RegistryEntry{
			ID:               e.ID,
			Kind:             e.Kind,
			InstalledVersion: e.InstalledVersion,
			InstalledAt:      at,
		})
	}
	if len(rows) > 0 {
		if err := st.SaveBuildsRegistry(rows); err != nil {
			log.Printf("migration: builds.json → БД: %v", err)
			return
		}
	}
	_ = os.Remove(path)
	log.Printf("migration: builds.json імпортовано (%d збірок), файл видалено", len(rows))
}

// migrateCustomPacks нічого не переносить: збірки живуть у custom-packs.json.
func (a *App) migrateCustomPacks(st *store.Store) {}

// migrateShaurmaPacksToSubdir переносить Shaurma-збірки з installations/<id>/ в installations/shaurma_packs/<id>/.
func (a *App) migrateShaurmaPacksToSubdir() {
	if a.buildsReg == nil {
		return
	}
	instDir := a.cfg.InstancesDir()
	shaurmaDir := a.cfg.ShaurmaPacksDir()
	if err := os.MkdirAll(shaurmaDir, 0755); err != nil {
		return
	}
	moved := 0
	for _, id := range a.buildsReg.AllIDs() {
		entry, ok := a.buildsReg.Get(id)
		if !ok || entry.Kind != "shaurma" {
			continue
		}
		src := filepath.Join(instDir, id)
		dst := filepath.Join(shaurmaDir, id)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			log.Printf("migration: не вдалося перенести shaurma збірку %s: %v", entry.ID, err)
			continue
		}
		moved++
	}
	if moved > 0 {
		log.Printf("migration: перенесено %d Shaurma-збірок у shaurma_packs/", moved)
	}
}

// migrateGalleryMeta переносить gallery-meta.json → instance.json кожної збірки.
func (a *App) migrateGalleryMeta(_ *store.Store) {
	path := filepath.Join(a.cfg.ConfigDir(), "gallery-meta.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var list []struct {
		Key struct {
			PackID   string `json:"packId"`
			FileName string `json:"fileName"`
		} `json:"key"`
		Meta gallery.Meta `json:"meta"`
	}
	if json.Unmarshal(data, &list) != nil {
		_ = os.Remove(path)
		return
	}
	imported := 0
	for _, e := range list {
		if e.Key.PackID == "" || e.Key.FileName == "" {
			continue
		}
		if err := a.gallery.Set(e.Key.PackID, e.Key.FileName, e.Meta); err == nil {
			imported++
		}
	}
	_ = os.Remove(path)
	log.Printf("migration: gallery-meta.json імпортовано в instance.json (%d записів), файл видалено", imported)
}

// migrateShortcuts переносить shortcuts.json → shaurma.json (поле shortcuts).
func (a *App) migrateShortcuts(st *store.Store) {
	path := a.shortcutsFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var reg map[string]string
	if json.Unmarshal(data, &reg) != nil || reg == nil {
		_ = os.Remove(path)
		return
	}
	if len(reg) > 0 {
		if err := st.SaveShortcuts(reg); err != nil {
			log.Printf("migration: shortcuts.json → shaurma.json: %v", err)
			return
		}
	}
	_ = os.Remove(path)
	log.Printf("migration: shortcuts.json імпортовано (%d ярликів), файл видалено", len(reg))
}

// migrateBrowserAICache переносить browser-ai/ (translations + reviews) у поле browser_ai_cache.
func (a *App) migrateBrowserAICache(st *store.Store) {
	root := a.browserAIDir()
	dirs := []struct {
		sub  string
		kind string
	}{
		{"translations", aiCacheKindTranslation},
		{"reviews", aiCacheKindReview},
	}
	total := 0
	for _, d := range dirs {
		dir := filepath.Join(root, d.sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			key := strings.TrimSuffix(e.Name(), ".json")
			if err := st.SaveAICache(d.kind, key, string(data)); err == nil {
				total++
			}
		}
	}
	if total > 0 {
		log.Printf("migration: browser-ai імпортовано (%d записів) у shaurma.json", total)
	}
	_ = safedel.RemoveAll(root)
}

// migrateInstallState нічого не переносить: стан встановлення живе у файлах збірок.
func (a *App) migrateInstallState(st *store.Store) {
}

// migrateWardrobePresets переносить skins/presets.json → wardrobe_presets.
func (a *App) migrateWardrobePresets(st *store.Store) {
	skinsDir := filepath.Join(a.cfg.Dir(), "skins")
	path := filepath.Join(skinsDir, "presets.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc struct {
		Version   int                           `json:"version"`
		ByAccount map[string][]model.SkinPreset `json:"byAccount"`
		Legacy    []model.SkinPreset            `json:"legacy,omitempty"`
	}
	if json.Unmarshal(data, &doc) != nil || doc.ByAccount == nil {
		var list []model.SkinPreset
		if json.Unmarshal(data, &list) == nil && list != nil {
			doc = struct {
				Version   int                           `json:"version"`
				ByAccount map[string][]model.SkinPreset `json:"byAccount"`
				Legacy    []model.SkinPreset            `json:"legacy,omitempty"`
			}{Version: 2, Legacy: list}
		} else {
			_ = os.Remove(path)
			return
		}
	}
	accounts := doc.ByAccount
	if len(accounts) == 0 && len(doc.Legacy) > 0 {
		accounts = map[string][]model.SkinPreset{"_legacy": doc.Legacy}
	}
	imported := 0
	for accountID, presets := range accounts {
		sub := struct {
			Version   int                           `json:"version"`
			ByAccount map[string][]model.SkinPreset `json:"byAccount"`
			Legacy    []model.SkinPreset            `json:"legacy,omitempty"`
		}{Version: 2, ByAccount: map[string][]model.SkinPreset{accountID: presets}}
		blob, err := json.Marshal(sub)
		if err != nil {
			continue
		}
		if err := st.SaveWardrobePresets(accountID, string(blob)); err == nil {
			imported++
		}
	}
	_ = os.Remove(path)
	log.Printf("migration: presets.json імпортовано (%d акаунтів), файл видалено", imported)
}

// cleanupLegacyGarbage прибирає з теки даних файли, які лаунчер не використовує.
func (a *App) cleanupLegacyGarbage() {
	base := a.cfg.Dir()
	cacheDir := a.cfg.CacheDir()

	if tmpRoot := filepath.Join(os.TempDir(), "shaurma-forge"); pathExists(tmpRoot) {
		_ = safedel.RemoveAll(tmpRoot)
		log.Printf("migration: видалено легасі кеш Forge з системного temp %s", tmpRoot)
	}

	for _, name := range []string{"download-state", ".locks", "logs"} {
		dir := filepath.Join(base, name)
		if _, err := os.Stat(dir); err == nil {
			_ = safedel.RemoveAll(dir)
			log.Printf("migration: видалено легасі теку %s", dir)
		}
	}

	if p := filepath.Join(base, "mods-state.json"); fileExists(p) {
		_ = os.Remove(p)
		log.Printf("migration: видалено легасі файл %s", p)
	}

	a.moveDirContents(filepath.Join(base, "avatars"), filepath.Join(cacheDir, "avatars"))

	if _, err := os.Stat(a.windowStatePath()); err != nil {
		oldWin := filepath.Join(base, "window-state.json")
		if _, err := os.Stat(oldWin); err == nil {
			if os.MkdirAll(filepath.Dir(a.windowStatePath()), 0755) == nil {
				_ = os.Rename(oldWin, a.windowStatePath())
				log.Printf("migration: window-state.json перенесено у теку програми")
			}
		}
	} else {
		_ = os.Remove(filepath.Join(base, "window-state.json"))
	}
}

// moveDirContents переміщує вміст тек-джерела в тек-призначення.
func (a *App) moveDirContents(src, dst string) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	moved := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		from := filepath.Join(src, e.Name())
		to := filepath.Join(dst, e.Name())
		if fileExists(to) {
			continue
		}
		if err := os.MkdirAll(dst, 0755); err != nil {
			continue
		}
		if os.Rename(from, to) == nil {
			moved++
		}
	}
	if moved > 0 {
		log.Printf("migration: %s → %s (%d файлів)", src, dst, moved)
	}
	_ = safedel.RemoveAll(src)
}

// samePath — чи два шляхи вказують на одне й те саме місце.
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func moveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	if err := copyFileBytes(from, to); err != nil {
		return err
	}
	_ = os.Remove(from)
	return nil
}

// copyFileBytes копіює вміст файлу (фолбек для rename, що не вдався).
func copyFileBytes(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(to)
		return err
	}
	return out.Close()
}

// moveTree рекурсивно переносить src (файл або теку) у dst.
func moveTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	var firstErr error
	for _, e := range entries {
		from := filepath.Join(src, e.Name())
		to := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := moveTree(from, to); err != nil && firstErr == nil {
				firstErr = err
			}
			continue
		}
		if fileExists(to) {
			continue
		}
		if err := moveFile(from, to); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if rest, _ := os.ReadDir(src); len(rest) == 0 {
		_ = safedel.RemoveAll(src)
	}
	return firstErr
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ensureNoLegacyFiles — контрольна перевірка після міграції: старі файли не повинні існувати (видалені вище).
func (a *App) ensureNoLegacyFiles() []string {
	var left []string
	for _, p := range []string{
		filepath.Join(a.cfg.Dir(), "builds.json"),
		filepath.Join(a.cfg.ConfigDir(), "custom-packs.json"),
		filepath.Join(a.cfg.ConfigDir(), "gallery-meta.json"),
		a.shortcutsFile(),
	} {
		if fileExists(p) {
			left = append(left, p)
		}
	}
	return left
}
