package mods

import (
	"encoding/json"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"strings"
	"sync"
	"time"
)

const metaCacheSubdir = "mod-meta-cache"

// metaCacheVersion — підняти, якщо змінюється розбір jar (parseJar) або формат jarMeta.
const metaCacheVersion = 5

type metaCacheEntry struct {
	Size  int64    `json:"size"`
	Mtime int64    `json:"mtime"`
	Meta  *jarMeta `json:"meta"`
}

type metaCacheFile struct {
	Version int                       `json:"version"`
	Entries map[string]metaCacheEntry `json:"entries"`
}

var (
	metaDiskMu     sync.Mutex
	metaDiskLoaded = map[string]bool{}
	metaDiskDirty  = map[string]bool{}
)

func resetDiskMetaCacheLoadedFlags() {
	metaDiskMu.Lock()
	metaDiskLoaded = map[string]bool{}
	metaDiskMu.Unlock()
}

func metaCachePath(cacheDir, modsDir string) string {
	if cacheDir == "" {
		return ""
	}
	return filepath.Join(cacheDir, metaCacheSubdir, filepath.Base(sha1CachePath(cacheDir, modsDir)))
}

// loadDiskMetaCache доповнює jarMetaCache записами з диска для modsDir.
func (m *Manager) loadDiskMetaCache(modsDir string) {
	if m.cacheDir == "" {
		return
	}
	modsDir = filepath.Clean(modsDir)
	metaDiskMu.Lock()
	if metaDiskLoaded[modsDir] {
		metaDiskMu.Unlock()
		return
	}
	metaDiskLoaded[modsDir] = true
	metaDiskMu.Unlock()

	raw, err := os.ReadFile(metaCachePath(m.cacheDir, modsDir))
	if err != nil {
		return
	}
	var parsed metaCacheFile
	if json.Unmarshal(raw, &parsed) != nil || parsed.Version != metaCacheVersion || parsed.Entries == nil {
		return
	}
	now := time.Now()
	jarMetaCacheMu.Lock()
	for name, e := range parsed.Entries {
		if e.Meta == nil {
			continue
		}
		key := jarCacheKey{path: filepath.Join(modsDir, name), size: e.Size, mtime: e.Mtime}
		if _, exists := jarMetaCache[key]; !exists {
			e.Meta.at = now
			jarMetaCache[key] = e.Meta
		}
	}
	pruneJarMetaCacheLocked(now.Add(-30*time.Minute), 512)
	jarMetaCacheMu.Unlock()
}

func markMetaCacheDirty(modsDir string) {
	modsDir = filepath.Clean(modsDir)
	metaDiskMu.Lock()
	metaDiskDirty[modsDir] = true
	metaDiskMu.Unlock()
}

// FlushMetaCache зберігає на диск метадані всіх jar з modsDir, що є в jarMetaCache, одним атомарним записом.
func (m *Manager) FlushMetaCache(modsDir string) {
	if m.cacheDir == "" {
		return
	}
	modsDir = filepath.Clean(modsDir)
	metaDiskMu.Lock()
	dirty := metaDiskDirty[modsDir]
	delete(metaDiskDirty, modsDir)
	metaDiskMu.Unlock()
	if !dirty {
		return
	}

	prefix := modsDir + string(filepath.Separator)
	out := metaCacheFile{Version: metaCacheVersion, Entries: map[string]metaCacheEntry{}}
	jarMetaCacheMu.Lock()
	for key, meta := range jarMetaCache {
		if meta == nil || !strings.HasPrefix(key.path, prefix) || strings.ContainsRune(key.path[len(prefix):], filepath.Separator) {
			continue
		}
		out.Entries[filepath.Base(key.path)] = metaCacheEntry{Size: key.size, Mtime: key.mtime, Meta: meta}
	}
	data, err := json.Marshal(out)
	jarMetaCacheMu.Unlock()
	if err != nil {
		return
	}
	path := metaCachePath(m.cacheDir, modsDir)
	_ = atomicfile.WriteFile(path, data, 0o644)
}
