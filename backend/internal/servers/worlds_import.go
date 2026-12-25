// worlds_import.go — імпорт світу в сервер (zip або тека), як на Aternos.
package servers

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/safedel"
	shsync "shaurma-launcher-backend/internal/sync"
	"shaurma-launcher-backend/internal/worldparts"
	"strings"
)

const (
	worldImportMaxDepth   = 4
	worldImportMaxFiles   = 500_000
	worldImportMaxBytes   = 50 << 30
	worldImportNameMaxLen = 64
)

// WorldImportPreview — що знайдено в джерелі, до самого імпорту.
type WorldImportPreview struct {
	Kind      string  `json:"kind"`
	Source    string  `json:"source"`
	Name      string  `json:"name"`
	SizeMB    float64 `json:"sizeMB"`
	Files     int     `json:"files"`
	LevelPath string  `json:"levelPath,omitempty"`
}

// WorldImportProgress — стан імпорту для UI (прогрес-бар).
type WorldImportProgress struct {
	World   string `json:"world"`
	Stage   string `json:"stage"`
	Files   int    `json:"files"`
	Done    int    `json:"done"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// Назви, які в теці сервера вже зайняті чимось іншим: світ з такою назвою зламав би сервер.
var reservedWorldNames = map[string]bool{
	"mods": true, "plugins": true, "config": true, "configs": true, "logs": true,
	"libraries": true, "versions": true, "crash-reports": true, "cache": true,
	"defaultconfigs": true, "datapacks": true, "resourcepacks": true, "backups": true,
}

var reWinReserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)
var reBadWorldChars = regexp.MustCompile(`[^A-Za-z0-9 ._()\-]`)

// sanitizeWorldName лишає в назві безпечний для файлової системи та server.properties набір символів.
func sanitizeWorldName(s string) string {
	s = strings.TrimSpace(s)
	s = reBadWorldChars.ReplaceAllString(s, "_")
	s = strings.Trim(s, " .")
	if len([]rune(s)) > worldImportNameMaxLen {
		s = string([]rune(s)[:worldImportNameMaxLen])
		s = strings.Trim(s, " .")
	}
	if strings.Trim(s, "_- ") == "" {
		return ""
	}
	if reWinReserved.MatchString(s) || reservedWorldNames[strings.ToLower(s)] {
		s += "-world"
	}
	return s
}

// uniqueWorldName — base, а якщо така тека вже є, base-2, base-3, ….
func uniqueWorldName(serverDir, base string) string {
	if base == "" {
		base = "imported-world"
	}
	name := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(serverDir, name)); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

// withoutParts прибирає теки world_nether і world_the_end, якщо поруч є сам world: це один світ Paper.
func withoutParts(roots []string, end string) []string {
	have := map[string]bool{}
	for _, r := range roots {
		have[r] = true
	}
	var out []string
	for _, r := range roots {
		part := false
		for _, p := range worldparts.Parts {
			if base, ok := strings.CutSuffix(strings.TrimSuffix(r, end), p.Suffix); ok && base != "" && have[base+end] {
				part = true
			}
		}
		if !part {
			out = append(out, r)
		}
	}
	return out
}

// zipWorldPath — куди у світі ляже запис архіву. Виміри Paper повертаються у звичайні теки DIM-1 і DIM1:
// так світ відкриє і гра, і будь-який сервер (Paper сам розкладе їх назад).
func zipWorldPath(prefix, name string) (string, bool) {
	if rel, ok := strings.CutPrefix(name, prefix); ok {
		return rel, true
	}
	base := strings.TrimSuffix(prefix, "/")
	for _, p := range worldparts.Parts {
		if rel, ok := strings.CutPrefix(name, base+p.Suffix+"/"); ok && base != "" && strings.HasPrefix(rel, p.Dim+"/") {
			return rel, true
		}
	}
	return "", false
}

// findWorldRootInZip повертає префікс кореня світу всередині архіву ("" або "dir/sub/").
func findWorldRootInZip(files []*zip.File) (string, error) {
	best, bestDepth := "", -1
	var tied []string
	for _, f := range files {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") || path.Base(name) != "level.dat" {
			continue
		}
		dir := path.Dir(name)
		prefix := ""
		depth := 0
		if dir != "." {
			prefix = dir + "/"
			depth = strings.Count(dir, "/") + 1
		}
		if depth > worldImportMaxDepth {
			continue
		}
		switch {
		case bestDepth == -1 || depth < bestDepth:
			best, bestDepth, tied = prefix, depth, []string{prefix}
		case depth == bestDepth && prefix != best:
			tied = append(tied, prefix)
		}
	}
	if bestDepth == -1 {
		return "", fmt.Errorf("в архіві не знайдено level.dat — це не світ Minecraft (Java)")
	}
	tied = withoutParts(tied, "/")
	if len(tied) == 1 {
		best = tied[0]
	}
	if len(tied) > 1 {
		return "", fmt.Errorf("в архіві кілька світів (%s) — залиште один", strings.Join(tied, ", "))
	}
	return best, nil
}

// findWorldRootInDir повертає шлях кореня світу відносно root ("." — сама тека).
func findWorldRootInDir(root string) (string, error) {
	level := []string{"."}
	for depth := 0; depth <= worldImportMaxDepth && len(level) > 0; depth++ {
		var found []string
		var next []string
		for _, rel := range level {
			dir := filepath.Join(root, rel)
			if st, err := os.Lstat(filepath.Join(dir, "level.dat")); err == nil && st.Mode().IsRegular() {
				found = append(found, rel)
				continue
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
					next = append(next, filepath.Join(rel, e.Name()))
				}
			}
		}
		found = withoutParts(found, "")
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			return "", fmt.Errorf("у теці кілька світів (%s) — оберіть саму теку світу", strings.Join(found, ", "))
		}
		level = next
	}
	return "", fmt.Errorf("у теці не знайдено level.dat — це не світ Minecraft (Java)")
}

// PreviewWorldImport перевіряє джерело (zip або тека) і повертає, що буде імпортовано.
func PreviewWorldImport(serverDir, srcPath string) (WorldImportPreview, error) {
	srcPath = filepath.Clean(strings.TrimSpace(srcPath))
	st, err := os.Stat(srcPath)
	if err != nil {
		return WorldImportPreview{}, fmt.Errorf("джерело недоступне: %w", err)
	}
	pv := WorldImportPreview{Source: srcPath}
	var suggested string

	if st.IsDir() {
		rel, err := findWorldRootInDir(srcPath)
		if err != nil {
			return pv, err
		}
		root := filepath.Join(srcPath, rel)
		files, bytes, err := measureTree(root)
		if err != nil {
			return pv, err
		}
		for _, part := range worldparts.Companions(filepath.Dir(root), filepath.Base(root)) {
			n, size, err := measureTree(filepath.Join(filepath.Dir(root), part))
			if err != nil {
				return pv, err
			}
			files, bytes = files+n, bytes+size
		}
		pv.Kind, pv.Files, pv.SizeMB = "folder", files, float64(bytes)/(1024*1024)
		if rel != "." {
			pv.LevelPath = filepath.ToSlash(rel)
		}
		suggested = filepath.Base(root)
	} else {
		if !strings.EqualFold(filepath.Ext(srcPath), ".zip") {
			return pv, fmt.Errorf("підтримуються .zip-архіви та теки")
		}
		r, err := zip.OpenReader(srcPath)
		if err != nil {
			return pv, fmt.Errorf("не вдалося відкрити zip: %w", err)
		}
		defer r.Close()
		prefix, err := findWorldRootInZip(r.File)
		if err != nil {
			return pv, err
		}
		var files int
		var bytes uint64
		for _, f := range r.File {
			name := strings.ReplaceAll(f.Name, "\\", "/")
			if _, ok := zipWorldPath(prefix, name); !ok || f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == "session.lock" {
				continue
			}
			files++
			bytes += f.UncompressedSize64
		}
		if files > worldImportMaxFiles || bytes > worldImportMaxBytes {
			return pv, fmt.Errorf("архів завеликий для імпорту")
		}
		pv.Kind, pv.Files, pv.SizeMB = "zip", files, float64(bytes)/(1024*1024)
		pv.LevelPath = strings.TrimSuffix(prefix, "/")
		if prefix != "" {
			suggested = path.Base(strings.TrimSuffix(prefix, "/"))
		} else {
			suggested = strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		}
	}
	pv.Name = uniqueWorldName(serverDir, sanitizeWorldName(suggested))
	return pv, nil
}

// measureTree рахує звичайні файли (симлінки пропускаються) і їх сумарний розмір.
func measureTree(root string) (files int, bytes int64, err error) {
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&fs.ModeSymlink != 0 || d.IsDir() || d.Name() == "session.lock" {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		files++
		bytes += info.Size()
		if files > worldImportMaxFiles || bytes > worldImportMaxBytes {
			return fmt.Errorf("тека завелика для імпорту")
		}
		return nil
	})
	return
}

// ImportWorld копіює/розпаковує світ із srcPath у <serverDir>/<name>.
func ImportWorld(serverDir, srcPath, name string, onProgress func(done, total int)) (WorldInfo, error) {
	name = strings.TrimSpace(name)
	if name == "" || sanitizeWorldName(name) != name {
		return WorldInfo{}, fmt.Errorf("недопустима назва світу: лише латиниця, цифри, пробіл, . _ - ( )")
	}
	dest, err := shsync.SafeJoin(serverDir, name)
	if err != nil {
		return WorldInfo{}, err
	}
	if _, err := os.Lstat(dest); err == nil {
		return WorldInfo{}, fmt.Errorf("світ або тека «%s» уже існує", name)
	}
	if _, err := PreviewWorldImport(serverDir, srcPath); err != nil {
		return WorldInfo{}, err
	}

	staged, err := os.MkdirTemp(serverDir, ".shaurma-import-")
	if err != nil {
		return WorldInfo{}, err
	}
	defer func() { _ = safedel.RemoveAll(staged) }()
	stagedWorld := filepath.Join(staged, name)

	srcPath = filepath.Clean(strings.TrimSpace(srcPath))
	st, err := os.Stat(srcPath)
	if err != nil {
		return WorldInfo{}, err
	}
	if st.IsDir() {
		rel, err := findWorldRootInDir(srcPath)
		if err != nil {
			return WorldInfo{}, err
		}
		src := filepath.Join(srcPath, rel)
		if err := copyWorldTree(src, stagedWorld, onProgress); err != nil {
			return WorldInfo{}, fmt.Errorf("копіювання: %w", err)
		}
		for _, part := range worldparts.Companions(filepath.Dir(src), filepath.Base(src)) {
			p, _ := worldparts.Belongs(filepath.Base(src), part)
			dst := filepath.Join(stagedWorld, p.Dim)
			if _, err := os.Lstat(dst); err == nil {
				continue
			}
			if err := copyWorldTree(filepath.Join(filepath.Dir(src), part, p.Dim), dst, onProgress); err != nil {
				return WorldInfo{}, fmt.Errorf("копіювання: %w", err)
			}
		}
	} else {
		if err := extractWorldZip(srcPath, stagedWorld, onProgress); err != nil {
			return WorldInfo{}, fmt.Errorf("розпакування: %w", err)
		}
	}
	if _, err := os.Stat(filepath.Join(stagedWorld, "level.dat")); err != nil {
		return WorldInfo{}, fmt.Errorf("після імпорту level.dat не знайдено")
	}
	_ = os.Remove(filepath.Join(stagedWorld, "session.lock"))

	if err := os.Rename(stagedWorld, dest); err != nil {
		return WorldInfo{}, err
	}
	return WorldInfo{
		Name:     name,
		Path:     dest,
		SizeMB:   dirSizeMB(dest),
		Modified: worldModTime(dest),
	}, nil
}

func copyWorldTree(srcRoot, dstRoot string, onProgress func(done, total int)) error {
	total, _, err := measureTree(srcRoot)
	if err != nil {
		return err
	}
	done := 0
	return filepath.WalkDir(srcRoot, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(srcRoot, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if d.Name() == "session.lock" {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := copyFile(p, target); err != nil {
			return err
		}
		done++
		if onProgress != nil {
			onProgress(done, total)
		}
		return nil
	})
}

// extractWorldZip розпаковує лише записи під коренем світу (знайденим за level.dat) у dstRoot.
func extractWorldZip(zipPath, dstRoot string, onProgress func(done, total int)) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	prefix, err := findWorldRootInZip(r.File)
	if err != nil {
		return err
	}

	var entries []*zip.File
	var written uint64
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		rel, ok := zipWorldPath(prefix, name)
		if !ok || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if rel == "" || path.Base(rel) == "session.lock" {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("символічне посилання в архіві: %s", f.Name)
		}
		if _, err := shsync.SafeJoin(dstRoot, strings.TrimSuffix(rel, "/")); err != nil {
			return err
		}
		if !f.FileInfo().IsDir() {
			written += f.UncompressedSize64
		}
		entries = append(entries, f)
	}
	if len(entries) > worldImportMaxFiles || written > worldImportMaxBytes {
		return fmt.Errorf("архів завеликий для імпорту")
	}
	if err := os.MkdirAll(dstRoot, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dstRoot)
	if err != nil {
		return err
	}
	defer root.Close()

	total, done := 0, 0
	for _, f := range entries {
		if !f.FileInfo().IsDir() {
			total++
		}
	}
	for _, f := range entries {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		rel, _ := zipWorldPath(prefix, name)
		rel = filepath.FromSlash(rel)
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(rel, 0755); err != nil {
				return err
			}
			continue
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0755); err != nil {
			return err
		}
		out, err := root.OpenFile(rel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
		rc.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if uint64(n) > f.UncompressedSize64 {
			return fmt.Errorf("запис %s більший, ніж заявлено в архіві", f.Name)
		}
		if closeErr != nil {
			return closeErr
		}
		done++
		if onProgress != nil {
			onProgress(done, total)
		}
	}
	return nil
}

// FreeWorldName — безпечна назва теки світу, якої в root ще немає.
func FreeWorldName(root, title string) string { return uniqueWorldName(root, sanitizeWorldName(title)) }
