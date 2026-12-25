package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// cloudHash — хеш файлу разом із розміром і часом зміни, для яких він дійсний.
type cloudHash struct {
	Size int64  `json:"s"`
	Mod  int64  `json:"m"`
	Hash string `json:"h"`
}

// cloudHashes — кеш хешів теки: незмінені файли повторно не читаються.
type cloudHashes struct {
	path  string
	files map[string]cloudHash
	dirty bool
}

func loadCloudHashes(root string) *cloudHashes {
	c := &cloudHashes{path: filepath.Join(root, ".shaurma", "cloud-hashes.json"), files: map[string]cloudHash{}}
	if data, err := os.ReadFile(c.path); err == nil && json.Unmarshal(data, &c.files) != nil {
		c.files = map[string]cloudHash{}
	}
	return c
}

func (c *cloudHashes) get(rel string, size, mod int64) string {
	if h, ok := c.files[rel]; ok && h.Size == size && h.Mod == mod {
		return h.Hash
	}
	return ""
}

// put пропускає щойно змінені файли: повторний запис у ту саму мить може не зсунути час зміни.
func (c *cloudHashes) put(rel string, size, mod int64, hash string) {
	entry := cloudHash{Size: size, Mod: mod, Hash: hash}
	if c.files[rel] == entry || time.Since(time.Unix(0, mod)) < 2*time.Second {
		return
	}
	c.files[rel], c.dirty = entry, true
}

// save — невдалий запис означає лише повільнішу наступну перевірку.
func (c *cloudHashes) save() {
	if !c.dirty {
		return
	}
	err := os.MkdirAll(filepath.Dir(c.path), 0o755)
	if err == nil {
		err = atomicfile.WriteJSONAtomic(c.path, c.files)
	}
	if err != nil {
		log.Printf("[cloud] кеш хешів: %v", err)
	}
}
