package seedmap

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
)

//go:embed profiles.json
var profilesJSON []byte

type placement struct {
	Type      string   `json:"type"`
	Salt      int64    `json:"salt"`
	Spacing   int      `json:"spacing"`
	Sep       int      `json:"separation"`
	Spread    any      `json:"spread"`
	SpreadT   string   `json:"spread_type"`
	Frequency *float64 `json:"frequency"`
	Reduction string   `json:"frequency_reduction_method"`
	Count     int      `json:"count"`
	Distance  int      `json:"distance"`
	Preferred []string `json:"preferred_biomes"`
	Exclusion *struct {
		Chunks int    `json:"chunk_count"`
		Other  string `json:"other_set"`
	} `json:"exclusion_zone"`
}

type structure struct {
	ID     string   `json:"id"`
	Weight int32    `json:"w"`
	Biomes []string `json:"b"`
	in     map[string]bool
}

type structureSet struct {
	Place placement    `json:"p"`
	List  []*structure `json:"s"`
}

type profile struct {
	Version string                   `json:"version"`
	Data    int64                    `json:"data"`
	Noise   map[string]noiseParams   `json:"noise"`
	Sets    map[string]*structureSet `json:"sets"`
	Points  []string                 `json:"points"`
	Swap    []string                 `json:"swap"`
	table   *table
}

// point — область клімату одного біома: температура, вологість, континентальність, ерозія, дивність (×10000).
type point struct {
	lo, hi [5]int32
	biome  uint8
}

// table — біоми поверхні, розкладені за температурою й вологістю.
type table struct {
	names []string
	cells [5][5][]point
}

// Межі клімату з гри: у кожній клітинці рівно одна температура й одна вологість.
var (
	tempEdges = [4]int32{-4500, -1500, 2000, 5500}
	rainEdges = [4]int32{-3500, -1000, 1000, 3000}
)

func cellIndex(edges [4]int32, v int32) int {
	n := 0
	for _, e := range edges {
		if v > e {
			n++
		}
	}
	return n
}

func buildTable(lines []string) *table {
	t := &table{}
	ids := map[string]uint8{}
	for _, l := range lines {
		f := strings.Fields(l)
		var p point
		for i := range 5 {
			_, _ = fmt.Sscanf(f[i], "%d,%d", &p.lo[i], &p.hi[i])
		}
		id, ok := ids[f[5]]
		if !ok {
			id = uint8(len(t.names))
			ids[f[5]] = id
			t.names = append(t.names, f[5])
		}
		p.biome = id
		for a := range 5 {
			for b := range 5 {
				if overlaps(tempEdges, a, p.lo[0], p.hi[0]) && overlaps(rainEdges, b, p.lo[1], p.hi[1]) {
					t.cells[a][b] = append(t.cells[a][b], p)
				}
			}
		}
	}
	return t
}

func overlaps(edges [4]int32, i int, lo, hi int32) bool {
	from, to := int32(math.MinInt32), int32(math.MaxInt32)
	if i > 0 {
		from = edges[i-1]
	}
	if i < 4 {
		to = edges[i]
	}
	return lo < to && hi > from
}

func (t *table) find(v [5]int32) string {
	cell := t.cells[cellIndex(tempEdges, v[0])][cellIndex(rainEdges, v[1])]
	best, dist := uint8(0), int64(math.MaxInt64)
	for i := range cell {
		p := &cell[i]
		var d int64
		for k := 2; k < 5; k++ {
			if v[k] < p.lo[k] {
				x := int64(p.lo[k] - v[k])
				d += x * x
			} else if v[k] > p.hi[k] {
				x := int64(v[k] - p.hi[k])
				d += x * x
			}
		}
		if d < dist {
			best, dist = p.biome, d
			if d == 0 {
				break
			}
		}
	}
	return t.names[best]
}

var profiles = sync.OnceValue(func() []*profile {
	var list []*profile
	if err := json.Unmarshal(profilesJSON, &list); err != nil {
		panic(err)
	}
	for i, p := range list {
		if i > 0 {
			old := list[i-1]
			if p.Noise == nil {
				p.Noise = old.Noise
			}
			if p.Sets == nil {
				p.Sets = old.Sets
			}
			if p.Points == nil {
				p.Points = old.Points
			}
			if p.Swap != nil {
				p.Points = append([]string{}, p.Points...)
				swap := map[string]string{}
				for _, s := range p.Swap {
					swap[s[:strings.LastIndexByte(s, ' ')]] = s
				}
				for n, s := range p.Points {
					if x := swap[s[:strings.LastIndexByte(s, ' ')]]; x != "" {
						p.Points[n] = x
					}
				}
			}
		}
		p.table = buildTable(p.Points)
		for _, s := range p.Sets {
			for _, st := range s.List {
				st.in = map[string]bool{}
				for _, b := range st.Biomes {
					st.in[b] = true
				}
			}
		}
	}
	return list
})

// Версії світу (DataVersion), де змінювалась генерація.
const (
	Min118  = 2860
	ver119  = 3105
	ver120  = 3463
	ver1204 = 4189 // 1.21.4
	ver263  = 5000
	verLast = 5141
)

