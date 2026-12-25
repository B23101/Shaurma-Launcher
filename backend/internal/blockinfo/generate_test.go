package blockinfo

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"image/color"
)

// TestGenerateVanilla оновлює vanilla_blocks.json: SHAURMA_GEN_JARS=<клієнтські jar через ;, новіші першими>.
func TestGenerateVanilla(t *testing.T) {
	jars := os.Getenv("SHAURMA_GEN_JARS")
	if jars == "" {
		t.Skip("немає SHAURMA_GEN_JARS")
	}
	out := vanillaData{Blocks: map[string]string{}, Biomes: map[string][3]string{}}
	for _, path := range strings.Split(jars, ";") {
		c := NewCatalog(path, true, "", nil)
		s := c.session()
		for id := range c.van.blocks {
			if _, ok := out.Blocks[id]; ok {
				continue
			}
			l, _, ok := lookOf(s.read, id)
			if !ok {
				if !strings.HasSuffix(id, "air") {
					t.Logf("без кольору: %s", id)
				}
				out.Blocks[id] = "000000t"
				continue
			}
			v := hex6(l.RGB)
			switch l.Tint {
			case TintGrass:
				v += "g"
			case TintFoliage:
				v += "f"
			}
			if l.Thin {
				v += "t"
			}
			out.Blocks[id] = v
		}
		j := s.open([2]string{path, ""})
		maps := map[string]func(x, y int) color.NRGBA{}
		for _, n := range []string{"grass", "foliage"} {
			img := loadTexture(s.read, "colormap/"+n)
			if img == nil {
				t.Fatal("немає colormap")
			}
			maps[n] = func(x, y int) color.NRGBA { return img.NRGBAAt(x, y) }
		}
		for name, f := range j.files {
			b, ok := strings.CutPrefix(name, "data/minecraft/worldgen/biome/")
			if !ok || !strings.HasSuffix(b, ".json") {
				continue
			}
			b = strings.TrimSuffix(b, ".json")
			if _, ok := out.Biomes[b]; ok {
				continue
			}
			var d map[string]any
			_ = json.Unmarshal(readZip(f, 1<<20), &d)
			temp, _ := d["temperature"].(float64)
			rain, _ := d["downfall"].(float64)
			temp, rain = min(max(temp, 0), 1), min(max(rain, 0), 1)
			rain *= temp
			x, y := int((1-temp)*255), int((1-rain)*255)
			pick := func(n string) string {
				c := maps[n](x, y)
				return hex6(uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B))
			}
			v := [3]string{pick("grass"), pick("foliage"), "3f76e4"}
			over := func(i int, x any) {
				switch n := x.(type) {
				case float64:
					v[i] = hex6(uint32(n))
				case string:
					v[i] = strings.ToLower(strings.TrimPrefix(n, "#"))
				}
			}
			if e, ok := d["effects"].(map[string]any); ok {
				over(0, e["grass_color"])
				over(1, e["foliage_color"])
				over(2, e["water_color"])
				switch e["grass_color_modifier"] {
				case "swamp":
					v[0] = "6a7039"
				case "dark_forest":
					v[0] = "507a32"
				}
			}
			out.Biomes[b] = v
		}
		s.close()
	}
	raw, _ := json.MarshalIndent(out, "", " ")
	if err := os.WriteFile("vanilla_blocks.json", append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	thin := []string{}
	for id, v := range out.Blocks {
		if strings.HasSuffix(v, "t") {
			thin = append(thin, strings.TrimPrefix(id, "minecraft:"))
		}
	}
	sort.Strings(thin)
	t.Logf("%d блоків, %d біомів; прозорі: %v", len(out.Blocks), len(out.Biomes), thin)
}
