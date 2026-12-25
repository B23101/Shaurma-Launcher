// Package worldedit читає світи Minecraft (Java) для карти й переліку блоків та готує безпечні правки.
// Пакет ніколи не пише у світ сам: готові файли складаються у сцену, а застосовує їх cloud.Apply з точкою відкату.
package worldedit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
	"shaurma-launcher-backend/internal/worldparts"
)

// Відомі межі формату (DataVersion).
const (
	verFlattening = 1451 // 17w47a: палітра з назвами блоків
	verNoSpan     = 2529 // 20w17a: індекси не переходять між long
	verTested     = 5141 // 26.4.1: новіші формати лише показуємо
)

// Dim — вимір світу.
type Dim struct {
	ID      string `json:"id"`
	Dir     string `json:"-"` // відносно світу, "" — корінь; виміри Paper — у сусідніх теках (../world_nether/DIM-1)
	Regions int    `json:"regions"`
}

// World — тека світу.
type World struct{ Dir string }

var reDim = regexp.MustCompile(`^DIM(-?\d+)$`)

// Dims — виміри, у яких є збережені регіони; Верхній світ завжди перший.
func (w World) Dims() []Dim {
	var out []Dim
	seen := map[string]bool{}
	add := func(id, dir string) {
		n := len(regionFiles(filepath.Join(w.Dir, dir, "region")))
		if n == 0 || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, Dim{ID: id, Dir: dir, Regions: n})
	}
	add("minecraft:overworld", "")
	for _, part := range worldparts.Companions(filepath.Dir(w.Dir), filepath.Base(w.Dir)) {
		p, _ := worldparts.Belongs(filepath.Base(w.Dir), part)
		add(p.ID, filepath.Join("..", part, p.Dim))
	}
	entries, _ := os.ReadDir(w.Dir)
	for _, e := range entries {
		if m := reDim.FindStringSubmatch(e.Name()); m != nil && e.IsDir() {
			switch m[1] {
			case "-1":
				add("minecraft:the_nether", e.Name())
			case "1":
				add("minecraft:the_end", e.Name())
			default:
				add(e.Name(), e.Name())
			}
		}
	}
	root := filepath.Join(w.Dir, "dimensions")
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() != "region" {
			if d.Name() == "entities" || d.Name() == "poi" || d.Name() == "data" {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return fs.SkipDir
		}
		if ns, path, ok := strings.Cut(filepath.ToSlash(rel), "/"); ok {
			add(ns+":"+path, filepath.Join("dimensions", rel))
		}
		return fs.SkipDir
	})
	order := map[string]int{"minecraft:overworld": -3, "minecraft:the_nether": -2, "minecraft:the_end": -1}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := order[out[i].ID], order[out[j].ID]; a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Dim шукає вимір за ID.
func (w World) Dim(id string) (Dim, error) {
	for _, d := range w.Dims() {
		if d.ID == id {
			return d, nil
		}
	}
	return Dim{}, errors.New("такого виміру у світі немає")
}

