package export

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ExportCandidate — один елемент дерева вибору (папка або файл).
type ExportCandidate struct {
	Path            string `json:"path"`
	Type            string `json:"type"`
	Size            int64  `json:"size,omitempty"`
	Modified        int64  `json:"modified,omitempty"`
	DefaultSelected bool   `json:"defaultSelected"`
}

// defaultSelectedPrefixes — папки, вибрані за замовчуванням.
var defaultSelectedPrefixes = []string{
	"mods", "datapacks", "resourcepacks", "shaderpacks", "config",
}

var neverExportablePrefixes = []string{
	".shaurma",
	"profile.json",
	"modrinth_logs",
	"mods/.connector",
	".sable/natives",
	"local/crash_assistant",
	"mods/mcef-libraries",
	"mods/mcef-cache",
	"config/super_resolution/libraries",
	"config/Veinminer/update",
	"config/epicfight/native",
	"essential",
	".mixin.out",
	".fabric",
	".quilt",
	"__MACOSX",
	"logs",
	"crash-reports",
	".cache",
}

// shallowPrefixes — теки, вміст яких не сканується при відкритті діалогу.
var shallowPrefixes = []string{
	"saves",
}

// neverExportableSuffixes — файли, що ніколи не експортуються.
var neverExportableSuffixes = []string{
	".DS_Store", "thumbs.db", "Thumbs.db", ".pw.toml",
}

// isNeverExportable — чи шлях має бути прихований з експорту повністю.
func isNeverExportable(rel string) bool {
	rel = strings.TrimPrefix(rel, "/")
	for _, p := range neverExportablePrefixes {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	lower := strings.ToLower(rel)
	for _, s := range neverExportableSuffixes {
		if strings.HasSuffix(lower, strings.ToLower(s)) {
			return true
		}
	}
	return false
}

// isDefaultSelected — чи папка/файл вибрані за замовчуванням (префіксний збіг: "mods" або "mods/...").
func isDefaultSelected(rel string) bool {
	rel = strings.TrimPrefix(rel, "/")
	for _, p := range defaultSelectedPrefixes {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

// isShallow — чи rel це одна з shallowPrefixes.
func isShallow(rel string) bool {
	rel = strings.TrimPrefix(rel, "/")
	for _, p := range shallowPrefixes {
		if rel == p {
			return true
		}
	}
	return false
}

// ScanCandidates сканує gameDir і повертає плоский список кандидатів (папки першими, відсортовані за шляхом).
func ScanCandidates(gameDir string) ([]ExportCandidate, error) {
	return ScanCandidatesShallow(gameDir, isShallow)
}

func ScanCandidatesShallow(gameDir string, shallow func(rel string) bool) ([]ExportCandidate, error) {
	var out []ExportCandidate
	err := filepath.WalkDir(gameDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == gameDir {
			return nil
		}
		rel, rerr := filepath.Rel(gameDir, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if isNeverExportable(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if c, ok := exportCandidate(rel, d); ok {
			out = append(out, c)
		}
		if d.IsDir() && shallow(rel) {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortCandidates(out)
	return out, nil
}

// ListCandidateEntries повертає вміст одного рівня дерева експорту.
func ListCandidateEntries(gameDir, folder string) ([]ExportCandidate, error) {
	if folder == "" {
		folder = "."
	}
	if !fs.ValidPath(folder) || isNeverExportable(folder) {
		return nil, fs.ErrInvalid
	}
	root, err := os.OpenRoot(gameDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), folder)
	if err != nil {
		return nil, err
	}
	out := make([]ExportCandidate, 0, len(entries))
	for _, entry := range entries {
		rel := entry.Name()
		if folder != "." {
			rel = folder + "/" + rel
		}
		if isNeverExportable(rel) {
			continue
		}
		if c, ok := exportCandidate(rel, entry); ok {
			out = append(out, c)
		}
	}
	sortCandidates(out)
	return out, nil
}

func exportCandidate(rel string, entry fs.DirEntry) (ExportCandidate, bool) {
	c := ExportCandidate{
		Path:            rel,
		Type:            "directory",
		DefaultSelected: isDefaultSelected(rel),
	}
	if entry.IsDir() {
		return c, true
	}
	if entry.Type()&os.ModeSymlink != 0 {
		return ExportCandidate{}, false
	}
	info, err := entry.Info()
	if err != nil {
		return ExportCandidate{}, false
	}
	c.Type = "file"
	c.Size = info.Size()
	c.Modified = info.ModTime().Unix()
	return c, true
}

func sortCandidates(candidates []ExportCandidate) {
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Type != candidates[j].Type {
			return candidates[i].Type == "directory"
		}
		return candidates[i].Path < candidates[j].Path
	})
}

// IsNeverExportable — шляхи, які не покидають пристрій ні в експорті, ні в хмарі.
func IsNeverExportable(rel string) bool { return isNeverExportable(rel) }
