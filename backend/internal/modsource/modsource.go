// Package modsource — «єдине джерело» модів.
package modsource

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/mods"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	KindFile   = "file"
	KindFolder = "folder" // уся тека модів — дзеркало цієї теки
	KindPick   = "pick"   // вибрані моди теки, решта модів збірки не змінюється

	NameMods    = "mods"
	NamePlugins = "plugins"

	disabledSuffix = ".disabled"
)

// Source — одне прикріплене джерело.
type Source struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	FileName string `json:"fileName,omitempty"`
	AddedAt  int64  `json:"addedAt"`
	// Лише для KindPick: зняті з вибору моди, вибрані файли без метаданих і копії, які джерело вже поставило.
	Skip  []string `json:"skip,omitempty"`
	Extra []string `json:"extra,omitempty"`
	Files []string `json:"files,omitempty"`
}

var errNoSource = errors.New("джерело не знайдено")

// Config — усі джерела однієї цілі (збірки/сервера) для однієї теки.
type Config struct {
	Sources []Source `json:"sources"`
}

// state — службовий стан дзеркала теки.
type state struct {
	Managed []string `json:"managed"`
}

// Store — доступ до конфігу однієї цілі.
type Store struct {
	Root string
	Name string
}

func (s Store) name() string {
	if s.Name == "" {
		return NameMods
	}
	return s.Name
}

func (s Store) dir() string          { return filepath.Join(s.Root, ".shaurma") }
func (s Store) configPath() string   { return filepath.Join(s.dir(), s.name()+"-sources.json") }
func (s Store) statePath() string    { return filepath.Join(s.dir(), s.name()+"-sources-state.json") }
func (s Store) preSourceDir() string { return filepath.Join(s.dir(), s.name()+"-before-source") }

// Load читає конфіг; відсутній файл = порожній конфіг.
func (s Store) Load() (Config, error) {
	var cfg Config
	data, err := os.ReadFile(s.configPath())
	if errors.Is(err, os.ErrNotExist) {
		return Config{Sources: []Source{}}, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{Sources: []Source{}}, fmt.Errorf("mod-sources: пошкоджений конфіг: %w", err)
	}
	if cfg.Sources == nil {
		cfg.Sources = []Source{}
	}
	return cfg, nil
}

func (s Store) save(cfg Config) error {
	if cfg.Sources == nil {
		cfg.Sources = []Source{}
	}
	if len(cfg.Sources) == 0 {
		_ = os.Remove(s.configPath())
		return nil
	}
	return atomicfile.WriteJSONAtomic(s.configPath(), cfg)
}

func (s Store) loadState() (state, bool) {
	var st state
	data, err := os.ReadFile(s.statePath())
	if err != nil {
		return st, false
	}
	if json.Unmarshal(data, &st) != nil {
		return state{}, false
	}
	return st, true
}

func (s Store) saveState(st state) error {
	sort.Strings(st.Managed)
	return atomicfile.WriteJSONAtomic(s.statePath(), st)
}

// FolderSource повертає джерело-теку, якщо воно є.
func (c Config) FolderSource() *Source {
	for i := range c.Sources {
		if c.Sources[i].Kind == KindFolder {
			return &c.Sources[i]
		}
	}
	return nil
}

// FileSource шукає джерело окремого мода (файл або вибране з теки) за іменем копії у mods/.
func (c Config) FileSource(fileName string) *Source {
	want := strings.ToLower(strings.TrimSuffix(fileName, disabledSuffix))
	for i := range c.Sources {
		if src := &c.Sources[i]; src.Kind == KindFile && strings.ToLower(src.FileName) == want || src.Kind == KindPick && src.has(want) {
			return &c.Sources[i]
		}
	}
	return nil
}

// Locks — чи заборонено користувачу змінювати цей файл у mods/.
func (c Config) Locks(fileName string) (*Source, bool) {
	if f := c.FolderSource(); f != nil {
		return f, true
	}
	if s := c.FileSource(fileName); s != nil {
		return s, true
	}
	return nil, false
}

func newID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sameDir(a, b string) bool {
	ca, cb := canon(a), canon(b)
	return ca != "" && ca == cb
}

