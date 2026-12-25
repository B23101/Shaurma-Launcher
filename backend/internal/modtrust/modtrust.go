// Package modtrust вирішує, які файли модів відомі, а які варто показати гравцеві перед встановленням.
//
// Відомим є файл, який: є на Modrinth чи CurseForge; зібраний на цьому ПК (лежить у build/libs проєкту);
// прикріплений гравцем як джерело модів; позначений гравцем як довірений. Усе звіряється за вмістом, а не за назвою.
package modtrust

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/fsutil"
)

// Чому файл відомий.
const (
	ReasonModrinth   = "modrinth"
	ReasonCurseForge = "curseforge"
	ReasonBuilt      = "built"
	ReasonSource     = "source"
	ReasonUser       = "user"
)

const (
	maxFiles     = 5000
	maxFolders   = 64
	maxWalk      = 60000
	unknownRetry = 24 * time.Hour
)

// File — файл, який перевіряємо. Path потрібен для відбитка CurseForge і перевірки «зібрано тут».
type File struct {
	Name string `json:"name"`
	Path string `json:"-"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
}

// Entry — рішення про один файл.
type Entry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

type data struct {
	Files   map[string]Entry `json:"files"`   // sha1 → чому відомий
	Unknown map[string]int64 `json:"unknown"` // sha1 → коли востаннє не знайшли ніде
	Folders []string         `json:"folders"` // теки проєктів гравця
	Sources []string         `json:"sources"` // шляхи, які гравець прикріпив як джерела модів
}

// Lookup шукає файли в каталозі й повертає множину знайдених sha1.
type Lookup func([]File) (map[string]bool, error)

// Store — сховище довіри на цьому ПК. Воно лежить поза збірками, тож чужа збірка не може принести свої дозволи.
type Store struct {
	mu   sync.Mutex
	path string
	d    data
	now  func() time.Time
}

// Open читає сховище. fresh=true, якщо файлу ще не було.
func Open(path string) (s *Store, fresh bool) {
	s = &Store{path: path, now: time.Now}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &s.d) != nil {
		s.d = data{}
		fresh = os.IsNotExist(err)
	}
	if s.d.Files == nil {
		s.d.Files = map[string]Entry{}
	}
	if s.d.Unknown == nil {
		s.d.Unknown = map[string]int64{}
	}
	return s, fresh
}

func (s *Store) saveLocked() error { return atomicfile.WriteJSONAtomic(s.path, s.d) }

func canon(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func (s *Store) markLocked(f File, reason string) {
	if f.SHA1 == "" {
		return
	}
	if len(s.d.Files) >= maxFiles {
		s.trimLocked()
	}
	s.d.Files[f.SHA1] = Entry{Name: f.Name, Reason: reason, At: s.now().UnixMilli()}
	delete(s.d.Unknown, f.SHA1)
}

// trimLocked прибирає найстаріші записи каталогів: їх завжди можна перевірити знову. Рішення гравця лишаються.
func (s *Store) trimLocked() {
	var keys []string
	for k, e := range s.d.Files {
		if e.Reason == ReasonModrinth || e.Reason == ReasonCurseForge {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return s.d.Files[keys[i]].At < s.d.Files[keys[j]].At })
	for _, k := range keys[:min(len(keys), maxFiles/5)] {
		delete(s.d.Files, k)
	}
}

// Trust позначає файли довіреними за рішенням гравця.
func (s *Store) Trust(files []File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range files {
		f.SHA1 = strings.ToLower(f.SHA1)
		if len(f.SHA1) == 40 {
			s.markLocked(f, ReasonUser)
		}
	}
	return s.saveLocked()
}

// Untrust скасовує рішення гравця щодо файлу.
func (s *Store) Untrust(sha1 string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Files[sha1].Reason == ReasonUser {
		delete(s.d.Files, sha1)
	}
	return s.saveLocked()
}

// AddFolder додає теку проєктів гравця.
func (s *Store) AddFolder(dir string) error {
	dir = canon(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.d.Folders {
		if strings.EqualFold(f, dir) {
			return nil
		}
	}
	if len(s.d.Folders) < maxFolders {
		s.d.Folders = append(s.d.Folders, dir)
	}
	s.d.Unknown = map[string]int64{}
	return s.saveLocked()
}

// RemoveFolder прибирає теку проєктів разом із довірою, яку вона дала.
func (s *Store) RemoveFolder(dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.d.Folders[:0]
	for _, f := range s.d.Folders {
		if !strings.EqualFold(f, dir) {
			kept = append(kept, f)
		}
	}
	s.d.Folders = kept
	for k, e := range s.d.Files {
		if e.Reason == ReasonBuilt {
			delete(s.d.Files, k)
		}
	}
	return s.saveLocked()
}

// AddSource запам'ятовує шлях, який гравець сам прикріпив як джерело модів.
func (s *Store) AddSource(path string) error {
	path = canon(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.d.Sources {
		if strings.EqualFold(x, path) {
			return nil
		}
	}
	s.d.Sources = append(s.d.Sources, path)
	return s.saveLocked()
}

// HasSource — чи прикріплював гравець це джерело на цьому ПК.
func (s *Store) HasSource(path string) bool {
	path = canon(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.d.Sources {
		if strings.EqualFold(x, path) {
			return true
		}
	}
	return false
}

// View — вміст сховища для налаштувань.
type View struct {
	Folders []string      `json:"folders"`
	Files   []TrustedFile `json:"files"`
}

// TrustedFile — файл, якому довіряє гравець.
type TrustedFile struct {
	SHA1 string `json:"sha1"`
	Name string `json:"name"`
	At   int64  `json:"at"`
}

// View повертає теки й файли, яким довіряє гравець.
func (s *Store) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Folders: append([]string{}, s.d.Folders...), Files: []TrustedFile{}}
	for k, e := range s.d.Files {
		if e.Reason == ReasonUser {
			v.Files = append(v.Files, TrustedFile{k, e.Name, e.At})
		}
	}
	sort.Slice(v.Files, func(i, j int) bool { return v.Files[i].At > v.Files[j].At })
	return v
}

// projectOf повертає корінь проєкту, якщо файл лежить там, куди збирач кладе готові jar:
// <проєкт>/…/build/libs/x.jar (Gradle) чи <проєкт>/target/x.jar (Maven).
func projectOf(path string) string {
	dir := filepath.Dir(path)
	var module string
	switch {
	case strings.EqualFold(filepath.Base(dir), "libs") && strings.EqualFold(filepath.Base(filepath.Dir(dir)), "build"):
		module = filepath.Dir(filepath.Dir(dir))
	case strings.EqualFold(filepath.Base(dir), "target"):
		module = filepath.Dir(dir)
		if exists(module, "pom.xml") && exists(dir, "classes") {
			return module
		}
		return ""
	default:
		return ""
	}
	// Тека build/tmp з'являється лише після справжньої збірки, а не після розпакування чужих сирців.
	if exists(module, "build", "tmp") && (exists(module, "build.gradle") || exists(module, "build.gradle.kts")) {
		return module
	}
	return ""
}

func exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

// builtHere — sha1 файлів, які збігаються з jar, зібраними в теках проєктів гравця.
func builtHere(folders []string, want []File) map[string]bool {
	out := map[string]bool{}
	bySize := map[int64]bool{}
	for _, f := range want {
		bySize[f.Size] = true
	}
	seen := 0
	for _, root := range folders {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if seen++; seen > maxWalk {
				return filepath.SkipAll
			}
			if d.IsDir() {
				switch strings.ToLower(d.Name()) {
				case ".git", ".gradle", ".idea", "node_modules", "classes", "generated", "run", "src":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(p), ".jar") || projectOf(p) == "" {
				return nil
			}
			if fi, err := d.Info(); err != nil || !bySize[fi.Size()] {
				return nil
			}
			if h, err := fsutil.SHA1File(p); err == nil {
				out[strings.ToLower(h)] = true
			}
			return nil
		})
	}
	return out
}

// Result — підсумок перевірки.
type Result struct {
	Unknown []File `json:"unknown"`
	// Complete=false: каталоги не відповіли, тож частина файлів може бути насправді відомою.
	Complete bool `json:"complete"`
}

// Check повертає файли, яких немає серед відомих.
func (s *Store) Check(files []File, modrinth, curseforge Lookup) Result {
	res := Result{Unknown: []File{}, Complete: true}
	s.mu.Lock()
	folders := append([]string{}, s.d.Folders...)
	var rest []File
	seen := map[string]bool{}
	recentlyUnknown := map[string]bool{}
	for _, f := range files {
		f.SHA1 = strings.ToLower(f.SHA1)
		if seen[f.SHA1] && f.SHA1 != "" {
			continue
		}
		seen[f.SHA1] = true
		if _, ok := s.d.Files[f.SHA1]; ok && f.SHA1 != "" {
			continue
		}
		if at := s.d.Unknown[f.SHA1]; at > 0 && s.now().Sub(time.UnixMilli(at)) < unknownRetry {
			recentlyUnknown[f.SHA1] = true
		}
		rest = append(rest, f)
	}
	s.mu.Unlock()
	if len(rest) == 0 {
		return res
	}

	known := map[string]string{}
	var learned []string
	for _, f := range rest {
		if f.Path != "" {
			if root := projectOf(f.Path); root != "" {
				known[f.SHA1] = ReasonBuilt
				learned = append(learned, root)
			}
		}
	}
	for h := range builtHere(folders, rest) {
		known[h] = ReasonBuilt
	}
	ask := func(look Lookup, reason string) {
		var todo []File
		for _, f := range rest {
			if known[f.SHA1] == "" && f.SHA1 != "" && !recentlyUnknown[f.SHA1] {
				todo = append(todo, f)
			}
		}
		if len(todo) == 0 {
			return
		}
		if look == nil {
			return
		}
		found, err := look(todo)
		if err != nil {
			res.Complete = false
		}
		for h := range found {
			known[strings.ToLower(h)] = reason
		}
	}
	ask(modrinth, ReasonModrinth)
	ask(curseforge, ReasonCurseForge)

	s.mu.Lock()
	for _, f := range rest {
		if r := known[f.SHA1]; r != "" {
			s.markLocked(f, r)
			continue
		}
		res.Unknown = append(res.Unknown, f)
		if res.Complete && f.SHA1 != "" && !recentlyUnknown[f.SHA1] {
			s.d.Unknown[f.SHA1] = s.now().UnixMilli()
		}
	}
	_ = s.saveLocked()
	s.mu.Unlock()
	for _, dir := range learned { // наступні збірки цього проєкту впізнаються навіть після ручного копіювання
		_ = s.AddFolder(dir)
	}
	return res
}
