package seedmap

import (
	"math"
	"sort"
)

// Place — місце структури за seed.
type Place struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Z  int    `json:"z"`
	// Rough — місце приблизне (фортеці Краю гра зсуває до сусіднього біома).
	Rough bool `json:"rough,omitempty"`
}

func withSalt(seed int64, x, z int, salt int64) *legacy {
	return newLegacy(int64(x)*341873128712 + int64(z)*132897987541 + seed + salt)
}

func featureSeed(seed int64, x, z int) *legacy {
	r := newLegacy(seed)
	a, b := r.next64(), r.next64()
	return newLegacy(int64(x)*a ^ int64(z)*b ^ seed)
}

func floorDiv(a, b int) int {
	n := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		n--
	}
	return n
}

func (p *placement) candidate(seed int64, rx, rz int) (int, int) {
	r := withSalt(seed, rx, rz, p.Salt)
	n := int32(p.Spacing - p.Sep)
	pick := func() int {
		if p.SpreadT == "triangular" {
			return int(r.intn(n)+r.intn(n)) / 2
		}
		return int(r.intn(n))
	}
	x := pick()
	return rx*p.Spacing + x, rz*p.Spacing + pick()
}

func (p *placement) frequent(seed int64, x, z int) bool {
	if p.Frequency == nil || *p.Frequency >= 1 {
		return true
	}
	f := *p.Frequency
	switch p.Reduction {
	case "legacy_type_1":
		r := newLegacy(int64(int32(x>>4)^int32(z>>4)<<4) ^ seed)
		r.bits(32)
		return r.intn(int32(1/float32(f))) == 0
	case "legacy_type_2":
		return withSalt(seed, x, z, 10387320).float32() < float32(f)
	case "legacy_type_3":
		return featureSeed(seed, x, z).float() < float64(float32(f))
	}
	return newLegacy(p.Salt*341873128712+int64(x)*132897987541+seed+int64(z)).float32() < float32(f)
}

func (p *placement) isStart(seed int64, x, z int) bool {
	cx, cz := p.candidate(seed, floorDiv(x, p.Spacing), floorDiv(z, p.Spacing))
	return cx == x && cz == z && p.frequent(seed, x, z)
}

var setDim = map[string]string{"nether_complexes": Nether, "nether_fossils": Nether, "end_cities": End}

// Dense — структури, яких так багато, що на дрібному масштабі вони закрили б карту.
var Dense = map[string]bool{"mineshafts": true, "buried_treasures": true, "nether_fossils": true, "ruined_portals": true, "ocean_ruins": true, "shipwrecks": true}

