package mods

import (
	"archive/zip"
	"sync"
)

var jarIDCache sync.Map // jarCacheKey -> string

// JarID — ID мода з метаданих jar ("" — не вдалося визначити).
// Незмінений файл удруге не читається.
func JarID(path string) string {
	key, ok := cacheKey(path)
	if !ok {
		return ""
	}
	if id, hit := jarIDCache.Load(key); hit {
		return id.(string)
	}
	id := readJarID(path)
	jarIDCache.Store(key, id)
	return id
}

// Describe — назва й версія мода для списків. ok=false, якщо jar не має метаданих.
func (m *Manager) Describe(path string) (name, version string, icon, ok bool) {
	meta := m.readJarCached(path)
	if meta == nil || meta.LoaderType == "unknown" {
		return "", "", false, false
	}
	if meta.Version != "unknown" {
		version = meta.Version
	}
	return meta.Name, version, meta.IconData != "", true
}

func readJarID(path string) string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return ""
	}
	defer r.Close()
	if meta := parseZipMeta(r.File, path); meta != nil {
		return meta.ID
	}
	return ""
}