// Supported — чи вміємо відтворити генерацію цієї версії.
func Supported(dataVersion int64) bool { return dataVersion >= Min118 }

// Newer — версія новіша за перевірену: прогноз може відрізнятись.
func Newer(dataVersion int64) bool { return dataVersion > verLast }

func profileFor(ver int64) *profile {
	list := profiles()
	best := list[0]
	for _, p := range list {
		from := p.Data
		switch p.Version {
		case "1.21.1":
			from = 3953
		case "1.21.8":
			from = ver1204
		case "26.3":
			from = ver263
		case "26.4.1":
			from = 5100
		}
		if ver >= from {
			best = p
		}
	}
	return best
}

// Map — генерація одного світу.
type Map struct {
	Seed int64
	ver  int64
	prof *profile

	temp, rain, cont, eros, ridge, shift normal
	nTemp, nRain                         normal
	end                                  *simplex
	once                                 sync.Once
	strongholds                          []Place
}

// New готує карту. large — тип світу «Великі біоми».
func New(seed, dataVersion int64, large bool) *Map {
	m := &Map{Seed: seed, ver: dataVersion, prof: profileFor(dataVersion)}
	f := newXoro(seed).fork()
	get := func(name string, big bool) normal {
		p, id := m.prof.Noise[name], "minecraft:"+name
		if big && large {
			p.O -= 2
			id += "_large"
		}
		return newNormal(f.of(id), p)
	}
	m.temp, m.rain, m.cont, m.eros = get("temperature", true), get("vegetation", true), get("continentalness", true), get("erosion", true)
	m.ridge, m.shift = get("ridge", false), get("offset", false)
	m.nTemp, m.nRain = newNether(seed), newNether(seed+1)
	r := newLegacy(seed)
	r.skip(17292)
	m.end = newSimplex(r)
	return m
}

// Виміри.
const (
	Overworld = "minecraft:overworld"
	Nether    = "minecraft:the_nether"
	End       = "minecraft:the_end"
)

func q(v float64) int32 { return int32(float32(v) * 10000) }

// Biome — біом поверхні в блоці (x, z).
func (m *Map) Biome(dim string, x, z int) string {
	qx, qz := x>>2, z>>2
	switch dim {
	case Nether:
		return m.nether(float64(qx), float64(qz))
	case End:
		return m.endBiome(x>>4, z>>4)
	}
	fx, fz := float64(qx), float64(qz)
	sx := fx + m.shift.at(fx, 0, fz)*4
	sz := fz + m.shift.at(fz, fx, 0)*4
	b := m.prof.table.find([5]int32{q(m.temp.at(sx, 0, sz)), q(m.rain.at(sx, 0, sz)), q(m.cont.at(sx, 0, sz)), q(m.eros.at(sx, 0, sz)), q(m.ridge.at(sx, 0, sz))})
	if m.ver < ver120 && b == "cherry_grove" {
		return "meadow"
	}
	if m.ver < ver119 && b == "mangrove_swamp" {
		return "swamp"
	}
	return b
}

var netherPoints = []struct {
	t, h, off float64
	biome     string
}{{0, 0, 0, "nether_wastes"}, {0, -0.5, 0, "soul_sand_valley"}, {0.4, 0, 0, "crimson_forest"}, {0, 0.5, 0.375, "warped_forest"}, {-0.5, 0, 0.175, "basalt_deltas"}}

func (m *Map) nether(x, z float64) string {
	t, h := m.nTemp.at(x, 0, z), m.nRain.at(x, 0, z)
	best, dist := "", math.Inf(1)
	for _, p := range netherPoints {
		if d := (t-p.t)*(t-p.t) + (h-p.h)*(h-p.h) + p.off*p.off; d < dist {
			best, dist = p.biome, d
		}
	}
	return best
}

func (m *Map) endBiome(cx, cz int) string {
	if int64(cx)*int64(cx)+int64(cz)*int64(cz) <= 4096 {
		return "the_end"
	}
	h := m.island(cx*2+1, cz*2+1)
	switch {
	case h > 40:
		return "end_highlands"
	case h >= 0:
		return "end_midlands"
	case h < -20:
		return "small_end_islands"
	}
	return "end_barrens"
}

// island — висота островів Краю у клітинках по 8 блоків.
func (m *Map) island(x, z int) float64 {
	cx, cz, rx, rz := x/2, z/2, x%2, z%2
	h := min(max(100-math.Sqrt(float64(x)*float64(x)+float64(z)*float64(z))*8, -100), 80)
	for i := -12; i <= 12; i++ {
		for j := -12; j <= 12; j++ {
			a, b := int64(cx+i), int64(cz+j)
			if a*a+b*b > 4096 && m.end.at(float64(a), float64(b)) < -0.9 {
				size := math.Mod(math.Abs(float64(a))*3439+math.Abs(float64(b))*147, 13) + 9
				dx, dz := float64(rx-i*2), float64(rz-j*2)
				h = max(h, min(max(100-math.Sqrt(dx*dx+dz*dz)*size, -100), 80))
			}
		}
	}
	return h
}
