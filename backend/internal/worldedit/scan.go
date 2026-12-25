package worldedit

import (
	"bytes"
	"context"
	"path/filepath"
	"sync"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

// Counts — скільки разів трапляється кожен блок.
type Counts struct {
	Blocks map[string]int64 `json:"b"`
	Chunks int              `json:"c"`
	Broken int              `json:"x,omitempty"`
}

// CountRegion рахує блоки одного регіону.
func (w World) CountRegion(ctx context.Context, d Dim, pos anvil.Pos) (Counts, error) {
	out := Counts{Blocks: map[string]int64{}}
	reg, err := anvil.Open(w.path(d, "region"), pos)
	if err != nil {
		return out, err
	}
	out.Broken = len(reg.Broken)
	legacy := sync.OnceValue(w.legacyTable)
	var mu sync.Mutex
	eachChunk(ctx, reg, func(_ int, c *anvil.Chunk) {
		got, ok := countChunk(c, legacy)
		mu.Lock()
		defer mu.Unlock()
		if !ok {
			out.Broken++
			return
		}
		out.Chunks++
		for k, n := range got {
			out.Blocks[k] += n
		}
	})
	return out, ctx.Err()
}

func countChunk(c *anvil.Chunk, legacy func() *legacyTable) (map[string]int64, bool) {
	raw, err := c.Raw()
	if err != nil {
		return nil, false
	}
	root, err := nbt.DecodeView(raw, viewSkip)
	if err != nil {
		return nil, false
	}
	return openChunk(root).count(legacy), true
}

func (c chunk) count(legacy func() *legacyTable) map[string]int64 {
	out := map[string]int64{}
	var idx [4096]uint16
	for _, sec := range c.sections() {
		if p := c.paletteOf(sec); p != nil {
			if !unpack(p.data, len(p.list.Items), c.ver, &idx) {
				continue
			}
			hist := make([]int64, len(p.list.Items))
			for _, v := range idx {
				hist[v]++
			}
			for i, it := range p.list.Items {
				if n, ok := stateName(it); ok && hist[i] > 0 {
					out[n] += hist[i]
				}
			}
			continue
		}
		var id [4096]uint16
		var meta [4096]uint8
		if sec.Has("Blocks") && legacySection(sec, &id, &meta) {
			hist := map[uint32]int64{}
			for i := range id {
				hist[uint32(id[i])<<8|uint32(meta[i])]++
			}
			for k, n := range hist {
				out[legacy().name(uint16(k>>8), uint8(k))] += n
			}
		}
	}
	return out
}

// Found — чанк, у якому є блок.
type Found struct {
	X int   `json:"x"`
	Z int   `json:"z"`
	N int64 `json:"n"`
}

// FindBlock — чанки регіону, де є блок.
func (w World) FindBlock(ctx context.Context, d Dim, pos anvil.Pos, name string) ([]Found, error) {
	reg, err := anvil.Open(w.path(d, "region"), pos)
	if err != nil {
		return nil, err
	}
	legacy := sync.OnceValue(w.legacyTable)
	var mu sync.Mutex
	var out []Found
	eachChunk(ctx, reg, func(i int, c *anvil.Chunk) {
		raw, err := c.Raw()
		if err != nil {
			return
		}
		// Швидкий відсів: сучасні чанки містять назву блока текстом.
		if !bytes.Contains(raw, []byte(name)) && !bytes.Contains(raw, []byte("\x07\x00\x06Blocks")) {
			return
		}
		root, err := nbt.DecodeView(raw, viewSkip)
		if err != nil {
			return
		}
		if n := openChunk(root).count(legacy)[name]; n > 0 {
			at := anvil.ChunkAt(pos, i)
			mu.Lock()
			out = append(out, Found{at.X, at.Z, n})
			mu.Unlock()
		}
	})
	return out, ctx.Err()
}

// ChunkInfo — подробиці чанка для панелі карти.
type ChunkInfo struct {
	X          int         `json:"x"`
	Z          int         `json:"z"`
	Exists     bool        `json:"exists"`
	Broken     bool        `json:"broken"`
	Status     string      `json:"status,omitempty"`
	Full       bool        `json:"full"`
	Inhabited  int64       `json:"inhabited"` // тіки
	Saved      int64       `json:"saved"`     // unix, с
	Size       int         `json:"size"`
	BlockEnts  int         `json:"blockEntities"`
	Entities   int         `json:"entities"`
	Structures []Structure `json:"structures"`
	Biome      string      `json:"biome,omitempty"`
}

// Chunk читає подробиці одного чанка.
func (w World) Chunk(d Dim, at anvil.Pos) (ChunkInfo, error) {
	out := ChunkInfo{X: at.X, Z: at.Z, Structures: []Structure{}}
	pos, i := anvil.RegionOf(at.X, at.Z), anvil.Index(at.X, at.Z)
	reg, err := anvil.Open(w.path(d, "region"), pos)
	if err != nil {
		return out, err
	}
	for _, b := range reg.Broken {
		if b == i {
			out.Exists, out.Broken = true, true
			return out, nil
		}
	}
	c := reg.Chunks[i]
	if c == nil {
		return out, nil
	}
	out.Exists, out.Saved, out.Size = true, int64(c.Time), len(c.Data)
	raw, err := c.Raw()
	if err != nil {
		out.Broken = true
		return out, nil
	}
	root, err := nbt.Decode(raw)
	if err != nil {
		out.Broken = true
		return out, nil
	}
	ch := openChunk(root)
	out.Status, out.Full = ch.status(), ch.full()
	out.Inhabited, _ = ch.level.Int("InhabitedTime")
	if l := ch.level.List(key(ch.level, "block_entities", "TileEntities")); l != nil {
		out.BlockEnts = len(l.Items)
	}
	if l := ch.level.List(key(ch.level, "Entities", "entities")); l != nil {
		out.Entities = len(l.Items)
	}
	out.Structures = append(out.Structures, ch.structures()...)
	out.Biome = ch.biomes()(8, 64, 8)
	if ent, err := anvil.Open(filepath.Join(w.Dir, d.Dir, "entities"), pos); err == nil && ent.Chunks[i] != nil {
		if raw, err := ent.Chunks[i].Raw(); err == nil {
			if root, err := nbt.Decode(raw); err == nil {
				if l := root.List(key(root.Compound, "Entities", "entities")); l != nil {
					out.Entities += len(l.Items)
				}
			}
		}
	}
	return out, nil
}
