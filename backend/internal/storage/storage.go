// Package storage рахує розмір і чистить спільні теки Minecraft (версії, бібліотеки, асети).
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/safedel"
)

const storageSizeCacheTTL = 45 * time.Second

type storageSizeCacheEntry struct {
	bytes int64
	at    time.Time
}

var (
	storageSizeCache   = map[string]storageSizeCacheEntry{}
	storageSizeCacheMu sync.Mutex
)

// dirScanSem обмежує сумарну кількість одночасних обходів тек по всьому лаунчеру.
var dirScanSem = make(chan struct{}, 3)

func CachedDirSize(dir string) int64 {
	key := filepath.Clean(dir)
	storageSizeCacheMu.Lock()
	if e, ok := storageSizeCache[key]; ok && time.Since(e.at) < storageSizeCacheTTL {
		storageSizeCacheMu.Unlock()
		return e.bytes
	}
	storageSizeCacheMu.Unlock()

	size := DirSize(dir)

	storageSizeCacheMu.Lock()
	storageSizeCache[key] = storageSizeCacheEntry{bytes: size, at: time.Now()}
	if len(storageSizeCache) > 512 {
		for k := range storageSizeCache {
			delete(storageSizeCache, k)
			if len(storageSizeCache) <= 256 {
				break
			}
		}
	}
	storageSizeCacheMu.Unlock()
	return size
}

// InvalidateSizes скидає кеш розмірів (видалення збірки, зміна теки даних/кешу, очищення кешу/логів).
func InvalidateSizes() {
	storageSizeCacheMu.Lock()
	storageSizeCache = map[string]storageSizeCacheEntry{}
	storageSizeCacheMu.Unlock()
}

// DirSize — швидкий паралельний підрахунок розміру теки.
func DirSize(dir string, onProg ...func(done, total int)) int64 {
	dirScanSem <- struct{}{}
	defer func() { <-dirScanSem }()

	var acc [64]int64
	workers := 4
	if n := runtime.NumCPU() * 2; n > workers {
		workers = n
	}
	if workers > 8 {
		workers = 8
	}
	type job struct {
		info os.FileInfo
	}
	jobs := make(chan job, 4096)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(idx int) {
			defer crashguard.Recover("DirSize")
			defer wg.Done()
			for j := range jobs {
				if j.info != nil && !j.info.IsDir() {
					acc[idx] += j.info.Size()
				}
			}
		}(w)
	}
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		info, ierr := d.Info()
		if ierr == nil && !d.IsDir() {
			jobs <- job{info: info}
		}
		return nil
	})
	close(jobs)
	wg.Wait()
	var total int64
	for _, a := range acc {
		total += a
	}
	return total
}

// VersionEntry — одна версія у теці minecraft/versions.
type VersionEntry struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Bytes   int64  `json:"bytes"`
	Used    bool   `json:"used"`
	Inherit string `json:"inherit,omitempty"`
}

// VersionsInfo — результат аналізу версій.
type VersionsInfo struct {
	Installed   []VersionEntry `json:"installed"`
	Unused      []string       `json:"unused"`
	TotalBytes  int64          `json:"totalBytes"`
	AutoDelete  bool           `json:"autoDelete"`
	LibrariesMB int64          `json:"librariesMB"`
	AssetsMB    int64          `json:"assetsMB"`
}

