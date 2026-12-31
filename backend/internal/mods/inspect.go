package mods

import (
	"archive/zip"
	"strings"
	"sync"
)

// Що насправді лежить у файлі .jar.
const (
	JarMod     = "mod"     // мод або плагін із метаданими
	JarUnknown = "unknown" // класи є, а метаданих мода немає: старий мод або бібліотека
	JarSources = "sources" // вихідний код чи документація, гра такий файл не запустить
	JarBroken  = "broken"  // не архів або файл ще не дописано
)

// JarInfo — підсумок перевірки одного jar.
type JarInfo struct {
	Status  string
	ID      string
	Name    string
	Version string
	Loader  string
	Loaders []string
	Icon    string // data-URL
}

var (
	inspectMu    sync.Mutex
	inspectCache = map[jarCacheKey]JarInfo{}
)

// InspectJar перевіряє вміст файлу, а не його назву. Незмінений файл удруге не читається.
func InspectJar(path string) JarInfo {
	key, ok := cacheKey(path)
	if !ok {
		return JarInfo{Status: JarBroken}
	}
	inspectMu.Lock()
	info, hit := inspectCache[key]
	inspectMu.Unlock()
	if hit {
		return info
	}
	info = inspectJar(path)
	inspectMu.Lock()
	if len(inspectCache) > 1024 {
		inspectCache = map[jarCacheKey]JarInfo{}
	}
	inspectCache[key] = info
	inspectMu.Unlock()
	return info
}

func inspectJar(path string) JarInfo {
	base := baseNameNoExt(path)
	zr, err := zip.OpenReader(path)
	if err != nil {
		return JarInfo{Status: JarBroken, Name: base}
	}
	var classes, sources bool
	for _, f := range zr.File {
		n := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(n, ".class"):
			classes = true
		case strings.HasSuffix(n, ".java"), strings.HasSuffix(n, ".kt"), strings.HasSuffix(n, "package-search-index.js"):
			sources = true
		}
	}
	zr.Close()
	meta := parseJar(path)
	info := JarInfo{Status: JarMod, ID: meta.ID, Name: meta.Name, Version: meta.Version, Loader: meta.LoaderType, Loaders: meta.Loaders, Icon: meta.IconData}
	known := meta.LoaderType != "" && meta.LoaderType != "unknown"
	switch {
	case sources && !classes:
		info.Status = JarSources
	case !known && classes:
		info.Status, info.ID = JarUnknown, ""
	case !known:
		info.Status, info.ID = JarSources, ""
	}
	if info.Version == "unknown" {
		info.Version = ""
	}
	return info
}
