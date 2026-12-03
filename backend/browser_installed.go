package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/fsutil"
	"sort"
	"strings"
	"sync"
)

type BrowserInstalledItem struct {
	ProjectID     string `json:"projectId"`
	ProjectSlug   string `json:"projectSlug"`
	VersionID     string `json:"versionId"`
	VersionNumber string `json:"versionNumber"`
	FileName      string `json:"fileName"`
	Dir           string `json:"dir"`
	Source        string `json:"source"`
}

// GetBrowserInstalledMap аналізує, які проєкти вже встановлено у збірці.
func (a *App) GetBrowserInstalledMap(packID string) map[string]BrowserInstalledItem {
	return a.browserInstalledMapFor(packID, a.gameDir(packID))
}

// GetServerBrowserInstalledMap — те саме, що GetBrowserInstalledMap, але для сервера.
func (a *App) GetServerBrowserInstalledMap(serverID string) map[string]BrowserInstalledItem {
	srv, err := a.srvAPI.GetServer(serverID)
	if err != nil {
		return map[string]BrowserInstalledItem{}
	}
	return a.browserInstalledMapFor("srv-"+serverID, srv.Dir)
}

// browserInstalledMapFor — спільне ядро GetBrowserInstalledMap / GetServerBrowserInstalledMap.
func (a *App) browserInstalledMapFor(cacheKey, base string) map[string]BrowserInstalledItem {
	if items, ok := a.caches().installed.Get(cacheKey); ok {
		return items
	}

	files := a.collectInstalledFiles(base)
	sig := installedSignature(files)

	if items, ok := a.readInstalledDiskCache(cacheKey, sig); ok {
		a.caches().installed.Set(cacheKey, items)
		return items
	}

	type hashedFile struct {
		full, dir string
		sha1      string
	}
	var toResolve []hashedFile
	for _, f := range files {
		if f.size > 256*1024*1024 {
			continue
		}
		h, err := fsutil.SHA1File(f.full)
		if err != nil {
			continue
		}
		toResolve = append(toResolve, hashedFile{full: f.full, dir: f.dir, sha1: h})
	}

	hashes := make([]string, 0, len(toResolve))
	for _, f := range toResolve {
		hashes = append(hashes, f.sha1)
	}
	byHash, err := a.modrinth.GetVersionsByHashes(hashes)
	if err != nil {
		return map[string]BrowserInstalledItem{}
	}

	out := map[string]BrowserInstalledItem{}
	for _, f := range toResolve {
		v := byHash[f.sha1]
		if v == nil || v.ProjectID == "" {
			continue
		}
		out[v.ProjectID] = BrowserInstalledItem{
			ProjectID:     v.ProjectID,
			VersionID:     v.ID,
			VersionNumber: v.VersionNumber,
			Source:        "modrinth",
			FileName:      filepath.Base(f.full),
			Dir:           f.dir,
		}
	}

	if len(toResolve) > 0 {
		var unresolved []hashedFile
		for _, f := range toResolve {
			if byHash[f.sha1] == nil {
				unresolved = append(unresolved, f)
			}
		}
		if len(unresolved) > 30 {
			unresolved = unresolved[:30]
		}
		var outMu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for _, f := range unresolved {
			slug := slugFromFileName(filepath.Base(f.full))
			if slug == "" {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(f hashedFile, slug string) {
				defer crashguard.Recover("browserInstalledMapFor")
				defer wg.Done()
				defer func() { <-sem }()
				p, err := a.modrinth.GetProject(slug)
				if err != nil || p == nil || p.ID == "" {
					return
				}
				ver := strings.TrimPrefix(strings.TrimSuffix(filepath.Base(f.full), filepath.Ext(f.full)), slug+"-")
				outMu.Lock()
				if _, exists := out[p.ID]; !exists {
					out[p.ID] = BrowserInstalledItem{
						ProjectID:     p.ID,
						VersionID:     "",
						VersionNumber: ver,
						Source:        "modrinth",
						FileName:      filepath.Base(f.full),
						Dir:           f.dir,
					}
				}
				outMu.Unlock()
			}(f, slug)
		}
		wg.Wait()
	}

	a.writeInstalledDiskCache(cacheKey, sig, out)
	a.caches().installed.Set(cacheKey, out)
	return out
}

// BrowserInstalledInPack — одна збірка, у якій знайдено проєкт (для сторінки контенту: «Встановлено у ...»).
type BrowserInstalledInPack struct {
	PackID        string `json:"packId"`
	PackName      string `json:"packName"`
	VersionNumber string `json:"versionNumber"`
}

// GetBrowserProjectInstalledPacks повертає список збірок користувача.
func (a *App) GetBrowserProjectInstalledPacks(projectID string) []BrowserInstalledInPack {
	if projectID == "" {
		return nil
	}
	views := a.GetBuilds()
	out := make([]BrowserInstalledInPack, 0, 4)
	for _, v := range views {
		if !v.Installed {
			continue
		}
		items := a.GetBrowserInstalledMap(v.Build.ID)
		item, ok := items[projectID]
		if !ok {
			continue
		}
		out = append(out, BrowserInstalledInPack{
			PackID:        v.Build.ID,
			PackName:      v.Build.Name,
			VersionNumber: item.VersionNumber,
		})
	}
	return out
}

// installedFile — один файл контенту збірки для аналізу.
type installedFile struct {
	full, dir string
	size      int64
}

// collectInstalledFiles збирає файли з усіх тек контенту збірки або сервера.
func (a *App) collectInstalledFiles(base string) []installedFile {
	var out []installedFile
	for _, dir := range []string{"mods", "resourcepacks", "shaderpacks", "datapacks", "plugins"} {
		out = append(out, listContentFiles(filepath.Join(base, dir), dir)...)
	}
	savesDir := filepath.Join(base, "saves")
	if entries, err := os.ReadDir(savesDir); err == nil {
		for _, w := range entries {
			if !w.IsDir() {
				continue
			}
			out = append(out, listContentFiles(filepath.Join(savesDir, w.Name(), "datapacks"), "datapacks")...)
		}
	}
	return out
}

// listContentFiles читає одну теку і повертає файли (без підтек).
func listContentFiles(dir, contentDir string) []installedFile {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []installedFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if st, err := os.Stat(full); err == nil {
			out = append(out, installedFile{full: full, dir: contentDir, size: st.Size()})
		}
	}
	return out
}

