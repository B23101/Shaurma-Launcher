package worldedit

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

// Player — гравець світу та його місце.
type Player struct {
	UUID    string
	File    string // .dat із його даними, відносно світу
	Known   string // нік, записаний сервером у самому файлі
	Dim     string
	X, Y, Z float64
}

var dimByNumber = map[int64]string{0: "minecraft:overworld", -1: "minecraft:the_nether", 1: "minecraft:the_end"}

func dimOf(c *nbt.Compound) string {
	if n, ok := c.Int("Dimension"); ok {
		return dimByNumber[n]
	}
	return c.Str("Dimension")
}

func posOf(c *nbt.Compound) (p [3]float64, ok bool) {
	l := c.List("Pos")
	if l == nil || len(l.Items) != 3 {
		return p, false
	}
	for i := range p {
		if p[i], ok = l.Items[i].(float64); !ok {
			return p, false
		}
	}
	return p, true
}

// Players — гравці, які заходили у світ.
func (w World) Players() []Player {
	var out []Player
	add := func(uuid, file string, c *nbt.Compound) {
		p, ok := posOf(c)
		if !ok {
			return
		}
		known := c.Compound("bukkit").Str("lastKnownName")
		out = append(out, Player{UUID: uuid, File: file, Known: known, X: p[0], Y: p[1], Z: p[2], Dim: dimOf(c)})
	}
	for _, dir := range []string{"playerdata", "players/data"} {
		entries, _ := os.ReadDir(filepath.Join(w.Dir, filepath.FromSlash(dir)))
		for _, e := range entries {
			uuid, ok := strings.CutSuffix(e.Name(), ".dat")
			if !ok || len(out) >= 200 {
				continue
			}
			if d, err := w.OpenDoc(dir + "/" + e.Name()); err == nil {
				add(uuid, dir+"/"+e.Name(), d.Root.Compound)
			}
		}
	}
	if len(out) == 0 {
		if d, err := w.OpenDoc(fileLevel); err == nil {
			add("", fileLevel, d.Root.Compound.Compound("Data").Compound("Player"))
		}
	}
	return out
}

// playerDocs — усі місця, де записаний цей гравець. В одиночній грі власника світу читають із level.dat,
// тому його треба змінювати і там, і в playerdata.
type playerDoc struct {
	rel  string
	doc  *Doc
	data *nbt.Compound
}

func (w World) playerDocs(rel string) ([]playerDoc, error) {
	if rel != fileLevel {
		ok := false
		for _, f := range w.DatFiles() {
			ok = ok || f.Path == rel && f.Kind == "player"
		}
		if !ok {
			return nil, errors.New("такого гравця у світі немає")
		}
	}
	var out []playerDoc
	if rel != fileLevel {
		d, err := w.OpenDoc(rel)
		if err != nil {
			return nil, err
		}
		out = append(out, playerDoc{rel, d, d.Root.Compound})
	}
	lvl, err := w.OpenDoc(fileLevel)
	if err != nil {
		if rel == fileLevel {
			return nil, err
		}
		return out, nil
	}
	host := lvl.Root.Compound.Compound("Data").Compound("Player")
	same := rel == fileLevel
	if id, ok := host.Get("UUID").([]int32); ok && len(id) == 4 {
		same = same || strings.HasSuffix(rel, "/"+uuidOf(id)+".dat")
	}
	if host != nil && same {
		out = append(out, playerDoc{fileLevel, lvl, host})
	}
	if len(out) == 0 {
		return nil, errors.New("такого гравця у світі немає")
	}
	return out, nil
}

func putPlayers(s *Stage, docs []playerDoc) error {
	for _, p := range docs {
		if err := s.Put(p.rel, p.doc); err != nil {
			return err
		}
	}
	return nil
}

type playerField struct {
	key      string
	typ      string
	path     []string
	min, max int64
}

var playerFields = []playerField{
	{"playerGameType", "enum", []string{"playerGameType"}, 0, 0},
	{"Health", "float", []string{"Health"}, 0, 1024},
	{"foodLevel", "int", []string{"foodLevel"}, 0, 20},
	{"XpLevel", "int", []string{"XpLevel"}, 0, 21863},
	{"mayfly", "bool", []string{"abilities", "mayfly"}, 0, 0},
	{"invulnerable", "bool", []string{"abilities", "invulnerable"}, 0, 0},
}

