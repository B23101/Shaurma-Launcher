package blockinfo

import (
	"encoding/json"
	"image"
	"strconv"
	"strings"
	"sync"
)

// biomeStore — кольори біомів, прочитані з модів.
type biomeStore struct {
	mu    sync.Mutex
	known map[string][3]uint32
	maps  [2]*image.NRGBA // grass і foliage з клієнтського jar
	ready bool
}

// BiomeTint — кольори трави, листя й води. Для біомів модів вони беруться з файлу біома так само, як це робить гра:
// сталий колір або температура й вологість.
func (c *Catalog) BiomeTint(biome string) (grass, foliage, water uint32) {
	ns, path := splitID(biome)
	if ns == "minecraft" || biome == "" {
		return BiomeTint(biome)
	}
	c.biomes.mu.Lock()
	defer c.biomes.mu.Unlock()
	if t, ok := c.biomes.known[biome]; ok {
		return t[0], t[1], t[2]
	}
	grass, foliage, water = BiomeTint(biome)
	s := c.session()
	defer s.close()
	var b struct {
		Temperature *float64 `json:"temperature"`
		Downfall    float64  `json:"downfall"`
		Effects     struct {
			Grass    json.RawMessage `json:"grass_color"`
			Foliage  json.RawMessage `json:"foliage_color"`
			Water    json.RawMessage `json:"water_color"`
			Modifier string          `json:"grass_color_modifier"`
		} `json:"effects"`
	}
	if json.Unmarshal(s.file(ns, "data/"+ns+"/worldgen/biome/"+path+".json", 1<<20), &b) == nil && b.Temperature != nil {
		if !c.biomes.ready {
			c.biomes.ready = true
			c.biomes.maps[0] = loadTexture(s.read, "minecraft:colormap/grass")
			c.biomes.maps[1] = loadTexture(s.read, "minecraft:colormap/foliage")
		}
		grass = colormap(c.biomes.maps[0], *b.Temperature, b.Downfall, grass)
		foliage = colormap(c.biomes.maps[1], *b.Temperature, b.Downfall, foliage)
		grass = biomeColor(b.Effects.Grass, grass)
		foliage = biomeColor(b.Effects.Foliage, foliage)
		water = biomeColor(b.Effects.Water, water)
		switch b.Effects.Modifier {
		case "dark_forest":
			grass = (grass&0xFEFEFE + 0x28340A) >> 1
		case "swamp":
			grass = 0x6A7039
		}
	}
	if c.biomes.known == nil {
		c.biomes.known = map[string][3]uint32{}
	}
	c.biomes.known[biome] = [3]uint32{grass, foliage, water}
	return grass, foliage, water
}

// biomeColor читає число або запис «#rrggbb».
func biomeColor(raw json.RawMessage, def uint32) uint32 {
	var n int64
	if json.Unmarshal(raw, &n) == nil && raw != nil {
		return uint32(n) & 0xFFFFFF
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32); err == nil {
			return uint32(v) & 0xFFFFFF
		}
	}
	return def
}

func colormap(img *image.NRGBA, temperature, downfall float64, def uint32) uint32 {
	if img == nil || img.Rect.Dx() < 256 || img.Rect.Dy() < 256 {
		return def
	}
	t := min(max(temperature, 0), 1)
	d := min(max(downfall, 0), 1) * t
	p := img.NRGBAAt(int((1-t)*255), int((1-d)*255))
	return uint32(p.R)<<16 | uint32(p.G)<<8 | uint32(p.B)
}
