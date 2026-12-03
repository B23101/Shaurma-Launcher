package sync

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"shaurma-launcher-backend/internal/atomicfile"
)

const fileHashCacheSubdir = "mod-hash-cache"

// fileHashCacheEntry — один запис кешу.
type fileHashCacheEntry struct {
	Size    int64  `json:"size"`
	ModNano int64  `json:"modNano"`
	SHA1    string `json:"sha1,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

// fileHashCacheData — формат файлу кешу.
type fileHashCacheData struct {
	Entries map[string]fileHashCacheEntry `json:"entries"`
}

// fileHashCache — потокобезпечна обгортка над fileHashCacheData з лінивим завантаженням і атомарним збереженням.
type fileHashCache struct {
	mu     sync.Mutex
	path   string
	data   fileHashCacheData
	loaded bool
	dirty  bool
}

// cacheFilePathFor будує шлях до файлу кешу в службовій теці лаунчера (НЕ в теці збірки — див. коментар вище).
func cacheFilePathFor(launcherDataDir, packID, installDir string) string {
	h := sha1.Sum([]byte(filepath.Clean(installDir)))
	suffix := hex.EncodeToString(h[:])[:10]
	safeID := packID
	if safeID == "" {
		safeID = "unknown"
	}
	return filepath.Join(launcherDataDir, "cache", fileHashCacheSubdir, safeID+"-"+suffix+".json")
}

// newFileHashCache створює кеш для вказаної збірки.
func newFileHashCache(launcherDataDir, packID, installDir string) *fileHashCache {
	return &fileHashCache{path: cacheFilePathFor(launcherDataDir, packID, installDir)}
}

// load читає файл кешу з диска один раз за час життя fileHashCache.
func (c *fileHashCache) load() {
	if c.loaded {
		return
	}
	c.loaded = true
	c.data.Entries = map[string]fileHashCacheEntry{}

	raw, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	var parsed fileHashCacheData
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return
	}
	if parsed.Entries != nil {
		c.data.Entries = parsed.Entries
	}
}

// get повертає закешований хеш файлу.
func (c *fileHashCache) get(relPath string, size, modNano int64) (sha1hex, sha256hex string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()

	e, exists := c.data.Entries[relPath]
	if !exists || e.Size != size || e.ModNano != modNano {
		return "", "", false
	}
	return e.SHA1, e.SHA256, true
}

// put зберігає щойно порахований хеш у кеш (у пам'яті) і позначає кеш "брудним".
func (c *fileHashCache) put(relPath string, size, modNano int64, sha1hex, sha256hex string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()

	e := c.data.Entries[relPath]
	e.Size = size
	e.ModNano = modNano
	if sha1hex != "" {
		e.SHA1 = sha1hex
	}
	if sha256hex != "" {
		e.SHA256 = sha256hex
	}
	c.data.Entries[relPath] = e
	c.dirty = true
}

// flush зберігає накопичені зміни на диск одним атомарним записом.
func (c *fileHashCache) flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.dirty {
		return
	}
	if err := atomicfile.WriteJSONAtomic(c.path, c.data); err == nil {
		c.dirty = false
	}
}
