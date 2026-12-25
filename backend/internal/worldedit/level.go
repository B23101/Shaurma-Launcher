package worldedit

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// Field — параметр світу для простого редактора.
type Field struct {
	Key     string   `json:"key"`
	Group   string   `json:"group"` // main | rules | spawn | weather
	Type    string   `json:"type"`  // bool | int | text | enum
	Value   string   `json:"value"`
	Options []string `json:"options,omitempty"`
	Min     int64    `json:"min,omitempty"`
	Max     int64    `json:"max,omitempty"`

	file string
	path []string
}

const (
	fileLevel   = "level.dat"
	fileRules   = "data/minecraft/game_rules.dat"
	fileWeather = "data/minecraft/weather.dat"
)

var gameTypes = []string{"survival", "creative", "adventure", "spectator"}

// Doc — відкритий .dat.
type Doc struct {
	Root *nbt.Root
	kind int
}

// OpenDoc читає .dat світу. rel перевіряє DatFiles або стала назва.
func (w World) OpenDoc(rel string) (*Doc, error) {
	b, err := os.ReadFile(filepath.Join(w.Dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	root, kind, err := nbt.ReadFile(b)
	if err != nil {
		return nil, err
	}
	return &Doc{root, kind}, nil
}

// Bytes — готовий до запису файл (уже перевірений).
func (d *Doc) Bytes() ([]byte, error) { return nbt.WriteFile(d.Root, d.kind) }

// Put кладе змінений .dat у сцену.
func (s *Stage) Put(rel string, d *Doc) error {
	b, err := d.Bytes()
	if err != nil {
		return err
	}
	return s.put(rel, b)
}

func at(c *nbt.Compound, path []string) (*nbt.Compound, string) {
	for _, p := range path[:len(path)-1] {
		c = c.Compound(p)
	}
	return c, path[len(path)-1]
}

// Settings — параметри, які є саме в цьому світі: у різних версій гри вони лежать у різних файлах.
func (w World) Settings() ([]Field, error) {
	lvl, err := w.OpenDoc(fileLevel)
	if err != nil {
		return nil, err
	}
	var out []Field
	add := func(doc *Doc, f Field) {
		if doc == nil {
			return
		}
		c, name := at(doc.Root.Compound, f.path)
		v := c.Get(name)
		if v == nil {
			return
		}
		switch f.Type {
		case "text":
			s, ok := v.(nbt.String)
			if !ok {
				return
			}
			f.Value = s.UTF8()
		case "enum":
			if s, ok := v.(nbt.String); ok {
				f.Value = strings.TrimPrefix(string(s), "minecraft:")
			} else if n, ok := nbt.ToInt(v); ok && n >= 0 && int(n) < len(f.Options) {
				f.Value = f.Options[n]
			} else {
				return
			}
		default:
			n, ok := nbt.ToInt(v)
			if !ok {
				return
			}
			f.Value = itoa(n)
			if f.Type == "bool" {
				f.Value = strconv.FormatBool(n != 0)
			}
		}
		out = append(out, f)
	}
	d := func(p ...string) []string { return append([]string{"Data"}, p...) }
	const big = math.MaxInt32
	add(lvl, Field{Key: "LevelName", Group: "main", Type: "text", file: fileLevel, path: d("LevelName")})
	add(lvl, Field{Key: "allowCommands", Group: "main", Type: "bool", file: fileLevel, path: d("allowCommands")})
	add(lvl, Field{Key: "GameType", Group: "main", Type: "enum", Options: gameTypes, file: fileLevel, path: d("GameType")})
	add(lvl, Field{Key: "Difficulty", Group: "main", Type: "enum", Options: difficulties, file: fileLevel, path: d("Difficulty")})
	add(lvl, Field{Key: "Difficulty", Group: "main", Type: "enum", Options: difficulties, file: fileLevel, path: d("difficulty_settings", "difficulty")})
	add(lvl, Field{Key: "DifficultyLocked", Group: "main", Type: "bool", file: fileLevel, path: d("DifficultyLocked")})
	add(lvl, Field{Key: "DifficultyLocked", Group: "main", Type: "bool", file: fileLevel, path: d("difficulty_settings", "locked")})
	add(lvl, Field{Key: "hardcore", Group: "main", Type: "bool", file: fileLevel, path: d("hardcore")})
	add(lvl, Field{Key: "hardcore", Group: "main", Type: "bool", file: fileLevel, path: d("difficulty_settings", "hardcore")})
	add(lvl, Field{Key: "DayTime", Group: "weather", Type: "int", Max: math.MaxInt64, file: fileLevel, path: d("DayTime")})
	add(lvl, Field{Key: "raining", Group: "weather", Type: "bool", file: fileLevel, path: d("raining")})
	add(lvl, Field{Key: "thundering", Group: "weather", Type: "bool", file: fileLevel, path: d("thundering")})
	for _, k := range []string{"SpawnX", "SpawnY", "SpawnZ"} {
		add(lvl, Field{Key: k, Group: "spawn", Type: "int", Min: -30_000_000, Max: 30_000_000, file: fileLevel, path: d(k)})
	}
	if wd, err := w.OpenDoc(fileWeather); err == nil {
		add(wd, Field{Key: "raining", Group: "weather", Type: "bool", file: fileWeather, path: []string{"data", "raining"}})
		add(wd, Field{Key: "thundering", Group: "weather", Type: "bool", file: fileWeather, path: []string{"data", "thundering"}})
	}
	rules := func(c *nbt.Compound, file string, path ...string) {
		start := len(out)
		if c == nil {
			return
		}
		for _, e := range c.Entries {
			f := Field{Key: e.Name, Group: "rules", file: file, path: append(append([]string{}, path...), e.Name)}
			switch v := e.Value.(type) {
			case nbt.String: // до 1.21.11 усі правила записані текстом
				f.Value = string(v)
				if v == "true" || v == "false" {
					f.Type = "bool"
				} else if _, err := strconv.ParseInt(string(v), 10, 32); err == nil {
					f.Type, f.Min, f.Max = "int", math.MinInt32, big
				} else {
					continue
				}
			case int8:
				f.Type, f.Value = "bool", strconv.FormatBool(v != 0)
			case int32:
				f.Type, f.Value, f.Min, f.Max = "int", itoa(int64(v)), math.MinInt32, big
			default:
				continue
			}
			out = append(out, f)
		}
		sort.Slice(out[start:], func(i, j int) bool { return out[start+i].Key < out[start+j].Key })
	}
	data := lvl.Root.Compound.Compound("Data")
	for _, k := range []string{"GameRules", "game_rules"} {
		rules(data.Compound(k), fileLevel, "Data", k)
	}
	if rd, err := w.OpenDoc(fileRules); err == nil {
		rules(rd.Root.Compound.Compound("data"), fileRules, "data")
	}
	return out, nil
}

// SaveSettings готує змінені файли. Тип кожного значення лишається таким, як був у світі.
func (w World) SaveSettings(s *Stage, changes map[string]string) error {
	fields, err := w.Settings()
	if err != nil {
		return err
	}
	docs := map[string]*Doc{}
	done := map[string]bool{}
	for _, f := range fields {
		want, ok := changes[f.Key]
		if !ok || done[f.Key] {
			continue
		}
		done[f.Key] = true
		if want == f.Value {
			continue
		}
		doc := docs[f.file]
		if doc == nil {
			if doc, err = w.OpenDoc(f.file); err != nil {
				return err
			}
			docs[f.file] = doc
		}
		c, name := at(doc.Root.Compound, f.path)
		v, err := f.encode(c.Get(name), want)
		if err != nil {
			return err
		}
		c.Set(name, v)
		// Гравець одиночного світу має власний режим гри: без цього зміна не подіяла б.
		if f.Key == "GameType" {
			if p := c.Compound("Player"); p != nil {
				if old, ok := p.Get("playerGameType").(int32); ok && old != v {
					p.Set("playerGameType", v)
				}
			}
			// З 26.1 гравець одиночного світу лежить в окремому файлі.
			if id, ok := c.Get("singleplayer_uuid").([]int32); ok && len(id) == 4 {
				rel := "players/data/" + uuidOf(id) + ".dat"
				if p, err := w.OpenDoc(rel); err == nil {
					if old, ok := p.Root.Get("playerGameType").(int32); ok && old != v {
						p.Root.Set("playerGameType", v)
						docs[rel] = p
					}
				}
			}
		}
		// Тривалість погоди 0 означає «змінити зараз»: інакше дощ зник би в першу ж мить.
		if want == "true" && (f.Key == "raining" || f.Key == "thundering") {
			for _, k := range []string{map[string]string{"raining": "rainTime", "thundering": "thunderTime"}[f.Key], map[string]string{"raining": "rain_time", "thundering": "thunder_time"}[f.Key]} {
				if old, ok := c.Get(k).(int32); ok && old < 12000 {
					c.Set(k, int32(12000))
				}
			}
		}
	}
	for k := range changes {
		if !done[k] {
			return fmt.Errorf("у цьому світі немає параметра %s", k)
		}
	}
	files := make([]string, 0, len(docs))
	for f := range docs {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		if err := s.Put(f, docs[f]); err != nil {
			return err
		}
	}
	return nil
}

func uuidOf(v []int32) string {
	h := fmt.Sprintf("%08x%08x%08x%08x", uint32(v[0]), uint32(v[1]), uint32(v[2]), uint32(v[3]))
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (f Field) encode(old any, want string) (any, error) {
	bad := fmt.Errorf("недопустиме значення для %s: %q", f.Key, want)
	switch f.Type {
	case "text":
		if strings.TrimSpace(want) == "" || len(want) > 256 {
			return nil, bad
		}
		return nbt.FromUTF8(want), nil
	case "bool":
		on, err := strconv.ParseBool(want)
		if err != nil {
			return nil, bad
		}
		if _, ok := old.(nbt.String); ok {
			return nbt.String(strconv.FormatBool(on)), nil
		}
		if on {
			return sameInt(old, 1)
		}
		return sameInt(old, 0)
	case "enum":
		for i, o := range f.Options {
			if o == want {
				if s, ok := old.(nbt.String); ok {
					if strings.HasPrefix(string(s), "minecraft:") {
						want = "minecraft:" + want
					}
					return nbt.String(want), nil
				}
				return sameInt(old, int64(i))
			}
		}
		return nil, bad
	}
	n, err := strconv.ParseInt(want, 10, 64)
	if err != nil || n < f.Min || n > f.Max {
		return nil, bad
	}
	if _, ok := old.(nbt.String); ok {
		return nbt.String(itoa(n)), nil
	}
	return sameInt(old, n)
}

var errRange = errors.New("число завелике для цього поля")

// sameInt — число того самого типу, що й старе значення.
func sameInt(old any, n int64) (any, error) {
	switch old.(type) {
	case int8:
		if n == int64(int8(n)) {
			return int8(n), nil
		}
	case int16:
		if n == int64(int16(n)) {
			return int16(n), nil
		}
	case int32:
		if n == int64(int32(n)) {
			return int32(n), nil
		}
	case int64:
		return n, nil
	}
	return nil, errRange
}

// DatFile — файл даних світу, який можна відкрити в редакторі.
type DatFile struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // level | player | data
	Size int64  `json:"size"`
}

// DatFiles — усі .dat світу, що є NBT.
func (w World) DatFiles() []DatFile {
	out := []DatFile{}
	_ = filepath.WalkDir(w.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "region", "entities", "poi", "datapacks", ".shaurma":
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".dat") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 || info.Size() > 64<<20 {
			return nil
		}
		rel, err := filepath.Rel(w.Dir, p)
		if err != nil {
			return nil
		}
		f := DatFile{Path: filepath.ToSlash(rel), Kind: "data", Size: info.Size()}
		if f.Path == fileLevel {
			f.Kind = "level"
		} else if dir := filepath.ToSlash(filepath.Dir(rel)); dir == "playerdata" || dir == "players/data" {
			f.Kind = "player"
		}
		out = append(out, f)
		return nil
	})
	rank := map[string]int{"level": 0, "player": 1, "data": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := rank[out[i].Kind], rank[out[j].Kind]; a != b {
			return a < b
		}
		return out[i].Path < out[j].Path
	})
	return out
}
