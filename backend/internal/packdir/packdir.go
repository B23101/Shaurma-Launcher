// Package packdir знає, де на диску лежить збірка.
//
// Звичайна збірка: <installations>/<id>. Варіант мультизбірки: <installations>/<головна>/variants/<назва>,
// а його ID — «<головна>--<назва>». Решта коду працює лише з ID.
package packdir

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// VariantsDir — тека варіантів усередині головної збірки.
	VariantsDir = "variants"
	sep         = "--"
)

// Entry — одна тека збірки.
type Entry struct {
	ID      string
	Dir     string
	Variant bool
}

// VariantID — ID варіанта за головною збіркою та назвою теки.
func VariantID(root, slug string) string { return root + sep + slug }

// Slug — назва теки варіанта з його ID; ok=false, якщо ID не належить цій головній.
func Slug(root, id string) (string, bool) {
	slug, ok := strings.CutPrefix(id, root+sep)
	return slug, ok && slug != ""
}

// VariantDir — тека варіанта в головній збірці.
func VariantDir(base, root, slug string) string {
	return filepath.Join(base, root, VariantsDir, slug)
}

// Dir — тека збірки за ID. Якщо її ще немає — звичайне місце.
func Dir(base, id string) string {
	direct := filepath.Join(base, id)
	if hasGame(direct) {
		return direct
	}
	if dir := variantOf(base, id); dir != "" {
		return dir
	}
	return direct
}

// variantOf — наявна тека варіанта з таким ID або "".
func variantOf(base, id string) string {
	if !strings.Contains(id, sep) || strings.ContainsAny(id, `/\`) {
		return ""
	}
	for i := 1; i+len(sep) < len(id); i++ {
		if !strings.HasPrefix(id[i:], sep) {
			continue
		}
		if dir := VariantDir(base, id[:i], id[i+len(sep):]); isDir(dir) {
			return dir
		}
	}
	return ""
}

// List — усі теки збірок: верхній рівень і варіанти в них.
func List(base string) []Entry {
	var out []Entry
	for _, name := range dirs(base) {
		dir := filepath.Join(base, name)
		// Тека лише з налаштуваннями, без самої гри, не перекриває варіант із тим самим ID.
		if hasGame(dir) || variantOf(base, name) == "" {
			out = append(out, Entry{ID: name, Dir: dir})
		}
		for _, slug := range dirs(filepath.Join(dir, VariantsDir)) {
			out = append(out, Entry{ID: VariantID(name, slug), Dir: VariantDir(base, name, slug), Variant: true})
		}
	}
	return out
}

func dirs(path string) []string {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		// Посилання на теку (збірку винесено на інший диск) — теж збірка.
		if e.IsDir() || (!e.Type().IsRegular() && isDir(filepath.Join(path, e.Name()))) {
			out = append(out, e.Name())
		}
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// hasGame — чи є в теці гра, а не лише файл налаштувань.
func hasGame(dir string) bool { return isDir(filepath.Join(dir, ".minecraft")) }