func canon(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		abs = r
	}
	abs = filepath.Clean(abs)
	if filepath.Separator == '\\' {
		abs = strings.ToLower(abs)
	}
	return abs
}

func isInside(child, parent string) bool {
	c, p := canon(child), canon(parent)
	if c == "" || p == "" {
		return false
	}
	rel, err := filepath.Rel(p, c)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// Add прикріплює джерело.
func (s Store) Add(kind, path, modsDir string) (Source, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Source{}, errors.New("не вказано шлях до джерела")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Source{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Source{}, fmt.Errorf("джерело недоступне: %w", err)
	}
	cfg, err := s.Load()
	if err != nil {
		return Source{}, err
	}
	src := Source{ID: newID(), Kind: kind, Path: abs, AddedAt: time.Now().Unix()}

	switch kind {
	case KindFile:
		if info.IsDir() {
			return Source{}, errors.New("оберіть файл .jar, а не теку")
		}
		base := filepath.Base(abs)
		base = strings.TrimSuffix(base, disabledSuffix)
		if !strings.HasSuffix(strings.ToLower(base), ".jar") {
			return Source{}, errors.New("джерелом мода може бути лише файл .jar")
		}
		if cfg.FolderSource() != nil {
			return Source{}, errors.New("уся тека модів уже є джерелом — окремі моди додавати не можна")
		}
		if isInside(abs, modsDir) {
			return Source{}, errors.New("джерело не може лежати в теці модів цієї ж збірки")
		}
		src.FileName = base
		if cfg.FileSource(base) != nil {
			return Source{}, fmt.Errorf("мод %s уже прикріплений до джерела", base)
		}
	case KindPick:
		if !info.IsDir() {
			return Source{}, errors.New("оберіть теку, а не файл")
		}
		if cfg.FolderSource() != nil {
			return Source{}, errors.New("уся тека модів уже є джерелом — окремі моди додавати не можна")
		}
		if sameDir(abs, modsDir) || isInside(abs, modsDir) {
			return Source{}, errors.New("джерело не може лежати в теці модів цієї ж збірки")
		}
		for _, x := range cfg.Sources {
			if x.Kind == KindPick && sameDir(x.Path, abs) {
				return Source{}, errors.New("цю теку вже прикріплено: змініть вибір модів у ній")
			}
		}
	case KindFolder:
		if !info.IsDir() {
			return Source{}, errors.New("оберіть теку, а не файл")
		}
		if len(cfg.Sources) > 0 {
			return Source{}, errors.New("спершу відкріпіть наявні джерела: тека модів може бути лише єдиним джерелом")
		}
		if sameDir(abs, modsDir) || isInside(modsDir, abs) || isInside(abs, modsDir) {
			return Source{}, errors.New("тека-джерело не може збігатися з текою модів цієї ж збірки або вкладатися в неї")
		}
	default:
		return Source{}, fmt.Errorf("невідомий вид джерела: %q", kind)
	}

	cfg.Sources = append(cfg.Sources, src)
	if err := s.save(cfg); err != nil {
		return Source{}, err
	}
	return src, nil
}

// Remove відкріплює джерело.
func (s Store) Remove(id, modsDir string) error { return s.Detach(id, modsDir, false) }

// Detach відкріплює джерело. live — гра чи сервер працює: копія файлового джерела видалиться після зупинки.
func (s Store) Detach(id, modsDir string, live bool) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	out := cfg.Sources[:0:0]
	found := false
	for _, x := range cfg.Sources {
		if x.ID == id {
			found = true
			switch x.Kind {
			case KindFolder:
				_ = os.Remove(s.statePath())
			case KindFile:
				if err := s.dropCopy(modsDir, x.FileName, live); err != nil {
					return err
				}
			case KindPick:
				for _, n := range x.Files {
					if err := s.dropCopy(modsDir, n, live); err != nil {
						return err
					}
				}
			}
			forget(x)
			continue
		}
		out = append(out, x)
	}
	if !found {
		return errNoSource
	}
	cfg.Sources = out
	return s.save(cfg)
}

