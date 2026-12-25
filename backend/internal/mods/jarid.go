package mods

import "archive/zip"

// JarID — ID мода з метаданих jar ("" — не вдалося визначити).
func JarID(path string) string {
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
