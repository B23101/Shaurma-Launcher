// Package packsync тримає однаковими налаштування, сервери, ресурспаки та інше в кількох збірках одного ПК.
//
// Збірки об'єднано в групи. У групи є спільний стан: набір пар «ключ → значення», де значення — текст або хеш файлу
// у сховищі. Для кожної збірки зберігається база — те, що вона мала після останньої синхронізації. Порівняння
// «база → збірка» показує, що змінив гравець саме в цій збірці, і лише це переноситься у спільний стан.
package packsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Що можна синхронізувати.
const (
	KindOptions       = "options"       // налаштування гри
	KindKeys          = "keys"          // клавіші
	KindServers       = "servers"       // список серверів
	KindResourcePacks = "resourcepacks" // файли ресурспаків
	KindShaderPacks   = "shaderpacks"
	KindDataPacks     = "datapacks"
	KindCommands      = "commands"    // історія команд у чаті
	KindHotbars       = "hotbars"     // збережені панелі креативу
	KindScreenshots   = "screenshots" // скриншоти
	KindConfigs       = "configs"     // вибрані файли налаштувань модів
)

// Kinds — усі види в порядку показу.
var Kinds = []string{KindOptions, KindKeys, KindServers, KindResourcePacks, KindShaderPacks, KindDataPacks, KindCommands, KindHotbars, KindScreenshots, KindConfigs}

// fileKinds — види, що складаються з файлів у теці з такою самою назвою, і їхні розширення.
var fileKinds = map[string][]string{
	KindResourcePacks: {".zip"},
	KindShaderPacks:   {".zip"},
	KindDataPacks:     {".zip", ".jar"},
	KindScreenshots:   {".png"},
}

const (
	maxGroups  = 20
	maxHistory = 30
	maxConfigs = 100
)

// Group — набір збірок зі спільними налаштуваннями.
type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kinds   []string `json:"kinds"`
	Packs   []string `json:"packs"`
	Configs []string `json:"configs,omitempty"` // шляхи відносно теки гри, напр. config/sodium-options.json
}

func (g Group) has(kind string) bool {
	for _, k := range g.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Pack — збірка, яку синхронізуємо.
type Pack struct {
	ID, Name, GameDir, MC string
	// SettingsOnly: файли збірки перевіряє її власний сервер, тож синхронізуються лише налаштування гри й сервери.
	SettingsOnly bool
}

// values — вміст одного виду: ключ → значення (текст або хеш файлу в сховищі).
type values map[string]string

type groupState struct {
	Rev   int               `json:"rev"`
	Data  map[string]values `json:"data"`
	Order []string          `json:"order,omitempty"` // порядок серверів
}

func (s groupState) clone() groupState {
	c := groupState{Rev: s.Rev, Data: map[string]values{}, Order: append([]string{}, s.Order...)}
	for k, v := range s.Data {
		m := values{}
		for a, b := range v {
			m[a] = b
		}
		c.Data[k] = m
	}
	return c
}

// Change — одна зміна для журналу.
type Change struct {
	Kind   string `json:"kind"`
	Item   string `json:"item"`
	Action string `json:"action"` // add | change | remove
}

// Entry — крок історії: стан до змін і хто їх зробив.
type Entry struct {
	Rev      int        `json:"rev"`
	At       int64      `json:"at"`
	PackID   string     `json:"packId,omitempty"`
	PackName string     `json:"packName,omitempty"`
	Undo     bool       `json:"undo,omitempty"`
	Changes  []Change   `json:"changes"`
	Total    int        `json:"total"`
	Before   groupState `json:"before"`
}

type stamp struct {
	Hash string `json:"h"`
	Size int64  `json:"s"`
	Mod  int64  `json:"m"`
}

type packBase struct {
	Group  string            `json:"group"`
	Data   map[string]values `json:"data"`
	Stamps map[string]stamp  `json:"stamps,omitempty"` // відносний шлях → відбиток, щоб не перечитувати великі файли
}

// Store — синхронізація на диску.
type Store struct {
	mu   sync.Mutex
	root string
	now  func() time.Time
}

// New: root — тека даних синхронізації.
func New(root string) *Store { return &Store{root: root, now: time.Now} }

var safeID = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

func (s *Store) groupsPath() string { return filepath.Join(s.root, "groups.json") }
func (s *Store) statePath(group string) string {
	return filepath.Join(s.root, "state", group+".json")
}
func (s *Store) historyPath(group string) string {
	return filepath.Join(s.root, "history", group+".json")
}
func (s *Store) basePath(pack string) string {
	sum := sha256.Sum256([]byte(pack))
	return filepath.Join(s.root, "base", hex.EncodeToString(sum[:12])+".json")
}
func (s *Store) blobPath(hash string) string {
	return filepath.Join(s.root, "blobs", hash[:2], hash)
}

func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(data, v) == nil
}

