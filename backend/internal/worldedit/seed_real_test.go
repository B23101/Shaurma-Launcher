package worldedit

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
	"shaurma-launcher-backend/internal/seedmap"
)

// TestSeedAgainstRealWorlds звіряє прогноз за seed із тим, що згенерувала гра (копії в SHAURMA_TEST_WORLDS).
func TestSeedAgainstRealWorlds(t *testing.T) {
	root := os.Getenv("SHAURMA_TEST_WORLDS")
	if root == "" {
		t.Skip("немає SHAURMA_TEST_WORLDS")
	}
	worlds, _ := os.ReadDir(root)
	for _, e := range worlds {
		w := World{filepath.Join(root, e.Name())}
		info, _ := w.ReadInfo()
		if info.Generator != "overworld" || !seedmap.Supported(info.DataVersion) {
			continue
		}
		seed, _ := strconv.ParseInt(info.Seed, 10, 64)
		m := seedmap.New(seed, info.DataVersion, false)
		for _, d := range w.Dims() {
			same, all := 0, 0
			real, have := map[[3]string]bool{}, map[anvil.Pos]bool{}
			for _, pos := range w.Regions(d) {
				reg, err := anvil.Open(w.path(d, "region"), pos)
				if err != nil {
					continue
				}
				for i, c := range reg.Chunks {
					if c == nil {
						continue
					}
					raw, _ := c.Raw()
					r, err := nbt.DecodeView(raw, viewSkip)
					if err != nil {
						continue
					}
					ch := openChunk(r)
					at := anvil.ChunkAt(pos, i)
					if ch.status() == "minecraft:empty" || ch.status() == "" {
						continue
					}
					have[at] = true
					for _, s := range ch.structures() {
						real[[3]string{s.ID, strconv.Itoa(s.X), strconv.Itoa(s.Z)}] = true
					}
					if ch.full() {
						b := ch.biomes()
						for _, p := range [][2]int{{2, 2}, {10, 6}, {6, 14}} {
							y := 80
							if d.ID != seedmap.Overworld {
								y = 64
							}
							all++
							if b(p[0], y, p[1]) == "minecraft:"+m.Biome(d.ID, at.X*16+p[0], at.Z*16+p[1]) {
								same++
							}
						}
					}
				}
			}
			if all == 0 {
				continue
			}
			hit, extra := map[string]int{}, map[string]int{}
			total := map[string]int{}
			for k := range real {
				total[k[0]]++
			}
			x0, z0, x1, z1 := 1<<30, 1<<30, -1<<30, -1<<30
			for p := range have {
				x0, z0, x1, z1 = min(x0, p.X), min(z0, p.Z), max(x1, p.X+1), max(z1, p.Z+1)
			}
			for _, set := range m.Sets(d.ID) {
				for _, p := range m.Structures(d.ID, set, x0, z0, x1, z1) {
					if !have[anvil.Pos{X: p.X >> 4, Z: p.Z >> 4}] {
						continue
					}
					if real[[3]string{p.ID, strconv.Itoa(p.X), strconv.Itoa(p.Z)}] {
						hit[p.ID]++
					} else {
						extra[p.ID]++
					}
				}
			}
			t.Logf("%s %s %s: біоми %.1f%% з %d", e.Name(), info.Version, d.ID, float64(same)*100/float64(all), all)
			for id, n := range total {
				t.Logf("    %-40s у світі %d, вгадано %d, зайвих %d", id, n, hit[id], extra[id])
				delete(extra, id)
			}
			t.Logf("    лише в прогнозі: %v", extra)
		}
	}
}
