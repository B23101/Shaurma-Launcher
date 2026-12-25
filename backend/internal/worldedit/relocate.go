package worldedit

import (
	"math"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

// relocate переписує абсолютні координати всередині чанка після перенесення на (dx, dz) блоків.
// keep — чи переїхав разом із ним інший чанк (старі координати): посилання на решту прибираються.
func relocate(root *nbt.Root, kind string, dx, dz int, keep func(anvil.Pos) bool) error {
	c := openChunk(root)
	if err := c.editable(); err != nil {
		return err
	}
	m := mover{int32(dx), int32(dz)}
	switch kind {
	case "entities":
		pos, ok := root.Get("Position").([]int32)
		if !ok || len(pos) != 2 {
			return ErrFormat
		}
		pos[0] += m.dx / 16
		pos[1] += m.dz / 16
		m.entities(root.List(key(root.Compound, "Entities", "entities")))
		return nil
	case "poi":
		secs := root.Compound.Compound(key(root.Compound, "Sections", "sections"))
		if secs == nil {
			return nil
		}
		for _, e := range secs.Entries {
			sec, _ := e.Value.(*nbt.Compound)
			for _, r := range sec.List(key(sec, "Records", "records")).Compounds() {
				if !m.array(r, "pos") {
					return ErrFormat
				}
			}
		}
		return nil
	}
	x, okX := c.level.Get("xPos").(int32)
	z, okZ := c.level.Get("zPos").(int32)
	if !okX || !okZ {
		return ErrFormat
	}
	c.level.Set("xPos", x+m.dx/16)
	c.level.Set("zPos", z+m.dz/16)
	for _, be := range c.level.List(key(c.level, "block_entities", "TileEntities")).Compounds() {
		m.pair(be, "x", "z")
		for _, k := range []string{"flower_pos", "FlowerPos"} {
			m.array(be, k)
			m.pair(be.Compound(k), "X", "Z")
		}
	}
	for _, k := range []string{"block_ticks", "fluid_ticks", "TileTicks", "LiquidTicks"} {
		for _, t := range c.level.List(k).Compounds() {
			m.pair(t, "x", "z")
		}
	}
	m.entities(c.level.List(key(c.level, "Entities", "entities")))
	m.structures(c.level.Compound(key(c.level, "structures", "Structures")), keep)
	return nil
}

type mover struct{ dx, dz int32 }

func (m mover) pair(c *nbt.Compound, x, z string) {
	vx, okX := c.Get(x).(int32)
	vz, okZ := c.Get(z).(int32)
	if okX && okZ {
		c.Set(x, vx+m.dx)
		c.Set(z, vz+m.dz)
	}
}

// array — [x, y, z] у полі.
func (m mover) array(c *nbt.Compound, name string) bool {
	v, ok := c.Get(name).([]int32)
	if !ok || len(v) != 3 {
		return false
	}
	v[0] += m.dx
	v[2] += m.dz
	return true
}

func (m mover) entities(l *nbt.List) {
	for _, e := range l.Compounds() {
		m.entity(e, 0)
	}
}

// Прив'язки істот до місця: рамка на стіні, повідець, вулик, дім.
var (
	entityPairs  = [][2]string{{"TileX", "TileZ"}, {"SleepingX", "SleepingZ"}, {"APX", "APZ"}, {"HomePosX", "HomePosZ"}, {"TravelPosX", "TravelPosZ"}, {"BoundX", "BoundZ"}, {"AX", "AZ"}}
	entityArrays = []string{"block_pos", "sleeping_pos", "home_pos", "hive_pos", "flower_pos", "patrol_target", "bound_pos", "anchor_pos", "beam_target", "leash", "wander_target"}
	entityPoints = []string{"HivePos", "FlowerPos", "PatrolTarget", "WanderTarget", "BeamTarget", "Leash"}
)

func (m mover) entity(e *nbt.Compound, depth int) {
	if e == nil || depth > 32 {
		return
	}
	if pos := e.List("Pos"); pos != nil && len(pos.Items) == 3 {
		x, okX := pos.Items[0].(float64)
		z, okZ := pos.Items[2].(float64)
		if okX && okZ && !math.IsNaN(x) && !math.IsNaN(z) {
			pos.Items[0], pos.Items[2] = x+float64(m.dx), z+float64(m.dz)
		}
	}
	for _, p := range entityPairs {
		m.pair(e, p[0], p[1])
	}
	for _, k := range entityArrays {
		m.array(e, k)
	}
	for _, k := range entityPoints {
		m.pair(e.Compound(k), "X", "Z")
	}
	if mem := e.Compound("Brain").Compound("memories"); mem != nil {
		for _, x := range mem.Entries {
			v, _ := x.Value.(*nbt.Compound)
			m.array(v.Compound("value"), "pos")
		}
	}
	for _, p := range e.List("Passengers").Compounds() {
		m.entity(p, depth+1)
	}
}

func (m mover) structures(st *nbt.Compound, keep func(anvil.Pos) bool) {
	if st == nil {
		return
	}
	if starts := st.Compound(key(st, "starts", "Starts")); starts != nil {
		for _, e := range starts.Entries {
			s, _ := e.Value.(*nbt.Compound)
			if s == nil || !s.Has("ChunkX") {
				continue
			}
			cx, okX := s.Get("ChunkX").(int32)
			cz, okZ := s.Get("ChunkZ").(int32)
			if okX && okZ {
				s.Set("ChunkX", cx+m.dx/16)
				s.Set("ChunkZ", cz+m.dz/16)
			}
			m.box(s)
			for _, ch := range s.List(key(s, "Children", "children")).Compounds() {
				m.box(ch)
				m.pair(ch, "PosX", "PosZ")
				m.pair(ch, "TPX", "TPZ")
				for _, j := range ch.List("junctions").Compounds() {
					m.pair(j, "source_x", "source_z")
				}
				if l := ch.List("Entrances"); l != nil {
					for _, it := range l.Items {
						m.shiftBox(it)
					}
				}
			}
		}
	}
	refs := st.Compound("References")
	if refs == nil {
		return
	}
	for i := range refs.Entries {
		list, ok := refs.Entries[i].Value.([]int64)
		if !ok {
			continue
		}
		out := []int64{}
		for _, p := range list {
			at := anvil.Pos{X: int(int32(p)), Z: int(int32(p >> 32))}
			if !keep(at) {
				continue
			}
			x, z := int32(at.X)+m.dx/16, int32(at.Z)+m.dz/16
			out = append(out, int64(uint64(uint32(x))|uint64(uint32(z))<<32))
		}
		refs.Entries[i].Value = out
	}
}

func (m mover) box(c *nbt.Compound) { m.shiftBox(c.Get("BB")) }

func (m mover) shiftBox(v any) {
	if b, ok := v.([]int32); ok && len(b) == 6 {
		b[0] += m.dx
		b[2] += m.dz
		b[3] += m.dx
		b[5] += m.dz
	}
}