// Groups повертає групи.
func (s *Store) Groups() []Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groups()
}

func (s *Store) groups() []Group {
	g := []Group{}
	readJSON(s.groupsPath(), &g)
	for i := range g {
		if g[i].Kinds == nil {
			g[i].Kinds = []string{}
		}
		if g[i].Packs == nil {
			g[i].Packs = []string{}
		}
	}
	return g
}

// CleanConfigPath перевіряє шлях до файлу налаштувань мода: лише всередині config/ чи в корені теки гри.
func CleanConfigPath(p string) (string, bool) {
	p = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"), "/")
	if p == "" || len(p) > 300 || strings.ContainsAny(p, ":*?\"<>|\x00") {
		return "", false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	if !strings.HasPrefix(p, "config/") {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".json", ".json5", ".toml", ".cfg", ".properties", ".txt", ".yml", ".yaml", ".conf", ".ini", ".snbt":
		return p, true
	}
	return "", false
}

// SaveGroups зберігає групи. Збірка може бути лише в одній групі.
func (s *Store) SaveGroups(in []Group) ([]Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Group{}
	ids, used := map[string]bool{}, map[string]bool{}
	for _, g := range in {
		g.Name = strings.Join(strings.Fields(g.Name), " ")
		if !safeID.MatchString(g.ID) || ids[g.ID] {
			return nil, errors.New("некоректна група синхронізації")
		}
		if g.Name == "" {
			return nil, errors.New("вкажіть назву групи")
		}
		if r := []rune(g.Name); len(r) > 60 {
			g.Name = string(r[:60])
		}
		if len(out) >= maxGroups {
			return nil, fmt.Errorf("груп може бути не більше %d", maxGroups)
		}
		ids[g.ID] = true
		want := g
		g.Kinds, g.Packs, g.Configs = []string{}, []string{}, nil
		for _, k := range Kinds {
			if want.has(k) {
				g.Kinds = append(g.Kinds, k)
			}
		}
		for _, p := range want.Packs {
			if p != "" && !used[p] {
				used[p] = true
				g.Packs = append(g.Packs, p)
			}
		}
		seen := map[string]bool{}
		for _, c := range want.Configs {
			if c, ok := CleanConfigPath(c); ok && !seen[c] && len(g.Configs) < maxConfigs {
				seen[c] = true
				g.Configs = append(g.Configs, c)
			}
		}
		out = append(out, g)
	}
	old := s.groups()
	if err := atomicfile.WriteJSONAtomic(s.groupsPath(), out); err != nil {
		return nil, err
	}
	for _, g := range old {
		if !ids[g.ID] {
			_ = os.Remove(s.statePath(g.ID))
			_ = os.Remove(s.historyPath(g.ID))
		}
	}
	return out, nil
}

// RenamePack переносить збірку в групах на новий ID.
func (s *Store) RenamePack(oldID, newID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups, changed := s.groups(), false
	for i := range groups {
		for j, p := range groups[i].Packs {
			if p == oldID {
				groups[i].Packs[j], changed = newID, true
			}
		}
	}
	if changed {
		_ = atomicfile.WriteJSONAtomic(s.groupsPath(), groups)
		_ = os.Rename(s.basePath(oldID), s.basePath(newID))
	}
}

func (s *Store) groupOf(pack string) (Group, bool) {
	for _, g := range s.groups() {
		for _, p := range g.Packs {
			if p == pack {
				return g, true
			}
		}
	}
	return Group{}, false
}

func (s *Store) state(group string) groupState {
	st := groupState{}
	readJSON(s.statePath(group), &st)
	if st.Data == nil {
		st.Data = map[string]values{}
	}
	return st
}

func (s *Store) base(pack, group string) (packBase, bool) {
	b := packBase{}
	ok := readJSON(s.basePath(pack), &b) && b.Group == group
	if !ok {
		b = packBase{Group: group, Stamps: b.Stamps}
	}
	if b.Data == nil {
		b.Data = map[string]values{}
	}
	if b.Stamps == nil {
		b.Stamps = map[string]stamp{}
	}
	return b, ok
}

// putBlob кладе файл у сховище. Жорстке посилання не використовуємо для файлів, які гра переписує на місці.
func (s *Store) putBlob(src, hash string, link bool) error {
	dst := s.blobPath(hash)
	if fi, err := os.Stat(dst); err == nil && fi.Mode().IsRegular() {
		return nil
	}
	return placeFile(src, dst, link)
}

func placeFile(src, dst string, link bool) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if link {
		tmp := dst + ".lnk"
		_ = os.Remove(tmp)
		if os.Link(src, tmp) == nil {
			if err := atomicfile.Rename(tmp, dst); err == nil {
				return nil
			}
			_ = os.Remove(tmp)
		}
	}
	return atomicfile.WriteVia(dst, func(tmp string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// record додає крок історії й зберігає новий стан групи.
func (s *Store) record(group string, before, after groupState, p Pack, undo bool, ch []Change) error {
	after.Rev = before.Rev + 1
	var hist []Entry
	readJSON(s.historyPath(group), &hist)
	sort.Slice(ch, func(i, j int) bool {
		if ch[i].Kind != ch[j].Kind {
			return ch[i].Kind < ch[j].Kind
		}
		return ch[i].Item < ch[j].Item
	})
	e := Entry{Rev: after.Rev, At: s.now().UnixMilli(), PackID: p.ID, PackName: p.Name, Undo: undo, Changes: ch, Total: len(ch), Before: before}
	if len(e.Changes) > 60 {
		e.Changes = e.Changes[:60]
	}
	hist = append([]Entry{e}, hist...)
	if len(hist) > maxHistory {
		hist = hist[:maxHistory]
	}
	// Спершу історія: якщо запис стану обірветься, повернутися все одно буде куди.
	if err := atomicfile.WriteJSONAtomic(s.historyPath(group), hist); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(s.statePath(group), after)
}

// History — історія змін групи від найновішої (без важких станів).
func (s *Store) History(group string) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	hist := []Entry{}
	if safeID.MatchString(group) {
		readJSON(s.historyPath(group), &hist)
	}
	for i := range hist {
		hist[i].Before = groupState{}
		if hist[i].Changes == nil {
			hist[i].Changes = []Change{}
		}
	}
	return hist
}

// Undo повертає спільний стан групи до моменту перед кроком rev. Збірки отримають його під час наступного запуску.
func (s *Store) Undo(group string, rev int) error {
	if !safeID.MatchString(group) {
		return errors.New("групу не знайдено")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var hist []Entry
	readJSON(s.historyPath(group), &hist)
	for _, e := range hist {
		if e.Rev != rev {
			continue
		}
		cur := s.state(group)
		next := e.Before.clone()
		var ch []Change
		for _, k := range Kinds {
			ch = append(ch, diff(k, cur.Data[k], next.Data[k])...)
		}
		return s.record(group, cur, next, Pack{}, true, ch)
	}
	return errors.New("цього кроку вже немає в історії")
}

func diff(kind string, from, to values) []Change {
	var ch []Change
	for k, v := range to {
		if old, ok := from[k]; !ok {
			ch = append(ch, Change{kind, k, "add"})
		} else if old != v {
			ch = append(ch, Change{kind, k, "change"})
		}
	}
	for k := range from {
		if _, ok := to[k]; !ok {
			ch = append(ch, Change{kind, k, "remove"})
		}
	}
	return ch
}

// Collect прибирає зі сховища файли, які більше ніде не потрібні.
func (s *Store) Collect() (freed int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	used := map[string]bool{}
	mark := func(d map[string]values) {
		for _, v := range d {
			for _, h := range v {
				used[h] = true
			}
		}
	}
	for _, g := range s.groups() {
		mark(s.state(g.ID).Data)
		var hist []Entry
		readJSON(s.historyPath(g.ID), &hist)
		for _, e := range hist {
			mark(e.Before.Data)
		}
	}
	root := filepath.Join(s.root, "blobs")
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || used[d.Name()] {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if os.Remove(p) == nil {
			freed += fi.Size()
		}
		return nil
	})
	return freed
}