func regionFiles(dir string) []anvil.Pos {
	entries, _ := os.ReadDir(dir)
	var out []anvil.Pos
	for _, e := range entries {
		if pos, ok := anvil.ParseName(e.Name()); ok && !e.IsDir() {
			if info, err := e.Info(); err == nil && info.Size() > 0 {
				out = append(out, pos)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Z != out[j].Z {
			return out[i].Z < out[j].Z
		}
		return out[i].X < out[j].X
	})
	return out
}

// Regions — координати всіх регіонів виміру.
func (w World) Regions(d Dim) []anvil.Pos { return regionFiles(w.path(d, "region")) }

func (w World) path(d Dim, kind string) string { return filepath.Join(w.Dir, d.Dir, kind) }

// Info — що це за світ: читається з level.dat і супутніх файлів.
type Info struct {
	LevelName   string `json:"levelName,omitempty"`
	Version     string `json:"version,omitempty"`
	DataVersion int64  `json:"dataVersion,omitempty"`
	LastPlayed  int64  `json:"lastPlayed,omitempty"`
	GameType    int64  `json:"gameType"`
	Hardcore    bool   `json:"hardcore"`
	Cheats      bool   `json:"cheats"`
	Difficulty  string `json:"difficulty,omitempty"`
	Modded      bool   `json:"modded"`
	Seed        string `json:"seed,omitempty"` // рядок: JS втратив би точність
	Generator   string `json:"generator,omitempty"`
	SpawnX      int64  `json:"spawnX"`
	SpawnZ      int64  `json:"spawnZ"`
}

var difficulties = []string{"peaceful", "easy", "normal", "hard"}

// ReadInfo — короткий опис світу. Помилка — level.dat немає або він пошкоджений.
func (w World) ReadInfo() (Info, error) {
	b, err := os.ReadFile(filepath.Join(w.Dir, "level.dat"))
	if err != nil {
		return Info{}, err
	}
	root, _, err := nbt.ReadFile(b)
	if err != nil {
		return Info{}, err
	}
	info := InfoFrom(root)
	if gen := w.readData("world_gen_settings"); gen != nil {
		info.setGen(gen)
	}
	return info, nil
}

// readData — data/minecraft/<name>.dat нового формату (26.1+).
func (w World) readData(name string) *nbt.Compound {
	b, err := os.ReadFile(filepath.Join(w.Dir, "data", "minecraft", name+".dat"))
	if err != nil {
		return nil
	}
	root, _, err := nbt.ReadFile(b)
	if err != nil {
		return nil
	}
	return root.Compound.Compound("data")
}

func (i *Info) setGen(gen *nbt.Compound) {
	if s, ok := gen.Int("seed"); ok {
		i.Seed = itoa(s)
	}
	over := gen.Compound("dimensions").Compound("minecraft:overworld").Compound("generator")
	if over == nil {
		return
	}
	i.Generator = strings.TrimPrefix(over.Str("type"), "minecraft:")
	if set := over.Str("settings"); i.Generator == "noise" && set != "" {
		i.Generator = strings.TrimPrefix(set, "minecraft:")
	}
	if src := over.Compound("biome_source"); src != nil {
		if p := src.Str("preset"); p != "" && p != "minecraft:overworld" || src.Str("type") != "minecraft:multi_noise" {
			i.Generator = "custom"
			if src.Str("type") == "minecraft:fixed" {
				i.Generator = "single_biome"
			}
		} else if src.Has("biomes") {
			i.Generator = "custom"
		}
	}
	if over.Str("type") == "minecraft:flat" {
		i.Generator = "flat"
	}
}

// InfoFrom — опис світу з розібраного level.dat.
func InfoFrom(root *nbt.Root) Info {
	d := root.Compound.Compound("Data")
	i := Info{LevelName: d.Str("LevelName"), Version: d.Compound("Version").Str("Name")}
	i.DataVersion, _ = d.Int("DataVersion")
	i.LastPlayed, _ = d.Int("LastPlayed")
	i.GameType, _ = d.Int("GameType")
	flag := func(c *nbt.Compound, name string) bool { v, _ := c.Int(name); return v != 0 }
	i.Cheats = flag(d, "allowCommands")
	i.Modded = flag(d, "WasModded") || root.Has("fml") || root.Has("FML") || root.Has("forge")
	if s := d.Compound("difficulty_settings"); s != nil {
		i.Difficulty, i.Hardcore = s.Str("difficulty"), flag(s, "hardcore")
	} else {
		i.Hardcore = flag(d, "hardcore")
		if n, ok := d.Int("Difficulty"); ok && n >= 0 && n < 4 {
			i.Difficulty = difficulties[n]
		}
	}
	if s, ok := d.Int("RandomSeed"); ok {
		i.Seed = itoa(s)
		i.Generator = d.Str("generatorName")
	}
	if gen := d.Compound("WorldGenSettings"); gen != nil {
		i.setGen(gen)
	}
	if sp := d.Compound("spawn"); sp != nil {
		if pos, ok := sp.Get("pos").([]int32); ok && len(pos) == 3 {
			i.SpawnX, i.SpawnZ = int64(pos[0]), int64(pos[2])
		}
	} else {
		i.SpawnX, _ = d.Int("SpawnX")
		i.SpawnZ, _ = d.Int("SpawnZ")
	}
	return i
}