// PlayerSettings — основні параметри гравця.
func (w World) PlayerSettings(rel string) ([]Field, error) {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return nil, err
	}
	// У level.dat — те, що бачить власник одиночного світу.
	data := docs[len(docs)-1].data
	out := []Field{}
	for _, pf := range playerFields {
		c, name := at(data, pf.path)
		v := c.Get(name)
		f := Field{Key: pf.key, Group: "player", Type: pf.typ, Min: pf.min, Max: pf.max}
		switch pf.typ {
		case "float":
			n, ok := v.(float32)
			if !ok {
				continue
			}
			f.Value = strconv.FormatFloat(float64(n), 'f', -1, 32)
		default:
			n, ok := nbt.ToInt(v)
			if !ok {
				continue
			}
			f.Value = itoa(n)
			if pf.typ == "bool" {
				f.Value = strconv.FormatBool(n != 0)
			}
			if pf.typ == "enum" {
				if n < 0 || int(n) >= len(gameTypes) {
					continue
				}
				f.Options, f.Value = gameTypes, gameTypes[n]
			}
		}
		out = append(out, f)
	}
	return append(out, w.placeFields(data)...), nil
}

// SavePlayer змінює основні параметри гравця.
func (w World) SavePlayer(s *Stage, rel string, changes map[string]string) error {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	place := w.placeFields(docs[len(docs)-1].data)
	for _, f := range place {
		if _, ok := changes[f.Key]; ok {
			done[f.Key] = true
		}
	}
	for _, p := range docs {
		if err := setPlace(p.data, place, changes); err != nil {
			return err
		}
		for _, pf := range playerFields {
			want, ok := changes[pf.key]
			if !ok {
				continue
			}
			c, name := at(p.data, pf.path)
			old := c.Get(name)
			if old == nil {
				continue
			}
			var v any
			if pf.typ == "float" {
				n, err := strconv.ParseFloat(want, 32)
				if err != nil || math.IsNaN(n) || n < float64(pf.min) || n > float64(pf.max) {
					return errors.New("недопустиме значення для " + pf.key)
				}
				v = float32(n)
				if n > 0 && p.data.Has("DeathTime") {
					p.data.Set("DeathTime", int16(0))
				}
			} else {
				f := Field{Key: pf.key, Type: pf.typ, Min: pf.min, Max: pf.max, Options: gameTypes}
				if v, err = f.encode(old, want); err != nil {
					return err
				}
			}
			c.Set(name, v)
			done[pf.key] = true
		}
	}
	for k := range changes {
		if !done[k] {
			return errors.New("у цього гравця немає параметра " + k)
		}
	}
	return putPlayers(s, docs)
}

// MovePlayer ставить гравця в точку x, z на найвищий твердий блок. Повертає висоту, на яку його поставлено.
func (w World) MovePlayer(s *Stage, rel string, d Dim, x, z int, solid func(names []string) []bool) (int, error) {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return 0, err
	}
	y, err := w.TopSolid(d, x, z, solid)
	if err != nil {
		return 0, err
	}
	for _, p := range docs {
		standAt(p.data, d.ID, [3]float64{float64(x) + 0.5, float64(y), float64(z) + 0.5})
	}
	return y, putPlayers(s, docs)
}

// TopSolid — висота, на яку можна стати: над найвищим твердим блоком стовпчика. У Незері — під стелею.
func (w World) TopSolid(d Dim, x, z int, solid func(names []string) []bool) (int, error) {
	cx, cz := x>>4, z>>4
	reg, err := anvil.Open(w.path(d, "region"), anvil.RegionOf(cx, cz))
	if err != nil {
		return 0, err
	}
	src := reg.Chunks[anvil.Index(cx, cz)]
	if src == nil {
		return 0, errors.New("цей чанк ще не згенерований")
	}
	c, err := decodeChunk(src)
	if err != nil {
		return 0, err
	}
	if c.ver < verFlattening {
		return 0, errors.New("переміщення гравця працює у світах 1.13 і новіших")
	}
	type column struct {
		names []string
		idx   [4096]uint16
		ok    []bool
	}
	secs := map[int]*column{}
	lo, hi := math.MaxInt32, math.MinInt32
	for _, sec := range c.sections() {
		p := c.paletteOf(sec)
		if p == nil {
			continue
		}
		col := &column{}
		for _, it := range p.list.Items {
			n, _ := stateName(it)
			col.names = append(col.names, n)
		}
		if !unpack(p.data, len(col.names), c.ver, &col.idx) {
			return 0, ErrFormat
		}
		col.ok = solid(col.names)
		sy, _ := sec.Int("Y")
		secs[int(sy)] = col
		lo, hi = min(lo, int(sy)), max(hi, int(sy))
	}
	roof := d.ID == "minecraft:the_nether"
	for y := hi*16 + 15; y >= lo*16; y-- {
		col := secs[y>>4]
		hard := col != nil && col.ok[col.idx[(y&15)<<8|(z&15)<<4|x&15]]
		if roof {
			roof = hard || y >= 122
			continue
		}
		if hard {
			return y + 1, nil
		}
	}
	return 0, errors.New("тут немає твердих блоків")
}
