// Package packrules — правила налаштувань збірки: options.txt, параметри конфігів і чистка тек.
//
// Автор збірки (Pack Manager або експорт збірки другу) задає правила, лаунчер гравця застосовує їх
// перед кожним запуском. Режими значень:
//
//	force   — завжди це значення (гравець не може змінити надовго);
//	once    — застосувати один раз; повторно лише коли автор змінить значення («негайна правка»);
//	default — лише якщо параметра ще немає (далі вибір гравця);
//	remove  — прибрати рядок.
package packrules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	ModeForce   = "force"
	ModeOnce    = "once"
	ModeDefault = "default"
	ModeRemove  = "remove"

	CleanKeep   = "keep"
	CleanMirror = "mirror"

	// FileName — правила, що діють у цій збірці (лежать у .minecraft/.shaurma/).
	FileName = "pack-rules.json"
	// ExportFileName — правила автора «для друзів»: на саму збірку автора не діють, вбудовуються в експорт.
	ExportFileName = "export-rules.json"
	stateFileName  = "pack-rules-state.json"
	OptionsFile    = "options.txt"
)

// ValueRule — один параметр. File порожній = options.txt.
type ValueRule struct {
	File  string `json:"file,omitempty"`
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
	Mode  string `json:"mode"`
	Note  string `json:"note,omitempty"`
}

// FileRule — файл цілком (Content — текст, який має бути у файлі).
type FileRule struct {
	File    string `json:"file"`
	Content string `json:"content"`
	Mode    string `json:"mode"`
	Note    string `json:"note,omitempty"`
}

// FolderRule — що робити з чужими файлами в теці під час оновлення. Глибший шлях важливіший.
type FolderRule struct {
	Path    string `json:"path"`
	Clean   string `json:"clean"`
	Pattern string `json:"pattern,omitempty"`
	Note    string `json:"note,omitempty"`
}

// Rules — усі правила збірки.
type Rules struct {
	Values  []ValueRule  `json:"values,omitempty"`
	Files   []FileRule   `json:"files,omitempty"`
	Folders []FolderRule `json:"folders,omitempty"`
}

// Empty — чи немає жодного правила.
func (r Rules) Empty() bool { return len(r.Values)+len(r.Files)+len(r.Folders) == 0 }

// Dir — службова тека правил у грі.
func Dir(gameDir string) string { return filepath.Join(gameDir, ".shaurma") }

// Load читає правила з файлу; відсутній файл — порожні правила.
func Load(p string) (Rules, error) {
	var r Rules
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return Rules{}, fmt.Errorf("pack-rules: пошкоджений файл: %w", err)
	}
	return r, nil
}

// Save записує правила (порожні — видаляє файл).
func Save(p string, r Rules) error {
	r = Normalize(r)
	if r.Empty() {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return atomicfile.WriteJSONAtomic(p, r)
}

// CleanRel нормалізує відносний шлях усередині гри; "" — недопустимий.
func CleanRel(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return ""
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || strings.Contains(c, ":") {
		return ""
	}
	if strings.HasPrefix(c, ".shaurma") {
		return ""
	}
	return c
}

func validMode(m string) bool {
	return m == ModeForce || m == ModeOnce || m == ModeDefault || m == ModeRemove
}

// Normalize прибирає некоректні правила й дублікати (останнє правило для ключа перемагає).
func Normalize(r Rules) Rules {
	var out Rules
	seen := map[string]int{}
	for _, v := range r.Values {
		v.Key = strings.TrimSpace(v.Key)
		if v.File != "" {
			v.File = CleanRel(v.File)
			if v.File == "" || v.File == OptionsFile {
				v.File = ""
			}
		}
		if v.Key == "" || !validMode(v.Mode) || strings.ContainsAny(v.Key, "\r\n") || strings.ContainsAny(v.Value, "\r\n") {
			continue
		}
		k := v.File + "|" + v.Key
		if i, ok := seen[k]; ok {
			out.Values[i] = v
			continue
		}
		seen[k] = len(out.Values)
		out.Values = append(out.Values, v)
	}
	seenF := map[string]int{}
	for _, f := range r.Files {
		f.File = CleanRel(f.File)
		if f.File == "" || !validMode(f.Mode) {
			continue
		}
		if i, ok := seenF[f.File]; ok {
			out.Files[i] = f
			continue
		}
		seenF[f.File] = len(out.Files)
		out.Files = append(out.Files, f)
	}
	seenD := map[string]int{}
	for _, d := range r.Folders {
		d.Path = CleanRel(d.Path)
		if d.Path == "" || (d.Clean != CleanKeep && d.Clean != CleanMirror) {
			continue
		}
		d.Pattern = strings.TrimSpace(d.Pattern)
		if _, err := path.Match(d.Pattern, "x"); err != nil {
			d.Pattern = ""
		}
		if i, ok := seenD[d.Path]; ok {
			out.Folders[i] = d
			continue
		}
		seenD[d.Path] = len(out.Folders)
		out.Folders = append(out.Folders, d)
	}
	return out
}

// state — що вже застосовано в режимі once (ключ правила → хеш значення).
type state struct {
	Once map[string]string `json:"once"`
}

func hashOf(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:8])
}

// Result — підсумок застосування.
type Result struct {
	Changed []string `json:"changed"`
	Errors  []string `json:"errors"`
}

