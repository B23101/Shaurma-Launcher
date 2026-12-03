package mods

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"strings"
	"sync"
)

// sha1CacheSubdir — підтека всередині службової CacheDir лаунчера.
const sha1CacheSubdir = "mod-sha1-cache"

// sha1CacheEntry — один запис.
type sha1CacheEntry struct {
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
	SHA1  string `json:"sha1"`
}

// sha1CacheFile — формат файлу кешу.
type sha1CacheFile struct {
	Entries map[string]sha1CacheEntry `json:"entries"`
}

var (
	diskCacheMu     sync.Mutex
	diskCacheLoaded = map[string]bool{}
	diskCacheDirty  = map[string]bool{}
)

// resetDiskSha1CacheLoadedFlags скидає позначки "вже підвантажено з диска" для всіх тек модів.
func resetDiskSha1CacheLoadedFlags() {
	diskCacheMu.Lock()
	diskCacheLoaded = map[string]bool{}
	diskCacheMu.Unlock()
}

// sha1CachePath повертає шлях до файлу кешу для вказаної теки модів, усередині службової CacheDir лаунчера.
func sha1CachePath(cacheDir, modsDir string) string {
	if cacheDir == "" {
		return ""
	}
	h := sha1.Sum([]byte(filepath.Clean(modsDir)))
	name := hex.EncodeToString(h[:]) + ".json"
	return filepath.Join(cacheDir, sha1CacheSubdir, name)
}

// loadDiskSha1Cache підвантажує збережений на диску кеш SHA1 для modsDir У modSha1Cache (у пам'яті).
func (m *Manager) loadDiskSha1Cache(modsDir string) {
	if m.cacheDir == "" {
		return
	}
	modsDir = filepath.Clean(modsDir)
	diskCacheMu.Lock()
	if diskCacheLoaded[modsDir] {
		diskCacheMu.Unlock()
		return
	}
	diskCacheLoaded[modsDir] = true
	diskCacheMu.Unlock()

	path := sha1CachePath(m.cacheDir, modsDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var parsed sha1CacheFile
	if json.Unmarshal(raw, &parsed) != nil || parsed.Entries == nil {
		return
	}

	modSha1CacheMu.Lock()
	for name, e := range parsed.Entries {
		key := jarCacheKey{path: filepath.Join(modsDir, name), size: e.Size, mtime: e.Mtime}
		if _, exists := modSha1Cache[key]; !exists {
			modSha1Cache[key] = e.SHA1
		}
	}
	modSha1CacheMu.Unlock()
}

// markSha1CacheDirty позначає.
func markSha1CacheDirty(modsDir string) {
	modsDir = filepath.Clean(modsDir)
	diskCacheMu.Lock()
	diskCacheDirty[modsDir] = true
	diskCacheMu.Unlock()
}

// FlushSha1Cache зберігає на диск усі записи modSha1Cache, що стосуються файлів у modsDir.
func (m *Manager) FlushSha1Cache(modsDir string) {
	if m.cacheDir == "" {
		return
	}
	modsDir = filepath.Clean(modsDir)
	diskCacheMu.Lock()
	dirty := diskCacheDirty[modsDir]
	if dirty {
		delete(diskCacheDirty, modsDir)
	}
	diskCacheMu.Unlock()
	if !dirty {
		return
	}

	prefix := modsDir + string(filepath.Separator)
	out := sha1CacheFile{Entries: map[string]sha1CacheEntry{}}

	modSha1CacheMu.Lock()
	for key, hash := range modSha1Cache {
		if !strings.HasPrefix(key.path, prefix) {
			continue
		}
		name := filepath.Base(key.path)
		out.Entries[name] = sha1CacheEntry{Size: key.size, Mtime: key.mtime, SHA1: hash}
	}
	modSha1CacheMu.Unlock()

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return
	}
	path := sha1CachePath(m.cacheDir, modsDir)
	_ = atomicfile.WriteFile(path, data, 0o644)
}