// LoadVersionJSON читає <versions>/<id>/<id>.json (без мережі).
func LoadVersionJSON(baseDir, id string) (*minecraft.VersionJSON, error) {
	path := filepath.Join(baseDir, "versions", id, id+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v minecraft.VersionJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	if v.ID == "" {
		v.ID = id
	}
	return &v, nil
}

// collectUsedVersions будує множину ID версій.
func (s *Scanner) collectUsedVersions(versionsDir string, installed []VersionEntry) (map[string]bool, map[string]*minecraft.VersionJSON) {
	used := map[string]bool{}
	loaded := map[string]*minecraft.VersionJSON{}
	byID := map[string]VersionEntry{}
	for _, v := range installed {
		byID[v.ID] = v
	}
	mcBase := filepath.Dir(versionsDir)
	for _, v := range installed {
		if j, err := LoadVersionJSON(mcBase, v.ID); err == nil {
			loaded[v.ID] = j
		}
	}

	loadWithParents := func(id string) []string {
		chain := []string{}
		seen := map[string]bool{}
		cur := id
		for cur != "" && !seen[cur] {
			seen[cur] = true
			chain = append(chain, cur)
			j := loaded[cur]
			if j == nil {
				if nj, err := LoadVersionJSON(mcBase, cur); err == nil {
					j = nj
					loaded[cur] = j
				}
			}
			if j == nil || j.InheritsFrom == "" {
				break
			}
			cur = j.InheritsFrom
		}
		return chain
	}

	markRoot := func(root string) {
		if root == "" {
			return
		}
		for _, id := range loadWithParents(root) {
			used[id] = true
		}
	}
	for _, b := range s.Builds {
		mc := b.MC
		if mc == "" {
			continue
		}
		loader := b.Loader
		lv := strings.TrimSpace(b.LV)

		for id := range byID {
			if used[id] {
				continue
			}
			if !loaderProfileMatches(id, loader, lv, mc) {
				continue
			}
			j := loaded[id]
			if j == nil {
				if nj, err := LoadVersionJSON(mcBase, id); err == nil {
					j = nj
					loaded[id] = j
				}
			}
			ok := false
			if j != nil && j.ID == mc {
				ok = true
			} else if j != nil && j.InheritsFrom != "" {
				for _, p := range loadWithParents(id) {
					if p == mc {
						ok = true
						break
					}
				}
			}
			if ok {
				for _, p := range loadWithParents(id) {
					used[p] = true
				}
			}
		}
		if _, ok := byID[mc]; ok {
			markRoot(mc)
		}
	}
	if len(used) > 0 {
		for id := range byID {
			if used[id] {
				continue
			}
			for _, p := range loadWithParents(id) {
				if used[p] {
					for _, c := range loadWithParents(id) {
						used[c] = true
					}
					break
				}
			}
		}
	}
	return used, loaded
}

// loaderProfileMatches — чи версія з ID відповідає (loader, loaderVersion) збірки.
func loaderProfileMatches(id, loader, lv, mc string) bool {
	if id == "" || id == mc {
		return false
	}
	if loader != "" && loader != "vanilla" {
		nameOK := strings.HasPrefix(id, loader+"-") || strings.HasPrefix(id, loader+"loader-")
		if lv != "" && nameOK && strings.Contains(id, lv) {
			return true
		}
		if lv != "" && strings.Contains(id, "-"+loader+"-") {
			return strings.Contains(id, lv)
		}
	}
	if mc != "" {
		if strings.HasPrefix(id, mc+"-") || strings.HasSuffix(id, "-"+mc) || strings.Contains(id, "-"+mc+"-") {
			return true
		}
	}
	return false
}

// AnalyzeVersions показує теки версій і позначає ті, що не потрібні жодній збірці.
func (s *Scanner) AnalyzeVersions() VersionsInfo {
	mcBase := filepath.Join(s.Root, "minecraft")
	versionsDir := filepath.Join(mcBase, "versions")
	info := VersionsInfo{}
	info.Installed = []VersionEntry{}
	info.Unused = []string{}

	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		info.LibrariesMB = CachedDirSize(filepath.Join(mcBase, "libraries")) / (1024 * 1024)
		info.AssetsMB = CachedDirSize(filepath.Join(mcBase, "assets")) / (1024 * 1024)
		return info
	}

	installed := []VersionEntry{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		v := VersionEntry{ID: id}
		if j, err := LoadVersionJSON(mcBase, id); err == nil {
			v.Type = j.Type
			v.Inherit = j.InheritsFrom
		}
		installed = append(installed, v)
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range installed {
		wg.Add(1)
		go func(idx int) {
			defer crashguard.Recover("AnalyzeStorageVersions")
			defer wg.Done()
			sem <- struct{}{}
			installed[idx].Bytes = CachedDirSize(filepath.Join(versionsDir, installed[idx].ID))
			<-sem
		}(i)
	}
	wg.Wait()
	sortStorageVersions(installed)

	used, _ := s.collectUsedVersions(versionsDir, installed)

	for i := range installed {
		if used[installed[i].ID] {
			installed[i].Used = true
		} else {
			info.Unused = append(info.Unused, installed[i].ID)
			info.TotalBytes += installed[i].Bytes
		}
	}
	info.Installed = installed
	info.LibrariesMB = CachedDirSize(filepath.Join(mcBase, "libraries")) / (1024 * 1024)
	info.AssetsMB = CachedDirSize(filepath.Join(mcBase, "assets")) / (1024 * 1024)
	return info
}

func sortStorageVersions(list []VersionEntry) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Bytes > list[j].Bytes })
}

