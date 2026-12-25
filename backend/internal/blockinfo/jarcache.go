package blockinfo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// IndexDir — тека, де зміст jar переживає перезапуск лаунчера ("" — лише в пам'яті).
var IndexDir string

// Версію треба змінити, коли scan починає збирати щось інше.
const indexVersion = 1

type storedIndex struct {
	Blocks     map[string]string
	Namespaces map[string]string
	Holders    map[string][]string
	Biomes     []string
	Worldgen   bool
	Structures bool
}

func indexFile(k jarKey) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d|%s|%d|%d", indexVersion, k.path, k.size, k.mod))
	return filepath.Join(IndexDir, fmt.Sprintf("%x.json", sum[:12]))
}

func loadIndex(k jarKey) *jarIndex {
	if IndexDir == "" {
		return nil
	}
	raw, err := os.ReadFile(indexFile(k))
	var s storedIndex
	if err != nil || json.Unmarshal(raw, &s) != nil || s.Blocks == nil || s.Namespaces == nil || s.Holders == nil {
		return nil
	}
	return &jarIndex{blocks: s.Blocks, namespaces: s.Namespaces, holders: s.Holders, biomes: s.Biomes, worldgen: s.Worldgen, structures: s.Structures}
}

// saveIndex — помилка запису не страшна: наступного разу jar просто прочитається знову.
func saveIndex(k jarKey, ix *jarIndex) {
	if IndexDir == "" || os.MkdirAll(IndexDir, 0o755) != nil {
		return
	}
	data, err := json.Marshal(storedIndex{ix.blocks, ix.namespaces, ix.holders, ix.biomes, ix.worldgen, ix.structures})
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(IndexDir, "*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), indexFile(k)) != nil {
		_ = os.Remove(tmp.Name())
	}
}
