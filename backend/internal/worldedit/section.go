package worldedit

import (
	"errors"
	"math/bits"
	"strconv"

	"shaurma-launcher-backend/internal/nbt"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// ErrFormat — формат чанка невідомий: правити його не можна.
var ErrFormat = errors.New("формат цього чанка лаунчеру невідомий, тому змінювати його небезпечно")

// chunk — розібраний чанк. level — місце, де лежать дані (корінь або Level до 1.18).
type chunk struct {
	root  *nbt.Root
	level *nbt.Compound
	ver   int64
	raw   []byte // розпакований чанк: з нього дочитуються дані блоків
}

func openChunk(root *nbt.Root) chunk {
	c := chunk{root: root, level: root.Compound}
	if l := root.Compound.Compound("Level"); l != nil {
		c.level = l
	}
	c.ver, _ = root.Int("DataVersion")
	return c
}

// key повертає ту з назв поля, яка є в чанку: у 1.18 і 26.4 їх перейменовували.
func key(c *nbt.Compound, names ...string) string {
	for _, n := range names {
		if c.Has(n) {
			return n
		}
	}
	return ""
}

func (c chunk) sections() []*nbt.Compound {
	return c.level.List(key(c.level, "sections", "Sections")).Compounds()
}

func (c chunk) status() string { return c.level.Str(key(c.level, "status", "Status")) }

// full — чанк згенеровано повністю.
func (c chunk) full() bool {
	switch c.status() {
	case "", "minecraft:full", "full", "fullchunk", "postprocessed":
		return true
	}
	return false
}

// palette — список станів секції та назви полів, у яких вони лежать.
type palette struct {
	list *nbt.List
	data []int64
}

// paletteOf — nil, якщо секція без блоків.
func (c chunk) paletteOf(sec *nbt.Compound) *palette {
	if bs := sec.Compound("block_states"); bs != nil {
		if l := bs.List("palette"); l != nil {
			data, _ := bs.Get("data").([]int64)
			return &palette{l, data}
		}
		return nil
	}
	if l := sec.List("Palette"); l != nil {
		data, _ := sec.Get("BlockStates").([]int64)
		return &palette{l, data}
	}
	return nil
}

// stateName — назва блока із запису палітри. До 26.3: {Name, Properties}; далі рядок, {"": назва} або {id, properties}.
func stateName(it any) (string, bool) {
	switch v := it.(type) {
	case nbt.String:
		return string(v), true
	case *nbt.Compound:
		for _, k := range []string{"Name", "id", ""} {
			if s, ok := v.Get(k).(nbt.String); ok {
				return string(s), true
			}
		}
	}
	return "", false
}

func stateProp(it any, name string) string {
	c, _ := it.(*nbt.Compound)
	p := c.Compound("Properties")
	if p == nil {
		p = c.Compound("properties")
	}
	return p.Str(name)
}

// plainState — блок без властивостей у тому самому вигляді, що й старий запис: гра підставить типові властивості.
func plainState(old any, name string) (any, bool) {
	switch v := old.(type) {
	case nbt.String:
		return nbt.String(name), true
	case *nbt.Compound:
		field := ""
		if v.Has("Name") {
			field = "Name"
		} else if !v.Has("id") && !v.Has("") {
			return nil, false
		}
		return &nbt.Compound{Entries: []nbt.Entry{{Name: field, Value: nbt.String(name)}}}, true
	}
	return nil, false
}

// unpack розкладає індекси палітри. false — довжина даних не відповідає жодній розрядності.
func unpack(data []int64, paletteLen int, ver int64, out *[4096]uint16) bool {
	if len(data) == 0 {
		*out = [4096]uint16{}
		return paletteLen <= 1
	}
	width := max(4, bits.Len(uint(paletteLen-1)))
	if ver < verNoSpan {
		if len(data)%64 != 0 {
			return false
		}
		width = len(data) / 64
		if width < 1 || width > 16 {
			return false
		}
		mask := uint64(1)<<width - 1
		for i := range out {
			bit := i * width
			at, off := bit>>6, bit&63
			v := uint64(data[at]) >> off
			if off+width > 64 {
				v |= uint64(data[at+1]) << (64 - off)
			}
			out[i] = uint16(v & mask)
		}
	} else {
		longs := func(w int) int { per := 64 / w; return (4096 + per - 1) / per }
		if longs(width) != len(data) {
			for width = 1; width <= 16 && longs(width) != len(data); width++ {
			}
			if width > 16 {
				return false
			}
		}
		per, mask := 64/width, uint64(1)<<width-1
		i := 0
		for _, l := range data {
			v := uint64(l)
			for n := 0; n < per && i < 4096; n++ {
				out[i] = uint16(v & mask)
				v >>= width
				i++
			}
		}
	}
	for _, v := range out {
		if int(v) >= paletteLen {
			return false
		}
	}
	return true
}

func isAir(name string) bool {
	return name == "minecraft:air" || name == "minecraft:cave_air" || name == "minecraft:void_air"
}

// legacySection — секція до 1.13: числові ID.
func legacySection(sec *nbt.Compound, id *[4096]uint16, meta *[4096]uint8) bool {
	blocks, _ := sec.Get("Blocks").([]byte)
	if len(blocks) != 4096 {
		return false
	}
	add, _ := sec.Get("Add").([]byte)
	data, _ := sec.Get("Data").([]byte)
	nibble := func(b []byte, i int) uint16 {
		if len(b) != 2048 {
			return 0
		}
		return uint16(b[i>>1]>>(4*(i&1))) & 15
	}
	for i := range blocks {
		id[i] = uint16(blocks[i]) | nibble(add, i)<<8
		meta[i] = uint8(nibble(data, i))
	}
	return true
}