// installedSignature — підпис теки контенту (детермінований): імена файлів + розміри + mtime.
func installedSignature(files []installedFile) string {
	if len(files) == 0 {
		return "empty"
	}
	lines := make([]string, 0, len(files))
	for _, f := range files {
		if st, err := os.Stat(f.full); err == nil {
			lines = append(lines, fmt.Sprintf("%s|%d|%d", filepath.Base(f.full), f.size, st.ModTime().UnixNano()))
		} else {
			lines = append(lines, filepath.Base(f.full)+"|missing")
		}
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// browserInstalledDiskDir — тека персистентного кешу аналізу (кеш лаунчера).
func (a *App) browserInstalledDiskDir() string {
	return filepath.Join(a.cfg.CacheDir(), "browser-installed")
}

// readInstalledDiskCache читає дисковий кеш аналізу для збірки, якщо підпис збігається.
func (a *App) readInstalledDiskCache(packID, sig string) (map[string]BrowserInstalledItem, bool) {
	data, err := os.ReadFile(filepath.Join(a.browserInstalledDiskDir(), packID+".json"))
	if err != nil {
		return nil, false
	}
	var cached struct {
		Sig   string                          `json:"sig"`
		Items map[string]BrowserInstalledItem `json:"items"`
	}
	if json.Unmarshal(data, &cached) != nil || cached.Sig != sig {
		return nil, false
	}
	return cached.Items, true
}

// writeInstalledDiskCache пише дисковий кеш аналізу (підпис + результат).
func (a *App) writeInstalledDiskCache(packID, sig string, items map[string]BrowserInstalledItem) {
	dir := a.browserInstalledDiskDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.Marshal(struct {
		Sig   string                          `json:"sig"`
		Items map[string]BrowserInstalledItem `json:"items"`
	}{sig, items})
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, packID+".json"), data, 0o644)
}

// InvalidateBrowserInstalledCache скидає кеш аналізу для збірки (після встановлення/оновлення контенту).
func (a *App) InvalidateBrowserInstalledCache(packID string) {
	a.caches().installed.Delete(packID)
	_ = os.Remove(filepath.Join(a.browserInstalledDiskDir(), packID+".json"))
}

// slugFromFileName витягує slug проєкту з імені файлу виду "<slug>-<version>.<ext>".
func slugFromFileName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	for i := 0; i < len(base); i++ {
		if base[i] == '-' && i+1 < len(base) && base[i+1] >= '0' && base[i+1] <= '9' {
			slug := base[:i]
			if slug == "" || len(slug) > 64 {
				return ""
			}
			for j := 0; j < len(slug); j++ {
				c := slug[j]
				if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
					return ""
				}
			}
			return slug
		}
	}
	return ""
}
