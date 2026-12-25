// Package blockinfo знає про блоки збірки: який мод їх додає, як вони називаються й виглядають згори.
// Усе береться з jar-файлів; jar закривається одразу після читання, щоб не заважати оновленню модів.
package blockinfo

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
)

const maxNested = 128 << 20

// jarIndex — що є в jar (разом із вкладеними jar).
type jarIndex struct {
	blocks     map[string]string   // "ns:block" -> вкладений jar ("" — сам файл)
	namespaces map[string]string   // ns з assets/ -> вкладений jar
	holders    map[string][]string // ns -> усі вкладені jar, де є його assets
	biomes     []string
	worldgen   bool // змінює ванільну генерацію
	structures bool // додає власні структури
}

type jarKey struct {
	path string
	size int64
	mod  int64
}

var (
	indexMu    sync.Mutex
	indexCache = map[jarKey]*jarIndex{}
)

func keyOf(path string) (jarKey, bool) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return jarKey{}, false
	}
	return jarKey{path, st.Size(), st.ModTime().UnixNano()}, true
}

func indexJar(path string) *jarIndex {
	k, ok := keyOf(path)
	if !ok {
		return &jarIndex{}
	}
	indexMu.Lock()
	ix := indexCache[k]
	indexMu.Unlock()
	if ix != nil {
		return ix
	}
	if ix = loadIndex(k); ix == nil {
		ix = &jarIndex{blocks: map[string]string{}, namespaces: map[string]string{}, holders: map[string][]string{}}
		if zr, err := zip.OpenReader(path); err == nil {
			ix.scan(&zr.Reader, "", 0)
			_ = zr.Close()
			saveIndex(k, ix)
		}
	}
	indexMu.Lock()
	for old := range indexCache {
		if old.path == path {
			delete(indexCache, old)
		}
	}
	indexCache[k] = ix
	indexMu.Unlock()
	return ix
}

func (ix *jarIndex) scan(zr *zip.Reader, nested string, depth int) {
	for _, f := range zr.File {
		name := f.Name
		if rest, ok := strings.CutPrefix(name, "assets/"); ok {
			ns, path, ok := strings.Cut(rest, "/")
			if !ok || ns == "" {
				continue
			}
			if _, seen := ix.namespaces[ns]; !seen {
				ix.namespaces[ns] = nested
			}
			if !slices.Contains(ix.holders[ns], nested) {
				ix.holders[ns] = append(ix.holders[ns], nested)
			}
			if b, ok := strings.CutPrefix(path, "blockstates/"); ok {
				if b, ok = strings.CutSuffix(b, ".json"); ok {
					if _, seen := ix.blocks[ns+":"+b]; !seen {
						ix.blocks[ns+":"+b] = nested
					}
				}
			}
			continue
		}
		if rest, ok := strings.CutPrefix(name, "data/"); ok && strings.HasSuffix(name, ".json") {
			ns, path, _ := strings.Cut(rest, "/")
			if sub, ok := strings.CutPrefix(path, "worldgen/"); ok {
				kind, file, _ := strings.Cut(sub, "/")
				if kind == "biome" {
					ix.biomes = append(ix.biomes, ns+":"+strings.TrimSuffix(file, ".json"))
				}
				switch {
				case ns == "minecraft" && kind != "configured_feature" && kind != "placed_feature" && kind != "template_pool" && kind != "processor_list":
					ix.worldgen = true
				case kind == "structure_set":
					ix.structures = true
				}
			}
			continue
		}
		if depth < 2 && strings.HasSuffix(name, ".jar") && (strings.HasPrefix(name, "META-INF/jars/") || strings.HasPrefix(name, "META-INF/jarjar/")) {
			if in := openNested(f); in != nil {
				full := name
				if nested != "" {
					full = nested + "!" + name
				}
				ix.scan(in, full, depth+1)
			}
		}
	}
}

func openNested(f *zip.File) *zip.Reader {
	data := readZip(f, maxNested)
	if data == nil {
		return nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	return zr
}

func readZip(f *zip.File, limit int64) []byte {
	if f == nil || f.UncompressedSize64 > uint64(limit) {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

// openJar — відкритий jar або вкладений у нього.
type openJar struct {
	files map[string]*zip.File
	close func() error
}

// AddsBlocks — чи має мод власні блоки.
func AddsBlocks(path string) bool {
	for id := range indexJar(path).blocks {
		if ns, _ := splitID(id); ns != "minecraft" {
			return true
		}
	}
	return false
}
