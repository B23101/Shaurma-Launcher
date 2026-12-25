package multibuild

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	sharedName    = "twoway.json"
	LevelParams   = "params"
	LevelFile     = "file"
	sharedHistory = 20
	MaxMembers    = 16
)

// DefaultExclude — параметри, що залежать від набору модів чи версії гри.
var DefaultExclude = []string{"resourcePacks", "incompatibleResourcePacks", "lastServer", "version"}

type SharedFile struct {
	Level      string            `json:"level"`
	Members    []string          `json:"members"`
	Include    []string          `json:"include,omitempty"` // маски ключів; порожньо — всі
	Exclude    []string          `json:"exclude,omitempty"`
	Generation int               `json:"generation"`
	Current    string            `json:"current"`
	History    []string          `json:"history,omitempty"`
	Base       map[string]string `json:"base"` // який вміст учасник бачив востаннє
	// Conflicts — ключі ("" = увесь файл), які двоє змінили по-різному: ключ → учасники.
	Conflicts map[string][]string `json:"conflicts,omitempty"`
}

type Shared struct {
	Schema int                    `json:"schema"`
	Files  map[string]*SharedFile `json:"files"`
}

func LoadShared(rootDir string) Shared {
	var s Shared
	_ = readState(service(rootDir, sharedName), &s)
	if s.Files == nil {
		s.Files = map[string]*SharedFile{}
	}
	return s
}

func SaveShared(rootDir string, s Shared) error {
	s.Schema = 1
	return writeJSON(service(rootDir, sharedName), s)
}

// Shareable — чи можна зробити файл спільним.
func Shareable(rel string) bool {
	if Forbidden(rel) {
		return false
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".txt", ".toml", ".properties", ".cfg", ".json", ".json5", ".yml", ".yaml", ".conf", ".ini", ".snbt":
		c := Category(rel)
		return c == CatConfig || c == CatOther
	}
	return false
}

// Group — робота зі спільними файлами однієї мультизбірки.
type Group struct {
	Store Store
	Root  string                             // тека гри головної
	Dir   func(member string) (string, bool) // тека гри учасника
	Busy  func(member string) bool           // гра запущена — файли не чіпаємо
}

