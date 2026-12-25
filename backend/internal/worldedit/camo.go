package worldedit

import (
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// Copycat (Create, Copycats+) і FramedBlocks — порожні каркаси: блок, на який вони схожі, записано в даних блока.
// На карті малюється саме він.

// camoSkip — для читання даних блоків решта чанка не потрібна.
var camoSkip = func() map[string]bool {
	m := map[string]bool{"sections": true, "Sections": true, "structures": true, "Structures": true, "Biomes": true}
	for k := range viewSkip {
		m[k] = true
	}
	delete(m, "block_entities")
	delete(m, "TileEntities")
	return m
}()

// wearsCamo — чи може блок мати чужий вигляд.
func wearsCamo(name string) bool {
	return strings.HasPrefix(name, "framedblocks:") || strings.Contains(name, "copycat")
}

// camoOf — на що схожий блок із цими даними; "" — каркас порожній.
func camoOf(block string, be *nbt.Compound) string {
	name := func(c *nbt.Compound) string {
		if c == nil {
			return ""
		}
		n, _ := stateName(c)
		if isAir(n) || wearsCamo(n) {
			return ""
		}
		return n
	}
	first := func(list ...string) string {
		for _, n := range list {
			if n != "" {
				return n
			}
		}
		return ""
	}
	camo := func(key string) string {
		c := be.Compound(key)
		if c == nil {
			return ""
		}
		return first(name(c.Compound("state")), name(c))
	}
	one := first(camo("camo"), name(be.Compound("camo_state")))
	two := first(camo("camo_two"), name(be.Compound("camo_state_two")))
	if block == "framedblocks:framed_double_slab" { // друга половина — верхня
		one, two = two, one
	}
	if n := first(name(be.Compound("Material")), one, two); n != "" {
		return n
	}
	parts := be.Compound("material_data")
	if parts == nil {
		return ""
	}
	of := func(c *nbt.Compound) string {
		if c == nil {
			return ""
		}
		return name(c.Compound("material"))
	}
	if n := first(of(parts.Compound("top")), of(parts.Compound("positive_layers"))); n != "" {
		return n
	}
	for _, e := range parts.Entries {
		if c, ok := e.Value.(*nbt.Compound); ok {
			if n := of(c); n != "" {
				return n
			}
		}
	}
	return ""
}

type camoSlab struct {
	s     *slab
	names []string
}

// dress замінює каркаси блоками, на які вони схожі. Дані блоків читаються лише для чанків, де каркаси є.
func (c chunk) dress(slabs []camoSlab) {
	at := map[int]*camoSlab{}
	for i := range slabs {
		for _, n := range slabs[i].names {
			if wearsCamo(n) {
				at[slabs[i].s.y] = &slabs[i]
				break
			}
		}
	}
	if len(at) == 0 || c.raw == nil {
		return
	}
	root, err := nbt.DecodeView(c.raw, camoSkip)
	if err != nil {
		return
	}
	level := openChunk(root).level
	type spot struct {
		s    *camoSlab
		name string
	}
	index := map[spot]uint16{}
	for _, be := range level.List(key(level, "block_entities", "TileEntities")).Compounds() {
		x, _ := be.Int("x")
		y, _ := be.Int("y")
		z, _ := be.Int("z")
		p := at[int(y)>>4]
		if p == nil {
			continue
		}
		i := int(y&15)<<8 | int(z&15)<<4 | int(x&15)
		if int(p.s.idx[i]) >= len(p.names) {
			continue
		}
		block := p.names[p.s.idx[i]]
		if !wearsCamo(block) {
			continue
		}
		name := camoOf(block, be)
		if name == "" {
			continue
		}
		n, ok := index[spot{p, name}]
		if !ok {
			n = uint16(len(p.names))
			index[spot{p, name}] = n
			p.names = append(p.names, name)
		}
		p.s.idx[i] = n
	}
}