// RemoveVersions видаляє вказані теки версій, пропускаючи ті, що ще потрібні збіркам.
func (s *Scanner) RemoveVersions(ids []string) error {
	mcBase := filepath.Join(s.Root, "minecraft")
	unused := map[string]bool{}
	for _, id := range s.AnalyzeVersions().Unused {
		unused[id] = true
	}
	for _, id := range ids {
		if !unused[id] || strings.ContainsAny(id, `\/:*?"<>|`) {
			continue
		}
		dir := filepath.Join(mcBase, "versions", id)
		if err := safedel.RemoveAll(dir); err != nil {
			return fmt.Errorf("видалення версії %s: %w", id, err)
		}
	}
	InvalidateSizes()
	return nil
}

type LibrariesInfo struct {
	UsedPaths    int    `json:"usedPaths"`
	OrphanFiles  int    `json:"orphanFiles"`
	OrphanBytes  int64  `json:"orphanBytes"`
	UsedBytes    int64  `json:"usedBytes"`
	ScanDone     bool   `json:"scanDone"`
	Error        string `json:"error,omitempty"`
	RemovedFiles int    `json:"removedFiles"`
	RemovedBytes int64  `json:"removedBytes"`
}

// collectUsedLibraryPaths збирає всі шляхи бібліотек.
func (s *Scanner) collectUsedLibraryPaths() (map[string]bool, error) {
	mcBase := filepath.Join(s.Root, "minecraft")
	versionsDir := filepath.Join(mcBase, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return nil, err
	}
	installed := []VersionEntry{}
	for _, e := range entries {
		if e.IsDir() {
			installed = append(installed, VersionEntry{ID: e.Name()})
		}
	}
	used, loaded := s.collectUsedVersions(versionsDir, installed)

	paths := map[string]bool{}
	for id := range used {
		j := loaded[id]
		if j == nil {
			if nj, err := LoadVersionJSON(filepath.Dir(versionsDir), id); err == nil {
				j = nj
			}
		}
		if j == nil {
			continue
		}
		for _, lib := range j.Libraries {
			if lib.Downloads.Artifact.Path != "" {
				paths[filepath.ToSlash(lib.Downloads.Artifact.Path)] = true
			}
			for _, c := range lib.Downloads.Classifiers {
				if c.Path != "" {
					paths[filepath.ToSlash(c.Path)] = true
				}
			}
		}
	}
	return paths, nil
}

// AnalyzeOrphanLibraries рахує.
func (s *Scanner) AnalyzeOrphanLibraries() LibrariesInfo {
	out := LibrariesInfo{}
	used, err := s.collectUsedLibraryPaths()
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.UsedPaths = len(used)
	libsDir := filepath.Join(s.Root, "minecraft", "libraries")
	var orphanBytes int64
	orphanCount := 0
	var mu sync.Mutex
	_ = filepath.WalkDir(libsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(libsDir, p)
		if rerr != nil {
			return nil
		}
		if used[filepath.ToSlash(rel)] {
			out.UsedBytes += dInfoSize(d)
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		mu.Lock()
		orphanBytes += info.Size()
		orphanCount++
		mu.Unlock()
		return nil
	})
	out.OrphanFiles = orphanCount
	out.OrphanBytes = orphanBytes
	out.ScanDone = true
	return out
}

func dInfoSize(d os.DirEntry) int64 {
	info, err := d.Info()
	if err != nil {
		return 0
	}
	return info.Size()
}

// CleanupOrphanLibraries видаляє файли бібліотек, не використовувані жодною встановленою збіркою.
func (s *Scanner) CleanupOrphanLibraries() LibrariesInfo {
	out := s.AnalyzeOrphanLibraries()
	if !out.ScanDone {
		return out
	}
	used := map[string]bool{}
	if p, err := s.collectUsedLibraryPaths(); err == nil {
		used = p
	}
	if len(used) == 0 {
		out.ScanDone = false
		out.Error = "немає жодної використовуваної версії — очищення бібліотек відкладено"
		return out
	}
	libsDir := filepath.Join(s.Root, "minecraft", "libraries")
	var removedBytes int64
	removed := 0
	_ = filepath.WalkDir(libsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(libsDir, p)
		if rerr != nil {
			return nil
		}
		if used[filepath.ToSlash(rel)] {
			return nil
		}
		info, ierr := d.Info()
		size := int64(0)
		if ierr == nil {
			size = info.Size()
		}
		if os.Remove(p) == nil {
			removedBytes += size
			removed++
		}
		return nil
	})
	out.RemovedFiles = removed
	out.RemovedBytes = removedBytes
	out.OrphanBytes = removedBytes
	InvalidateSizes()
	pruneEmptyDirs(libsDir)
	return out
}

func pruneEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		if dirs[i] == root {
			continue
		}
		entries, err := os.ReadDir(dirs[i])
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dirs[i])
		}
	}
}

// AssetsInfo — результат пошуку непотрібних асетів.
type AssetsInfo struct {
	UsedObjects   int    `json:"usedObjects"`
	OrphanObjects int    `json:"orphanObjects"`
	OrphanBytes   int64  `json:"orphanBytes"`
	Removed       int    `json:"removed"`
	RemovedBytes  int64  `json:"removedBytes"`
	ScanDone      bool   `json:"scanDone"`
	Error         string `json:"error,omitempty"`
}

func (s *Scanner) collectUsedAssetHashes() (map[string]bool, error) {
	mcBase := filepath.Join(s.Root, "minecraft")
	versionsDir := filepath.Join(mcBase, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return nil, err
	}
	installed := []VersionEntry{}
	for _, e := range entries {
		if e.IsDir() {
			installed = append(installed, VersionEntry{ID: e.Name()})
		}
	}
	used, loaded := s.collectUsedVersions(versionsDir, installed)

	hashes := map[string]bool{}
	for id := range used {
		j := loaded[id]
		if j == nil {
			if nj, err := LoadVersionJSON(filepath.Dir(versionsDir), id); err == nil {
				j = nj
			}
		}
		if j == nil {
			continue
		}
		if j.AssetIndex.ID == "" {
			continue
		}
		idxPath := filepath.Join(mcBase, "assets", "indexes", j.AssetIndex.ID+".json")
		data, rerr := os.ReadFile(idxPath)
		if rerr != nil {
			continue
		}
		var idx struct {
			Objects map[string]struct {
				Hash string `json:"hash"`
			} `json:"objects"`
		}
		if json.Unmarshal(data, &idx) == nil {
			for _, o := range idx.Objects {
				if o.Hash != "" {
					hashes[o.Hash] = true
				}
			}
		}
	}
	return hashes, nil
}

func (s *Scanner) analyzeOrphanAssets(delete bool) AssetsInfo {
	out := AssetsInfo{}
	hashes, err := s.collectUsedAssetHashes()
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.UsedObjects = len(hashes)
	if len(hashes) == 0 {
		out.Error = "немає жодної використовуваної версії — аналіз асетів відкладено"
		out.ScanDone = false
		return out
	}
	objectsDir := filepath.Join(s.Root, "minecraft", "assets", "objects")
	var orphanBytes int64
	_ = filepath.WalkDir(objectsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(objectsDir, p)
		if rerr != nil {
			return nil
		}
		name := filepath.Base(rel)
		if hashes[name] {
			return nil
		}
		out.OrphanObjects++
		if info, ierr := d.Info(); ierr == nil {
			orphanBytes += info.Size()
		}
		if delete {
			if os.Remove(p) == nil {
				out.Removed++
				if info, ierr := d.Info(); ierr == nil {
					out.RemovedBytes += info.Size()
				}
			}
		}
		return nil
	})
	out.OrphanBytes = orphanBytes
	out.ScanDone = true
	if delete {
		InvalidateSizes()
	}
	return out
}

func (s *Scanner) AnalyzeOrphanAssets() AssetsInfo { return s.analyzeOrphanAssets(false) }
func (s *Scanner) CleanupOrphanAssets() AssetsInfo { return s.analyzeOrphanAssets(true) }

func (s *Scanner) RemoveUnusedVersions() (removed []string) {
	info := s.AnalyzeVersions()
	if len(info.Unused) == 0 {
		return nil
	}
	for _, id := range info.Unused {
		dir := filepath.Join(s.Root, "minecraft", "versions", id)
		if safedel.RemoveAll(dir) == nil {
			removed = append(removed, id)
		}
	}
	InvalidateSizes()
	return removed
}

// Build — версія Minecraft і лоадер однієї встановленої збірки.
type Build struct{ MC, Loader, LV string }

// Scanner аналізує спільні теки Minecraft у Root/minecraft.
type Scanner struct {
	Root   string
	Builds []Build
}