// Sets — набори структур виміру в цій версії.
func (m *Map) Sets(dim string) []string {
	var out []string
	for id := range m.prof.Sets {
		want := setDim[id]
		if want == "" {
			want = Overworld
		}
		if want != dim && !(id == "ruined_portals" && dim == Nether) || m.ver < ver120 && id == "trail_ruins" || m.ver < ver119 && id == "ancient_cities" {
			continue
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Structures — структури набору в прямокутнику чанків [x0, x1) × [z0, z1).
func (m *Map) Structures(dim, set string, x0, z0, x1, z1 int) []Place {
	s := m.prof.Sets[set]
	if s == nil {
		return []Place{}
	}
	if s.Place.Type == "concentric_rings" {
		out := []Place{}
		for _, p := range m.Strongholds() {
			if p.X>>4 >= x0 && p.X>>4 < x1 && p.Z>>4 >= z0 && p.Z>>4 < z1 {
				out = append(out, p)
			}
		}
		return out
	}
	p := &s.Place
	out := []Place{}
	for rz := floorDiv(z0, p.Spacing); rz <= floorDiv(z1-1, p.Spacing); rz++ {
		for rx := floorDiv(x0, p.Spacing); rx <= floorDiv(x1-1, p.Spacing); rx++ {
			x, z := p.candidate(m.Seed, rx, rz)
			if x < x0 || x >= x1 || z < z0 || z >= z1 || !p.frequent(m.Seed, x, z) || m.excluded(p, x, z) {
				continue
			}
			if id := m.choose(s, dim, set, x, z); id != "" {
				out = append(out, Place{ID: "minecraft:" + id, X: x*16 + 8, Z: z*16 + 8})
			}
		}
	}
	return out
}

func (m *Map) excluded(p *placement, x, z int) bool {
	if p.Exclusion == nil {
		return false
	}
	other := m.prof.Sets[p.Exclusion.Other]
	n := p.Exclusion.Chunks
	for i := x - n; i <= x+n; i++ {
		for j := z - n; j <= z+n; j++ {
			if other.Place.isStart(m.Seed, i, j) {
				return true
			}
		}
	}
	return false
}

// choose вибирає структуру набору так само, як гра: за вагою, а якщо біом не пасує — наступну.
func (m *Map) choose(s *structureSet, dim, set string, x, z int) string {
	biome := m.Biome(dim, x*16+8, z*16+8)
	if set == "ancient_cities" {
		if !m.deepDark(x*16+8, z*16+8) {
			return ""
		}
		biome = "deep_dark"
	}
	if set == "end_cities" && m.island(x*2+1, z*2+1) < 40 {
		return ""
	}
	if len(s.List) == 1 {
		if s.List[0].in[biome] {
			return s.List[0].ID
		}
		return ""
	}
	list := append([]*structure{}, s.List...)
	r := featureSeed(m.Seed, x, z)
	total := int32(0)
	for _, e := range list {
		total += e.Weight
	}
	for len(list) > 0 {
		n, i := r.intn(total), 0
		for ; i < len(list)-1; i++ {
			if n -= list[i].Weight; n < 0 {
				break
			}
		}
		if list[i].in[biome] {
			return list[i].ID
		}
		total -= list[i].Weight
		list = append(list[:i], list[i+1:]...)
	}
	return ""
}

// deepDark — чи є на висоті давнього міста (y = -27) біом глибокої темряви.
func (m *Map) deepDark(x, z int) bool {
	fx, fz := float64(x>>2), float64(z>>2)
	sx, sz := fx+m.shift.at(fx, 0, fz)*4, fz+m.shift.at(fz, fx, 0)*4
	eros, ridge := m.eros.at(sx, 0, sz), m.ridge.at(sx, 0, sz)
	folded := -(math.Abs(math.Abs(ridge)-0.6666667) - 0.33333334) * 3
	const at = 1.5 - 3.0*(64-27)/384
	depth := at - 0.50375 + heights().at([4]float64{m.cont.at(sx, 0, sz), eros, folded, ridge})
	over := max(eros+0.375, 0)
	return math.Hypot(depth-1.1, over) < math.Abs(depth-1)
}

// Strongholds — фортеці з порталом Краю, від найближчих до центру.
func (m *Map) Strongholds() []Place {
	m.once.Do(func() { m.strongholds = m.findStrongholds() })
	return m.strongholds
}

func (m *Map) findStrongholds() []Place {
	s := m.prof.Sets["strongholds"]
	p := &s.Place
	good := map[string]bool{}
	for _, b := range p.Preferred {
		good[b] = true
	}
	r := newLegacy(m.Seed)
	angle := r.float() * math.Pi * 2
	spread, ring, inRing := 3, 0, 0
	out := make([]Place, 0, p.Count)
	for i := range p.Count {
		d := float64(4*p.Distance) + float64(p.Distance*ring*6) + (r.float()-0.5)*float64(p.Distance)*2.5
		cx, cz := int(math.Floor(math.Cos(angle)*d+0.5)), int(math.Floor(math.Sin(angle)*d+0.5))
		own := newLegacy(r.next64())
		x, z := cx*16+8, cz*16+8
		// Точний пошук біома дорогий: далекі фортеці показуємо приблизно.
		if i < 9 {
			x, z = m.nearBiome(x, z, good, own)
		}
		out = append(out, Place{ID: "minecraft:stronghold", X: x>>4*16 + 8, Z: z>>4*16 + 8, Rough: true})
		angle += math.Pi * 2 / float64(spread)
		if inRing++; inRing == spread {
			ring++
			inRing = 0
			spread += 2 * spread / (ring + 1)
			spread = min(spread, p.Count-i)
			angle += r.float() * math.Pi * 2
		}
	}
	return out
}

func (m *Map) nearBiome(x, z int, good map[string]bool, r *legacy) (int, int) {
	qx, qz, n := x>>2, z>>2, int32(0)
	bx, bz := x, z
	for j := -28; j <= 28; j++ {
		for i := -28; i <= 28; i++ {
			if good[m.Biome(Overworld, (qx+i)<<2, (qz+j)<<2)] {
				if n == 0 || r.intn(n+1) == 0 {
					bx, bz = (qx+i)<<2, (qz+j)<<2
				}
				n++
			}
		}
	}
	return bx, bz
}

// SlimeChunk — чанк, де на глибині з'являються слизні (однаково в усіх версіях).
func SlimeChunk(seed int64, x, z int) bool {
	a, b := int32(x), int32(z)
	return newLegacy((seed+int64(a*a*4987142)+int64(a*5947611)+int64(b*b)*4392871+int64(b*389711))^987234911).intn(10) == 0
}
