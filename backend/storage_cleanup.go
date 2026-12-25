package main

import (
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/packdir"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/sysinfo"
	"sort"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/storage"
)

type (
	StorageVersionEntry  = storage.VersionEntry
	StorageVersionsInfo  = storage.VersionsInfo
	StorageLibrariesInfo = storage.LibrariesInfo
	StorageAssetsInfo    = storage.AssetsInfo
)

// StorageSuggestion — встановлена збірка, яку пропонують видалити, щоб звільнити місце.
type StorageSuggestion struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IconURL     string `json:"iconUrl"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	Bytes       int64  `json:"bytes"`
	PlaySeconds int64  `json:"playSeconds"`
	Recommended bool   `json:"recommended"`
}

func cachedDirSize(dir string) int64 { return storage.CachedDirSize(dir) }

func invalidateStorageSizes() { storage.InvalidateSizes() }

func loadVersionJSON(baseDir, id string) (*minecraft.VersionJSON, error) {
	return storage.LoadVersionJSON(baseDir, id)
}

// storageScanner описує спільні теки Minecraft і версії, потрібні встановленим збіркам.
func (a *App) storageScanner() *storage.Scanner {
	var used []storage.Build
	for _, v := range a.GetBuilds() {
		if !v.Installed {
			continue
		}
		loader := strings.ToLower(v.Build.Loader)
		if loader == "" {
			loader = "vanilla"
		}
		used = append(used, storage.Build{MC: strings.TrimSpace(v.Build.MCVersion), Loader: loader, LV: v.Build.LoaderVersion})
	}
	return &storage.Scanner{Root: a.cfg.Dir(), Builds: used}
}

// AnalyzeStorageVersions показує теки версій і позначає ті, що не потрібні жодній збірці.
func (a *App) AnalyzeStorageVersions() StorageVersionsInfo {
	info := a.storageScanner().AnalyzeVersions()
	info.AutoDelete = a.cfg.GetSettings().CleanupAfterPackDelete
	return info
}

// CleanupUnusedVersions видаляє вказані невикористані теки версій.
func (a *App) CleanupUnusedVersions(ids []string) error {
	return a.storageScanner().RemoveVersions(ids)
}

// cleanupVersionsAfterPackDelete видаляє всі невикористані теки версій і повертає їхні ID.
func (a *App) cleanupVersionsAfterPackDelete() []string {
	return a.storageScanner().RemoveUnusedVersions()
}

// AnalyzeOrphanLibraries рахує файли бібліотек, які не потрібні жодній встановленій збірці.
func (a *App) AnalyzeOrphanLibraries() StorageLibrariesInfo {
	return a.storageScanner().AnalyzeOrphanLibraries()
}

// CleanupOrphanLibraries видаляє файли бібліотек, не потрібні жодній встановленій збірці.
func (a *App) CleanupOrphanLibraries() StorageLibrariesInfo {
	return a.storageScanner().CleanupOrphanLibraries()
}

// AnalyzeOrphanAssets рахує об'єкти асетів, яких не згадує жоден потрібний asset index.
func (a *App) AnalyzeOrphanAssets() StorageAssetsInfo {
	return a.storageScanner().AnalyzeOrphanAssets()
}

// CleanupOrphanAssets видаляє об'єкти асетів, яких не згадує жоден потрібний asset index.
func (a *App) CleanupOrphanAssets() StorageAssetsInfo {
	return a.storageScanner().CleanupOrphanAssets()
}

// GetStorageSuggestions повертає встановлені збірки з розміром і часом гри; першими — ті, що варто видалити.
func (a *App) GetStorageSuggestions() []StorageSuggestion {
	playtime := a.cfg.GetPlaytime()
	out := []StorageSuggestion{}
	for _, v := range a.GetBuilds() {
		if !v.Installed {
			continue
		}
		bytes := packSize(a.packDir(v.Build.ID, string(v.Build.Kind)))
		secs := playtime[v.Build.ID]
		out = append(out, StorageSuggestion{
			ID:          v.Build.ID,
			Name:        v.Build.Name,
			IconURL:     v.Build.IconURL,
			Icon:        v.Build.Icon,
			Color:       v.Build.Color,
			Bytes:       bytes,
			PlaySeconds: secs,
			Recommended: bytes >= 300*1024*1024 && secs <= 30*60,
		})
	}
	sortStorageSuggestions(out)
	return out
}

func sortStorageSuggestions(list []StorageSuggestion) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Recommended != list[j].Recommended {
			return list[i].Recommended
		}
		return list[i].Bytes > list[j].Bytes
	})
}

// GetStorageUsage підраховує зайняте місце по теках лаунчера для вкладки «Пам'ять і кеш».
func (a *App) GetStorageUsage() model.StorageInfo {
	dirs := []struct {
		name string
		path string
	}{
		{"installations", a.cfg.InstancesDir()},
		{"java", a.cfg.JavaDir()},
		{"minecraft", filepath.Join(a.cfg.Dir(), "minecraft")},
		{"cache", a.cfg.CacheDir()},
		{"logs", a.cfg.LogsDir()},
		{"avatars", filepath.Join(a.cfg.CacheDir(), "avatars")},
	}
	info := model.StorageInfo{Entries: []model.StorageEntry{}}
	sizes := make([]int64, len(dirs))
	var wg sync.WaitGroup
	for i, d := range dirs {
		wg.Add(1)
		go func(idx int, name, path string) {
			defer crashguard.Recover("GetStorageUsage")
			defer wg.Done()
			sizes[idx] = cachedDirSize(path)
			a.emit("storage:usage-scan", map[string]any{"done": idx, "total": len(dirs), "label": name})
		}(i, d.name, d.path)
	}
	wg.Wait()
	for i, d := range dirs {
		info.Entries = append(info.Entries, model.StorageEntry{Name: d.name, Path: d.path, Bytes: sizes[i]})
		info.TotalBytes += sizes[i]
	}
	si := sysinfo.Collect(a.cfg.Dir())
	info.FreeDiskMB = si.FreeDiskMB
	return info
}

// packSize — розмір збірки без її варіантів: вони рахуються окремо.
func packSize(dir string) int64 {
	return max(0, cachedDirSize(dir)-cachedDirSize(filepath.Join(dir, packdir.VariantsDir)))
}

// GetStoragePacks повертає розмір теки кожної встановленої збірки.
func (a *App) GetStoragePacks() []model.StoragePackEntry {
	type inst struct {
		id      string
		name    string
		iconURL string
		icon    string
		color   string
	}
	var list []inst
	for _, v := range a.GetBuilds() {
		if v.Installed {
			list = append(list, inst{id: v.Build.ID, name: v.Build.Name, iconURL: v.Build.IconURL, icon: v.Build.Icon, color: v.Build.Color})
		}
	}
	out := []model.StoragePackEntry{}
	sizes := make([]int64, len(list))
	var wg sync.WaitGroup
	for i, s := range list {
		dir := a.packDir(s.id, "")
		wg.Add(1)
		go func(idx int, s inst, dir string) {
			defer crashguard.Recover("GetStoragePacks")
			defer wg.Done()
			sizes[idx] = packSize(dir)
			a.emit("storage:packs-scan", map[string]any{"done": idx, "total": len(list), "label": s.name})
		}(i, s, dir)
	}
	wg.Wait()
	for i, s := range list {
		out = append(out, model.StoragePackEntry{
			ID:      s.id,
			Name:    s.name,
			Bytes:   sizes[i],
			IconURL: s.iconURL,
			Icon:    s.icon,
			Color:   s.color,
		})
	}
	return out
}

// ClearPackLogs очищає логи лаунчера.
func (a *App) ClearPackLogs() error {
	var firstErr error
	clearDir := func(dir string) {
		if dir == "" || firstErr != nil {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			if !os.IsNotExist(err) {
				firstErr = err
			}
			return
		}
		for _, e := range entries {
			if err := safedel.RemoveAll(filepath.Join(dir, e.Name())); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	clearDir(a.cfg.LogsDir())
	for _, v := range a.GetBuilds() {
		if !v.Installed {
			continue
		}
		root := a.packDir(v.Build.ID, string(v.Build.Kind))
		clearDir(filepath.Join(root, ".minecraft", "logs"))
		clearDir(filepath.Join(root, ".minecraft", "crash-reports"))
		clearDir(filepath.Join(root, "logs"))
	}
	if firstErr != nil {
		return firstErr
	}
	a.emit("storage:cleared-logs", nil)
	return nil
}

// ClearCache видаляє вміст теки кешу лаунчера (images, archives, mod-storage тощо).
func (a *App) ClearCache() error {
	cacheDir := a.cfg.CacheDir()
	if strings.EqualFold(filepath.Base(filepath.Clean(cacheDir)), "skins") {
		return nil
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), "skins") {
			continue
		}

		if err := safedel.RemoveAll(filepath.Join(cacheDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// JavaMajorInfo — один встановлений мажор Java у теці лаунчера.
type JavaMajorInfo struct {
	Major int   `json:"major"`
	Bytes int64 `json:"bytes"`
	Used  bool  `json:"used"`
}

// UnusedJavaInfo — результат аналізу.
type UnusedJavaInfo struct {
	Installed  []JavaMajorInfo `json:"installed"`
	Unused     []int           `json:"unused"`
	TotalBytes int64           `json:"totalBytes"`
}

// AnalyzeUnusedJava сканує теки java-<major>/ у теці Java лаунчера і порівнює з потрібними мажорами всіх встановлених збірок.
func (a *App) AnalyzeUnusedJava() UnusedJavaInfo {
	info := UnusedJavaInfo{}
	info.Installed = []JavaMajorInfo{}
	info.Unused = []int{}
	type jdir struct {
		name  string
		major int
	}
	var dirs []jdir
	entries, err := os.ReadDir(a.cfg.JavaDir())
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			var major int
			if _, err := fmt.Sscanf(e.Name(), "java-%d", &major); err == nil && e.Name() == fmt.Sprintf("java-%d", major) {
				dirs = append(dirs, jdir{name: e.Name(), major: major})
			}
		}
	}
	for i, d := range dirs {
		a.emit("storage:java-scan", map[string]any{"done": i, "total": len(dirs), "major": d.major})
		info.Installed = append(info.Installed, JavaMajorInfo{
			Major: d.major,
			Bytes: cachedDirSize(filepath.Join(a.cfg.JavaDir(), d.name)),
		})
	}
	mcBase := filepath.Join(a.cfg.Dir(), "minecraft")
	needed := map[int]bool{}
	for _, v := range a.GetBuilds() {
		if !v.Installed {
			continue
		}
		m := 0
		if j, err := loadVersionJSON(mcBase, minecraft.LoaderVersionID(v.Build.Loader, v.Build.MCVersion, v.Build.LoaderVersion)); err == nil {
			m = minecraft.EffectiveJavaMajor(j, mcBase)
		}
		if m == 0 {
			if j, err := loadVersionJSON(mcBase, v.Build.MCVersion); err == nil {
				m = minecraft.EffectiveJavaMajor(j, mcBase)
			}
		}
		if m == 0 {
			m = java.RecommendedMajor(v.Build.MCVersion)
		}
		if m > 0 {
			needed[m] = true
		}
	}
	for i := range info.Installed {
		if needed[info.Installed[i].Major] {
			info.Installed[i].Used = true
		} else {
			info.Unused = append(info.Unused, info.Installed[i].Major)
			info.TotalBytes += info.Installed[i].Bytes
		}
	}
	return info
}

// CleanupUnusedJava видаляє підтеки java-<major> для мажорів зі списку unused (підтвердженого користувачем).
func (a *App) CleanupUnusedJava(majors []int) error {
	for _, major := range majors {
		dir := filepath.Join(a.cfg.JavaDir(), fmt.Sprintf("java-%d", major))
		if err := safedel.RemoveAll(dir); err != nil {
			return fmt.Errorf("видалення Java %d: %w", major, err)
		}
	}
	return nil
}

// dirSize — звичайний послідовний підрахунок розміру теки (для точкових вимірів, де кеш не потрібен).
func dirSize(dir string) int64 {
	return storage.DirSize(dir)
}
