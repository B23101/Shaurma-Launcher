package worldedit

import (
	"errors"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

// verBiomes — 1.18: біоми лежать палітрою в секціях.
const verBiomes = 2860

// SetBiome ставить один біом у всіх секціях вибраних чанків. Блоки не змінюються.
func (w World) SetBiome(s *Stage, d Dim, chunks []anvil.Pos, biome string) error {
	for pos, list := range byRegion(chunks) {
		reg, err := anvil.Open(w.path(d, "region"), pos)
		if err != nil {
			return err
		}
		n := 0
		for _, i := range list {
			if reg.Chunks[i] == nil {
				continue
			}
			c, err := decodeChunk(reg.Chunks[i])
			if err != nil {
				return err
			}
			changed, err := c.setBiome(biome)
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			if reg.Chunks[i], err = packChunk(c.root); err != nil {
				return err
			}
			n++
		}
		if n == 0 {
			continue
		}
		s.Chunks += n
		if err := w.save(s, d, "region", reg); err != nil {
			return err
		}
	}
	return nil
}

func (c chunk) setBiome(biome string) (bool, error) {
	if c.ver < verBiomes {
		return false, errors.New("біом можна змінити у світах 1.18 і новіших")
	}
	if err := c.editable(); err != nil {
		return false, err
	}
	changed := false
	for _, sec := range c.sections() {
		b := sec.Compound("biomes")
		if b == nil {
			b = sec.Compound("noise_biomes")
		}
		l := b.List("palette")
		if l == nil {
			continue
		}
		if len(l.Items) == 1 {
			if old, _ := stateName(l.Items[0]); old == biome {
				continue
			}
		}
		b.Set("palette", &nbt.List{Elem: nbt.TagString, Items: []any{nbt.String(biome)}})
		b.Delete("data")
		changed = true
	}
	return changed, nil
}
