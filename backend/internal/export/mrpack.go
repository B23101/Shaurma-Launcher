package export

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// mrpackIndex — modrinth.index.json (схема PackFormat з Modrinth App).
type mrpackIndex struct {
	FormatVersion int               `json:"formatVersion"`
	Game          string            `json:"game"`
	Name          string            `json:"name"`
	VersionID     string            `json:"versionId"`
	Summary       string            `json:"summary,omitempty"`
	Files         []mrpackIndexFile `json:"files"`
	Dependencies  map[string]string `json:"dependencies,omitempty"`
}

type mrpackIndexFile struct {
	Path      string            `json:"path"`
	Downloads []string          `json:"downloads"`
	Hashes    map[string]string `json:"hashes"`
	FileSize  int64             `json:"fileSize"`
	Env       map[string]string `json:"env,omitempty"`
}

// writeMrpack створює .mrpack архів.
func writeMrpack(outPath, gameDir string, allFiles []string, resolved map[string]ResolvedFile, deps map[string]string, name, version, summary string, progress ProgressFn) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)

	overrides := make([]string, 0, len(allFiles))
	for _, p := range allFiles {
		if _, ok := resolved[p]; ok {
			continue
		}
		overrides = append(overrides, p)
	}
	for i, p := range overrides {
		entry := "overrides/" + p
		if err := zipAddGameFile(zw, entry, gameDir, p); err != nil {
			return fmt.Errorf("overrides %s: %w", p, err)
		}
		if progress != nil {
			progress(Progress{Stage: "pack", Current: i + 1, Total: len(overrides), FileName: p})
		}
	}

	idx := mrpackIndex{
		FormatVersion: 1,
		Game:          "minecraft",
		Name:          name,
		VersionID:     version,
		Files:         make([]mrpackIndexFile, 0, len(resolved)),
	}
	if summary != "" {
		idx.Summary = summary
	}
	if len(deps) > 0 {
		idx.Dependencies = deps
	}
	keys := make([]string, 0, len(resolved))
	for p := range resolved {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		r := resolved[p]
		env := map[string]string{"client": "required", "server": "required"}
		path := p
		if strings.HasSuffix(path, ".disabled") {
			path = strings.TrimSuffix(path, ".disabled")
			env["client"] = "optional"
			env["server"] = "optional"
		}
		if r.ServerOnly {
			env["client"] = "unsupported"
		}
		idx.Files = append(idx.Files, mrpackIndexFile{
			Path:      path,
			Downloads: []string{r.URL},
			Hashes:    map[string]string{"sha1": r.Sha1, "sha512": r.Sha512},
			FileSize:  r.Size,
			Env:       env,
		})
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	if err := zipAddBytes(zw, "modrinth.index.json", data); err != nil {
		return err
	}

	if err := zw.Close(); err != nil {
		return err
	}
	return f.Close()
}

// ResolvedFile — файл, знайдений на Modrinth за хешем (піде в files[]).
type ResolvedFile struct {
	URL        string
	Sha1       string
	Sha512     string
	Size       int64
	ServerOnly bool
	ModName    string
	IconURL    string
}

// gen — згенеровані файли поточного експорту (див. ExportRequest.Generated); експорт іде по одному.
var gen map[string][]byte

// zipAddGameFile додає файл гри: згенерований вміст, якщо він є, інакше файл з диска.
func zipAddGameFile(zw *zip.Writer, entry, gameDir, rel string) error {
	if data, ok := gen[rel]; ok {
		return zipAddBytes(zw, entry, data)
	}
	return zipAddFile(zw, entry, filepath.Join(gameDir, filepath.FromSlash(rel)))
}

// zipAddFile додає файл з диска в архів zip під entry (Unix-шлях), стрімом (io.Copy), а не os.ReadFile.
func zipAddFile(zw *zip.Writer, entry, absPath string) error {
	f, err := os.Open(absPath)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zw.Create(entry)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// zipAddBytes додає буфер в архів zip (для дрібних JSON-індексів).
func zipAddBytes(zw *zip.Writer, entry string, data []byte) error {
	w, err := zw.Create(entry)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