func readRel(dir, rel string) ([]byte, error) {
	rel, err := CleanRel(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
}

func (f *SharedFile) keyShared(k string) bool {
	match := func(list []string) bool {
		for _, p := range list {
			if ok, _ := path.Match(p, k); ok || p == k {
				return true
			}
		}
		return false
	}
	if match(f.Exclude) {
		return false
	}
	return len(f.Include) == 0 || match(f.Include)
}

// Share робить файл спільним. start — учасник, чия версія береться за початкову.
func (g Group) Share(rel, level string, members []string, start string, include, exclude []string) error {
	rel, err := CleanRel(rel)
	if err != nil {
		return err
	}
	if !Shareable(rel) {
		return errors.New("спільними можуть бути лише текстові налаштування")
	}
	if len(members) < 2 || len(members) > MaxMembers {
		return fmt.Errorf("виберіть від 2 до %d варіантів", MaxMembers)
	}
	if level != LevelParams || !Params(rel) {
		level = LevelFile
	}
	dir, ok := g.Dir(start)
	if !ok {
		return errors.New("варіант не знайдено")
	}
	data, err := readRel(dir, rel)
	if err != nil {
		return fmt.Errorf("у вибраному варіанті немає цього файлу: %w", err)
	}
	for _, m := range members {
		if g.Busy != nil && g.Busy(m) {
			return errors.New("спершу закрийте гру в цих варіантах")
		}
		if _, ok := g.Dir(m); !ok {
			return errors.New("варіант не знайдено")
		}
	}
	sha, err := g.Store.PutBytes(data)
	if err != nil {
		return err
	}
	s := LoadShared(g.Root)
	f := &SharedFile{Level: level, Members: members, Include: include, Exclude: exclude, Current: sha, Generation: 1, Base: map[string]string{}}
	s.Files[rel] = f
	for _, m := range members {
		if err := g.claim(m, rel); err != nil {
			return err
		}
		// Перший запис — повна заміна спільними значеннями; колишня версія йде в історію.
		mdir, _ := g.Dir(m)
		if old, err := readRel(mdir, rel); err == nil && HashBytes(old) != sha {
			h, err := g.Store.PutBytes(old)
			if err != nil {
				return err
			}
			f.History = append(f.History, h)
		}
		if err := g.write(f, rel, m, data); err != nil {
			return err
		}
	}
	return SaveShared(g.Root, s)
}

// Join додає нового учасника до вже спільного файлу: він отримує спільну версію.
func (g Group) Join(rel, member string) error {
	s := LoadShared(g.Root)
	f := s.Files[rel]
	if f == nil || len(f.Members) >= MaxMembers {
		return nil
	}
	data, err := g.Store.Read(f.Current)
	if err != nil {
		return err
	}
	if err := g.claim(member, rel); err != nil {
		return err
	}
	f.Members = addMember(f.Members, member)
	if err := g.write(f, rel, member, data); err != nil {
		return err
	}
	return SaveShared(g.Root, s)
}

// claim прибирає файл з-під звичайного успадкування: для нього діє інший режим.
func (g Group) claim(member, rel string) error {
	dir, ok := g.Dir(member)
	if !ok {
		return nil
	}
	rules, ok := LoadRules(dir)
	if !ok {
		return nil
	}
	for i := range rules.Paths {
		if rules.Paths[i].Path == rel {
			rules.Paths = append(rules.Paths[:i], rules.Paths[i+1:]...)
			break
		}
	}
	rules.Paths = append(rules.Paths, PathRule{Path: rel, Mode: ModeOff})
	lock := LoadLock(dir)
	delete(lock.Files, rel)
	delete(lock.Mine, rel)
	lock.Fingerprint = ""
	if err := saveLock(dir, lock); err != nil {
		return err
	}
	return SaveRules(dir, rules)
}

func (g Group) write(f *SharedFile, rel, member string, shared []byte) error {
	dir, ok := g.Dir(member)
	if !ok {
		return nil
	}
	data := shared
	old, err := readRel(dir, rel)
	if err == nil && f.Level == LevelParams {
		cur := ParamValues(rel, shared)
		set := map[string]string{}
		have := ParamValues(rel, old)
		for k, v := range cur {
			if _, conflict := f.Conflicts[k]; !conflict && f.keyShared(k) && have[k] != v {
				set[k] = v
			}
		}
		data = SetParams(rel, old, set)
	} else if err == nil {
		if _, conflict := f.Conflicts[""]; conflict {
			return nil
		}
	}
	sha, err := g.Store.PutBytes(data)
	if err != nil {
		return err
	}
	if HashBytes(old) != sha || old == nil {
		// Вміст, якого синхронізація ще не бачила, не затирається безслідно.
		if len(old) > 0 && HashBytes(old) != f.Base[member] {
			if err := backupOwn(dir, time.Now().Format("20060102-150405"), rel); err != nil {
				return err
			}
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if err := atomicfile.WriteFile(p, data, 0644); err != nil {
			return err
		}
	}
	f.Base[member] = sha
	return nil
}

func (f *SharedFile) advance(sha string) {
	if sha == f.Current {
		return
	}
	f.History = append(f.History, f.Current)
	if len(f.History) > sharedHistory {
		f.History = f.History[len(f.History)-sharedHistory:]
	}
	f.Current = sha
	f.Generation++
}

func addMember(list []string, m string) []string {
	for _, x := range list {
		if x == m {
			return list
		}
	}
	return append(list, m)
}

// Change — що синхронізація передала іншим.
type Change struct {
	Path   string `json:"path"`
	From   string `json:"from"`
	Params int    `json:"params"`
}

// Sync збирає зміни учасників і роздає спільну версію тим, чия гра не запущена.
func (g Group) Sync() ([]Change, int, error) {
	s := LoadShared(g.Root)
	if len(s.Files) == 0 {
		return nil, 0, nil
	}
	var changes []Change
	conflicts := 0
	rels := make([]string, 0, len(s.Files))
	for rel := range s.Files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		f := s.Files[rel]
		current, err := g.Store.Read(f.Current)
		if err != nil {
			if current, err = g.revive(f, rel); err != nil {
				continue // один зіпсований файл не зупиняє решту
			}
		}
		for _, m := range f.Members {
			dir, ok := g.Dir(m)
			if !ok || (g.Busy != nil && g.Busy(m)) {
				continue
			}
			data, err := readRel(dir, rel)
			if err != nil || HashBytes(data) == f.Base[m] {
				continue
			}
			if len(bytes.TrimSpace(data)) == 0 { // обірваний запис: далі сюди повернеться спільна версія
				f.Base[m] = HashBytes(data)
				continue
			}
			base, err := g.Store.Read(f.Base[m])
			if err != nil {
				base = current
			}
			n := 0
			if f.Level == LevelParams {
				was, mine, cur := ParamValues(rel, base), ParamValues(rel, data), ParamValues(rel, current)
				set := map[string]string{}
				for k, v := range mine {
					old, had := was[k]
					if (had && old == v) || !f.keyShared(k) {
						continue
					}
					now, exists := cur[k]
					switch {
					case exists && now == v:
					case f.Conflicts[k] != nil:
						f.Conflicts[k] = addMember(f.Conflicts[k], m)
					case !exists || (had && now == old):
						set[k] = v
					default: // обидва змінили від однієї бази
						other := ""
						for _, x := range f.Members {
							if d, ok := g.Dir(x); ok && x != m {
								if b, err := readRel(d, rel); err == nil && ParamValues(rel, b)[k] == now {
									other = x
									break
								}
							}
						}
						if f.Conflicts == nil {
							f.Conflicts = map[string][]string{}
						}
						if other != "" {
							f.Conflicts[k] = addMember(f.Conflicts[k], other)
						}
						f.Conflicts[k] = addMember(f.Conflicts[k], m)
						if had { // спільна версія лишає попереднє значення
							set[k] = old
						}
					}
				}
				if len(set) > 0 {
					current = SetParams(rel, current, set)
					n = 0
					for k := range set {
						if f.Conflicts[k] == nil {
							n++
						}
					}
				}
			} else if HashBytes(data) != f.Current {
				if f.Base[m] == f.Current && f.Conflicts[""] == nil {
					current, n = data, 1
				} else {
					if f.Conflicts == nil {
						f.Conflicts = map[string][]string{}
					}
					for _, x := range f.Members {
						if f.Base[x] == f.Current && x != m {
							f.Conflicts[""] = addMember(f.Conflicts[""], x)
							break
						}
					}
					f.Conflicts[""] = addMember(f.Conflicts[""], m)
				}
			}
			sha, err := g.Store.PutBytes(data)
			if err != nil {
				return changes, conflicts, err
			}
			f.Base[m] = sha
			next, err := g.Store.PutBytes(current)
			if err != nil {
				return changes, conflicts, err
			}
			f.advance(next)
			if n > 0 {
				changes = append(changes, Change{Path: rel, From: m, Params: n})
			}
		}
		for _, m := range f.Members {
			if g.Busy != nil && g.Busy(m) {
				continue
			}
			if err := g.write(f, rel, m, current); err != nil {
				return changes, conflicts, err
			}
		}
		conflicts += len(f.Conflicts)
	}
	return changes, conflicts, SaveShared(g.Root, s)
}

// revive відновлює спільну версію, якщо її немає у сховищі: з історії, а далі з файлу першого учасника.
func (g Group) revive(f *SharedFile, rel string) ([]byte, error) {
	for i := len(f.History) - 1; i >= 0; i-- {
		if data, err := g.Store.Read(f.History[i]); err == nil {
			f.Current = f.History[i]
			f.History = f.History[:i]
			return data, nil
		}
	}
	for _, m := range f.Members {
		dir, ok := g.Dir(m)
		if !ok {
			continue
		}
		data, err := readRel(dir, rel)
		if err != nil || len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		sha, err := g.Store.PutBytes(data)
		if err != nil {
			return nil, err
		}
		f.Current, f.History = sha, nil
		return data, nil
	}
	return nil, errors.New("спільну версію втрачено")
}

// DiffRow — одна відмінність між учасниками.
type DiffRow struct {
	Key    string            `json:"key"` // "" — увесь файл
	Values map[string]string `json:"values"`
}

// Diff — конфліктні параметри файлу з поточними значеннями учасників.
func (g Group) Diff(rel string) ([]DiffRow, error) {
	f := LoadShared(g.Root).Files[rel]
	if f == nil {
		return nil, errors.New("файл не є спільним")
	}
	keys := make([]string, 0, len(f.Conflicts))
	for k := range f.Conflicts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := []DiffRow{}
	for _, k := range keys {
		row := DiffRow{Key: k, Values: map[string]string{}}
		for _, m := range f.Conflicts[k] {
			dir, ok := g.Dir(m)
			if !ok {
				continue
			}
			data, err := readRel(dir, rel)
			if err != nil {
				continue
			}
			if k == "" {
				if len(data) > 256<<10 {
					data = data[:256<<10]
				}
				row.Values[m] = string(data)
			} else {
				row.Values[m] = ParamValues(rel, data)[k]
			}
		}
		if len(row.Values) < 2 {
			if data, err := g.Store.Read(f.Current); err == nil {
				if k == "" {
					row.Values["*"] = string(data)
				} else {
					row.Values["*"] = ParamValues(rel, data)[k]
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Resolve застосовує вибір гравця: picks — ключ → чий варіант брати.
func (g Group) Resolve(rel string, picks map[string]string) error {
	s := LoadShared(g.Root)
	f := s.Files[rel]
	if f == nil {
		return errors.New("файл не є спільним")
	}
	for _, m := range f.Members {
		if g.Busy != nil && g.Busy(m) {
			return errors.New("спершу закрийте гру в цих варіантах")
		}
	}
	current, err := g.Store.Read(f.Current)
	if err != nil {
		return err
	}
	set := map[string]string{}
	for k, member := range picks {
		if f.Conflicts[k] == nil {
			continue
		}
		data := current
		if member != "*" {
			dir, ok := g.Dir(member)
			if !ok {
				return errors.New("варіант не знайдено")
			}
			if data, err = readRel(dir, rel); err != nil {
				return err
			}
		}
		if k == "" {
			current = data
		} else {
			set[k] = ParamValues(rel, data)[k]
		}
		delete(f.Conflicts, k)
	}
	current = SetParams(rel, current, set)
	sha, err := g.Store.PutBytes(current)
	if err != nil {
		return err
	}
	f.advance(sha)
	for _, m := range f.Members {
		if err := g.write(f, rel, m, current); err != nil {
			return err
		}
	}
	return SaveShared(g.Root, s)
}

// Undo повертає попередню спільну версію всім учасникам.
func (g Group) Undo(rel string) error {
	s := LoadShared(g.Root)
	f := s.Files[rel]
	if f == nil || len(f.History) == 0 {
		return errors.New("немає попереднього значення")
	}
	for _, m := range f.Members {
		if g.Busy != nil && g.Busy(m) {
			return errors.New("спершу закрийте гру в цих варіантах")
		}
	}
	prev := f.History[len(f.History)-1]
	data, err := g.Store.Read(prev)
	if err != nil {
		return err
	}
	f.History = f.History[:len(f.History)-1]
	f.Current, f.Conflicts = prev, nil
	f.Generation++
	for _, m := range f.Members {
		if err := g.write(f, rel, m, data); err != nil {
			return err
		}
	}
	return SaveShared(g.Root, s)
}

// Unshare припиняє синхронізацію файлу; у кожного лишається своя копія.
func (g Group) Unshare(rel string) error {
	s := LoadShared(g.Root)
	delete(s.Files, rel)
	return SaveShared(g.Root, s)
}

// Forget прибирає учасника з усіх спільних файлів (варіант видалено чи відокремлено).
func Forget(rootDir, member string) error {
	s := LoadShared(rootDir)
	if len(s.Files) == 0 {
		return nil
	}
	for rel, f := range s.Files {
		var keep []string
		for _, m := range f.Members {
			if m != member {
				keep = append(keep, m)
			}
		}
		f.Members = keep
		delete(f.Base, member)
		for k, list := range f.Conflicts {
			var rest []string
			for _, m := range list {
				if m != member {
					rest = append(rest, m)
				}
			}
			if len(rest) < 2 {
				delete(f.Conflicts, k)
			} else {
				f.Conflicts[k] = rest
			}
		}
		if len(f.Members) < 2 {
			delete(s.Files, rel)
		}
	}
	return SaveShared(rootDir, s)
}