// removeCopy видаляє з modsDir копію, яку поставило файлове джерело.
func removeCopy(modsDir, fileName string) error {
	name := filepath.Base(fileName)
	if modsDir == "" || fileName == "" || name == "." || name == string(filepath.Separator) {
		return nil
	}
	for _, n := range []string{name, name + disabledSuffix} {
		if err := os.Remove(filepath.Join(modsDir, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s: %w", n, err)
		}
	}
	return nil
}

// Progress — стан для візуального прогресу.
type Progress struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	File    string `json:"file"`
	Action  string `json:"action"`
	Percent int    `json:"percent"`
}

// Missing — джерело, якого немає на диску.
type Missing struct {
	SourceID string `json:"sourceId"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	FileName string `json:"fileName,omitempty"`
}

// Result — підсумок синхронізації.
type Result struct {
	Checked  int       `json:"checked"`
	Copied   int       `json:"copied"`
	Restored int       `json:"restored"`
	Removed  int       `json:"removed"`
	Moved    int       `json:"moved"`
	Deferred int       `json:"deferred"` // зміни, що чекають зупинки гри
	Missing  []Missing `json:"missing"`
	Errors   []string  `json:"errors"`
}

// Changed — чи змінився вміст mods/.
func (r Result) Changed() bool { return r.Copied+r.Restored+r.Removed+r.Moved > 0 }

var (
	reportedMu sync.Mutex
	reported   = map[string]bool{}
)

func reportKey(m Missing) string { return m.SourceID + "|" + m.Path }

// firstReport — true лише при першому повідомленні про це зниклий джерело за час роботи лаунчера.
func firstReport(m Missing) bool {
	reportedMu.Lock()
	defer reportedMu.Unlock()
	k := reportKey(m)
	if reported[k] {
		return false
	}
	reported[k] = true
	return true
}

func forget(x Source) {
	reportedMu.Lock()
	defer reportedMu.Unlock()
	delete(reported, x.ID+"|"+x.Path)
}

// ResetReported скидає «вже повідомлено» (для тестів і ручного оновлення).
func ResetReported() {
	reportedMu.Lock()
	defer reportedMu.Unlock()
	reported = map[string]bool{}
}

type item struct {
	name string
	src  string
}

// Sync приводить modsDir у відповідність до джерел.
func (s Store) Sync(modsDir string, progress func(Progress)) (Result, error) {
	return s.sync(modsDir, progress, false)
}

// SyncLive — синхронізація під час роботи гри чи сервера: лише додає нові файли.
// Наявні файли відкриті процесом, тож їх оновить і прибере наступний Sync.
func (s Store) SyncLive(modsDir string, progress func(Progress)) (Result, error) {
	return s.sync(modsDir, progress, true)
}

func (s Store) sync(modsDir string, progress func(Progress), live bool) (Result, error) {
	res := Result{Missing: []Missing{}, Errors: []string{}}
	cfg, err := s.Load()
	if err != nil {
		return res, err
	}
	if len(cfg.Sources) == 0 {
		return res, nil
	}
	if err := os.MkdirAll(modsDir, 0o755); err != nil {
		return res, err
	}

	var items []item
	var removals []string
	var folder *Source
	picked := map[string][]string{}

	for i := range cfg.Sources {
		src := cfg.Sources[i]
		switch src.Kind {
		case KindFile:
			m := Missing{SourceID: src.ID, Kind: src.Kind, Path: src.Path, FileName: src.FileName}
			if _, err := os.Stat(src.Path); err != nil {
				if firstReport(m) {
					res.Missing = append(res.Missing, m)
				}
				continue
			}
			forget(src)
			items = append(items, item{name: src.FileName, src: src.Path})
		case KindPick:
			m := Missing{SourceID: src.ID, Kind: src.Kind, Path: src.Path}
			list, err := Candidates(src.Path, src.Skip, src.Extra)
			if err != nil {
				if firstReport(m) {
					res.Missing = append(res.Missing, m)
				}
				continue
			}
			forget(src)
			names := []string{}
			for _, c := range list {
				// Файл саме перезаписується збиранням мода: наявна копія лишається до наступного разу.
				if c.Status == mods.JarBroken && src.has(c.FileName) {
					names = append(names, c.FileName)
					continue
				}
				if c.Use {
					names = append(names, c.FileName)
					items = append(items, item{name: c.FileName, src: filepath.Join(src.Path, c.FileName)})
				}
			}
			for _, old := range src.Files {
				if !(Source{Files: names}).has(old) {
					if live { // копію тримає гра: зникне після зупинки
						if err := s.Postpone(modsDir, old, PendingRemove); err != nil {
							return res, err
						}
						res.Deferred++
					} else {
						removals = append(removals, old)
					}
				}
			}
			picked[src.ID] = names
		case KindFolder:
			m := Missing{SourceID: src.ID, Kind: src.Kind, Path: src.Path}
			entries, err := os.ReadDir(src.Path)
			if err != nil {
				if firstReport(m) {
					res.Missing = append(res.Missing, m)
				}
				continue
			}
			forget(src)
			folder = &cfg.Sources[i]
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				n := e.Name()
				ln := strings.ToLower(n)
				// Вимкнені моди теки-джерела не копіюються.
				if strings.HasSuffix(ln, ".jar") {
					items = append(items, item{name: n, src: filepath.Join(src.Path, n)})
				}
			}
		}
	}

	if err := s.keepWanted(items); err != nil {
		return res, err
	}

	// Під час гри стан дзеркала не змінюється: за ним Sync знайде файли, які треба прибрати.
	if folder != nil && !live {
		want := map[string]bool{}
		for _, it := range items {
			want[strings.ToLower(it.name)] = true
			want[strings.ToLower(it.name)+disabledSuffix] = true
		}
		st, had := s.loadState()
		if !had {
			removals = append(removals, s.moveForeign(modsDir, want, &res)...)
		} else {
			for _, n := range st.Managed {
				if !want[strings.ToLower(n)] {
					removals = append(removals, n)
				}
			}
		}
		defer func(names []string) {
			_ = s.saveState(state{Managed: names})
		}(namesOf(items))
	}

	// Файл, який дає інше джерело, не прибирається.
	if folder == nil && len(removals) > 0 {
		wanted := Source{Files: namesOf(items)}
		removals = slices.DeleteFunc(removals, wanted.has)
	}
	if len(picked) > 0 {
		for i := range cfg.Sources {
			if names, ok := picked[cfg.Sources[i].ID]; ok {
				cfg.Sources[i].Files = names
			}
		}
		if err := s.save(cfg); err != nil {
			return res, err
		}
	}

	total := len(items) + len(removals)
	done := 0
	report := func(file, action string) {
		if progress == nil {
			return
		}
		pct := 100
		if total > 0 {
			pct = done * 100 / total
		}
		progress(Progress{Done: done, Total: total, File: file, Action: action, Percent: pct})
	}
	report("", "check")

	for _, it := range items {
		res.Checked++
		dst := filepath.Join(modsDir, it.name)
		action, err := syncOne(it.src, dst, it.name, live, report)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", it.name, err))
		} else {
			switch action {
			case actUpdated:
				res.Copied++
			case actRestored:
				res.Restored++
			case actDeferred:
				res.Deferred++
			}
		}
		done++
		report(it.name, "check")
	}

	for _, n := range removals {
		report(n, "remove")
		if err := removeCopy(modsDir, n); err != nil {
			res.Errors = append(res.Errors, err.Error())
		} else {
			res.Removed++
		}
		done++
		report(n, "remove")
	}
	return res, nil
}

// Wanted — що джерела поклали б у mods прямо зараз: назва -> файл джерела, і назви, які вони прибрали б.
// Сама тека модів не змінюється.
func (s Store) Wanted() (fresh map[string]string, gone []string) {
	cfg, err := s.Load()
	if err != nil {
		return nil, nil
	}
	fresh = map[string]string{}
	low := map[string]bool{}
	add := func(name, src string) { fresh[name], low[strings.ToLower(name)] = src, true }
	folder := false
	var picked []string
	for _, src := range cfg.Sources {
		if src.Kind == KindFile {
			if st, err := os.Stat(src.Path); err == nil && st.Mode().IsRegular() {
				add(src.FileName, src.Path)
			}
			continue
		}
		if src.Kind == KindPick {
			list, err := Candidates(src.Path, src.Skip, src.Extra)
			if err != nil {
				continue
			}
			for _, c := range list {
				if c.Use {
					add(c.FileName, filepath.Join(src.Path, c.FileName))
				}
			}
			picked = append(picked, src.Files...)
			continue
		}
		entries, err := os.ReadDir(src.Path)
		if err != nil {
			continue
		}
		folder = true
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
				add(e.Name(), filepath.Join(src.Path, e.Name()))
			}
		}
	}
	if folder {
		st, _ := s.loadState()
		for _, n := range st.Managed {
			if !low[strings.ToLower(n)] {
				gone = append(gone, n)
			}
		}
	}
	for _, n := range picked {
		if !low[strings.ToLower(n)] {
			gone = append(gone, n)
		}
	}
	return fresh, gone
}

func namesOf(items []item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.name)
	}
	return out
}

// moveForeign відкладає у <root>/.shaurma/<name>-before-source/ jar-файли з modsDir, яких немає в джерелі.
func (s Store) moveForeign(modsDir string, want map[string]bool, res *Result) []string {
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil
	}
	dest := filepath.Join(s.preSourceDir(), time.Now().Format("20060102-150405"))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ln := strings.ToLower(e.Name())
		if !(strings.HasSuffix(ln, ".jar") || strings.HasSuffix(ln, ".jar.disabled")) {
			continue
		}
		if want[ln] {
			continue
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			res.Errors = append(res.Errors, err.Error())
			return nil
		}
		if err := moveFile(filepath.Join(modsDir, e.Name()), filepath.Join(dest, e.Name())); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", e.Name(), err))
			continue
		}
		res.Moved++
	}
	return nil
}

const (
	actNone     = 0
	actUpdated  = 1
	actRestored = 2
	actDeferred = 3
)

func syncOne(src, dst, name string, live bool, report func(string, string)) (int, error) {
	// Гравець тимчасово вимкнув мод із джерела: оновлюємо вимкнену копію і лишаємо її вимкненою.
	disabled := dst + disabledSuffix
	if !strings.HasSuffix(strings.ToLower(name), disabledSuffix) {
		if _, err := os.Stat(disabled); err == nil {
			if _, err := os.Stat(dst); err == nil {
				if !live {
					_ = os.Remove(disabled)
				}
			} else {
				dst = disabled
			}
		}
	}

	dInfo, dErr := os.Stat(dst)
	sInfo, sErr := os.Stat(src)
	if sErr != nil {
		return actNone, sErr
	}
	missing := dErr != nil
	if !missing {
		if dInfo.Size() == sInfo.Size() {
			same, err := sameContent(src, dst)
			if err != nil {
				return actNone, err
			}
			if same {
				return actNone, nil
			}
		}
	}
	if live && !missing {
		return actDeferred, nil
	}
	report(name, "copy")
	if err := copyAtomic(src, dst); err != nil {
		return actNone, err
	}
	if missing {
		return actRestored, nil
	}
	return actUpdated, nil
}

type hashKey struct {
	path  string
	size  int64
	mtime int64
}

var (
	hashMu    sync.Mutex
	hashCache = map[hashKey]string{}
)

// Sha256 — хеш файлу з кешем за (шлях, розмір, mtime): незмінені файли не перечитуються при кожному запуску.
func Sha256(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	k := hashKey{path, info.Size(), info.ModTime().UnixNano()}
	hashMu.Lock()
	if h, ok := hashCache[k]; ok {
		hashMu.Unlock()
		return h, nil
	}
	hashMu.Unlock()
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	hashMu.Lock()
	if len(hashCache) > 4096 {
		hashCache = map[hashKey]string{}
	}
	hashCache[k] = sum
	hashMu.Unlock()
	return sum, nil
}

func sameContent(a, b string) (bool, error) {
	ha, err := Sha256(a)
	if err != nil {
		return false, err
	}
	hb, err := Sha256(b)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

func copyAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".shaurma-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyAtomic(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

// SourceView — джерело + чи існує воно зараз на диску.
type SourceView struct {
	Source
	Missing bool     `json:"missing"`
	Title   string   `json:"title,omitempty"`
	Version string   `json:"version,omitempty"`
	Icon    string   `json:"icon,omitempty"`
	Problem string   `json:"problem,omitempty"` // файл є, але гра його не запустить: sources або broken
	Starred bool     `json:"starred"`
	Loaders []string `json:"loaders,omitempty"`
}

// View — усе, що потрібно UI менеджера модів.
type View struct {
	Sources    []SourceView `json:"sources"`
	Removing   []string     `json:"removing"` // файли, що видаляться після зупинки гри
	Locked     bool         `json:"locked"`
	FolderPath string       `json:"folderPath,omitempty"`
}

// View читає конфіг і перевіряє наявність джерел.
func (s Store) View() (View, error) {
	cfg, err := s.Load()
	v := View{Sources: []SourceView{}, Removing: []string{}}
	for _, x := range s.loadPending() {
		if x.Action == PendingRemove {
			v.Removing = append(v.Removing, x.Name)
		}
	}
	if err != nil {
		return v, err
	}
	for _, src := range cfg.Sources {
		_, statErr := os.Stat(src.Path)
		sv := SourceView{Source: src, Missing: statErr != nil}
		if src.Kind == KindFile && statErr == nil {
			info := mods.InspectJar(src.Path)
			sv.Title, sv.Version, sv.Icon, sv.Loaders = info.Name, info.Version, info.Icon, info.Loaders
			if info.Status == mods.JarSources || info.Status == mods.JarBroken {
				sv.Problem = info.Status
			}
		}
		v.Sources = append(v.Sources, sv)
	}
	if f := cfg.FolderSource(); f != nil {
		v.Locked = true
		v.FolderPath = f.Path
	}
	return v, nil
}

// LockedErr повертає помилку, якщо ручна зміна fileName заборонена джерелом.
func (s Store) LockedErr(fileName string) error {
	cfg, err := s.Load()
	if err != nil {
		return nil
	}
	if f := cfg.FolderSource(); f != nil {
		return fmt.Errorf("усі моди беруться з теки-джерела %s — змінювати їх тут не можна; відкріпіть джерело, щоб редагувати", f.Path)
	}
	if fileName == "" {
		return nil
	}
	if src := cfg.FileSource(fileName); src != nil {
		return fmt.Errorf("мод %s походить з джерела %s — його оновлює джерело; кнопка видалення відкріпить його", baseName(fileName), src.Path)
	}
	return nil
}

// UnlinkByFile відкріплює файлове джерело, чия копія в modsDir має ім'я fileName (і прибирає копію).
// Повертає false, якщо такого джерела немає.
func (s Store) UnlinkByFile(fileName, modsDir string, live bool) (bool, error) {
	cfg, err := s.Load()
	if err != nil {
		return false, err
	}
	src := cfg.FileSource(fileName)
	if src == nil {
		return false, nil
	}
	if src.Kind == KindPick {
		return true, s.dropPicked(*src, fileName, modsDir, live)
	}
	return true, s.Detach(src.ID, modsDir, live)
}

// Annotation — позначка для рядка списку модів.
type Annotation struct {
	Kind    string
	Path    string
	Missing bool
}

// Annotate повертає позначку для файлу mods/ (nil — файл звичайний).
func (s Store) Annotate(cfg Config, fileName string) *Annotation {
	src, ok := cfg.Locks(fileName)
	if !ok {
		return nil
	}
	a := Annotation{Kind: src.Kind, Path: src.Path}
	if src.Kind == KindPick {
		a.Kind, a.Path = KindFile, src.Original(fileName)
	}
	_, err := os.Stat(a.Path)
	a.Missing = err != nil
	return &a
}

// SamePath — чи два шляхи вказують на одну теку/файл (з урахуванням символічних посилань і регістру на Windows).
func SamePath(a, b string) bool { return sameDir(a, b) }