// Apply застосовує правила значень і файлів до гри в gameDir.
func Apply(gameDir string, r Rules) Result {
	res := Result{}
	r = Normalize(r)
	if len(r.Values) == 0 && len(r.Files) == 0 {
		return res
	}
	statePath := filepath.Join(Dir(gameDir), stateFileName)
	var st state
	if data, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	if st.Once == nil {
		st.Once = map[string]string{}
	}
	stChanged := false

	for _, f := range r.Files {
		dst := filepath.Join(gameDir, filepath.FromSlash(f.File))
		_, statErr := os.Stat(dst)
		exists := statErr == nil
		id := "file:" + f.File
		h := hashOf(f.Content)
		write := false
		switch f.Mode {
		case ModeForce:
			cur, _ := os.ReadFile(dst)
			write = !exists || string(cur) != f.Content
		case ModeOnce:
			write = st.Once[id] != h
		case ModeDefault:
			write = !exists
		case ModeRemove:
			if exists {
				if err := os.Remove(dst); err != nil {
					res.Errors = append(res.Errors, f.File+": "+err.Error())
				} else {
					res.Changed = append(res.Changed, f.File)
				}
			}
			continue
		}
		if write {
			if err := writeText(dst, f.Content); err != nil {
				res.Errors = append(res.Errors, f.File+": "+err.Error())
				continue
			}
			res.Changed = append(res.Changed, f.File)
		}
		if f.Mode == ModeOnce && st.Once[id] != h {
			st.Once[id] = h
			stChanged = true
		}
	}

	byFile := map[string][]ValueRule{}
	var files []string
	for _, v := range r.Values {
		f := v.File
		if f == "" {
			f = OptionsFile
		}
		if _, ok := byFile[f]; !ok {
			files = append(files, f)
		}
		byFile[f] = append(byFile[f], v)
	}
	sort.Strings(files)
	for _, f := range files {
		dst := filepath.Join(gameDir, filepath.FromSlash(f))
		changed, err := applyValues(dst, f, byFile[f], st.Once, &stChanged)
		if err != nil {
			res.Errors = append(res.Errors, f+": "+err.Error())
			continue
		}
		if changed {
			res.Changed = append(res.Changed, f)
		}
	}
	if stChanged {
		_ = os.MkdirAll(Dir(gameDir), 0o755)
		_ = atomicfile.WriteJSONAtomic(statePath, st)
	}
	return res
}

// applyValues змінює параметри одного файлу, зберігаючи решту рядків як є.
func applyValues(dst, rel string, rules []ValueRule, once map[string]string, stChanged *bool) (bool, error) {
	data, err := os.ReadFile(dst)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return false, err
	}
	format := FormatOf(rel)
	if missing && format != FormatOptions {
		// Конфіг ще не створено модом: «типово»/«один раз» без файлу не має сенсу; force створює файл із рядком.
		hasForce := false
		for _, v := range rules {
			if v.Mode == ModeForce {
				hasForce = true
			}
		}
		if !hasForce {
			return false, nil
		}
	}
	doc := Parse(format, string(data))
	changed := false
	for _, v := range rules {
		id := "val:" + rel + "|" + v.Key
		cur, has := doc.Get(v.Key)
		hash := hashOf(v.Value)
		if rel == OptionsFile && v.Key == packsKey && (v.Mode == ModeForce || v.Mode == ModeOnce && once[id] != hash) {
			if was, _ := doc.Get(incompatibleKey); was != allowPacks(was, v.Value) {
				doc.Set(incompatibleKey, allowPacks(was, v.Value))
				changed = true
			}
			v.Value = enablePacks(cur, v.Value)
		}
		switch v.Mode {
		case ModeForce:
			if !has || cur != v.Value {
				doc.Set(v.Key, v.Value)
				changed = true
			}
		case ModeDefault:
			if !has {
				doc.Set(v.Key, v.Value)
				changed = true
			}
		case ModeOnce:
			if once[id] != hash {
				if !has || cur != v.Value {
					doc.Set(v.Key, v.Value)
					changed = true
				}
				once[id] = hash
				*stChanged = true
			}
		case ModeRemove:
			if has {
				doc.Delete(v.Key)
				changed = true
			}
		}
	}
	if !changed {
		return false, nil
	}
	return true, writeText(dst, doc.String())
}

func writeText(dst, text string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".shaurma-tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// FolderFor — найглибше правило теки для відносного шляху файлу (nil — правила немає).
// Регістр не важливий: для Windows Config/JEI і config/jei це одна тека.
func (r Rules) FolderFor(rel string) *FolderRule {
	rel = strings.ToLower(CleanRel(rel))
	var best *FolderRule
	for i := range r.Folders {
		d := &r.Folders[i]
		if dir := strings.ToLower(d.Path); rel == dir || strings.HasPrefix(rel, dir+"/") {
			if best == nil || len(d.Path) > len(best.Path) {
				best = d
			}
		}
	}
	return best
}

// ShouldClean — чи треба прибрати чужий файл rel (якого немає у збірці).
func (r Rules) ShouldClean(rel string) bool {
	d := r.FolderFor(rel)
	if d == nil || d.Clean != CleanMirror {
		return false
	}
	if d.Pattern == "" {
		return true
	}
	ok, _ := path.Match(strings.ToLower(d.Pattern), strings.ToLower(path.Base(rel)))
	return ok
}

// CleanFolders видаляє з тек із правилом mirror файли, яких немає в keep (відносні шляхи від gameDir).
func CleanFolders(gameDir string, r Rules, keep map[string]bool) []string {
	var removed []string
	for _, d := range r.Folders {
		if d.Clean != CleanMirror {
			continue
		}
		root := filepath.Join(gameDir, filepath.FromSlash(d.Path))
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			relOS, rerr := filepath.Rel(gameDir, p)
			if rerr != nil {
				return nil
			}
			rel := filepath.ToSlash(relOS)
			if keep[strings.ToLower(rel)] || !r.ShouldClean(rel) {
				return nil
			}
			if os.Remove(p) == nil {
				removed = append(removed, rel)
			}
			return nil
		})
	}
	return removed
}
