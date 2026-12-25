package worldedit

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

func apply(t *testing.T, w World, s *Stage) {
	t.Helper()
	for _, x := range s.Writes {
		dst := filepath.Join(w.Dir, filepath.FromSlash(x.Path))
		if x.From == "" {
			if err := os.Remove(dst); err != nil {
				t.Fatal(err)
			}
			continue
		}
		b, err := os.ReadFile(x.From)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func comp(kv ...any) *nbt.Compound {
	c := &nbt.Compound{}
	for i := 0; i < len(kv); i += 2 {
		c.Entries = append(c.Entries, nbt.Entry{Name: kv[i].(string), Value: kv[i+1]})
	}
	return c
}

func list(elem byte, items ...any) *nbt.List { return &nbt.List{Elem: elem, Items: items} }

// Три записи палітри: до 26.3, рядками й об'єктами з 26.3.
func palettes() map[string]*nbt.List {
	return map[string]*nbt.List{
		"Name":   list(nbt.TagCompound, comp("Name", nbt.String("minecraft:air")), comp("Name", nbt.String("minecraft:chest"), "Properties", comp("facing", nbt.String("north"))), comp("Name", nbt.String("minecraft:stone"))),
		"string": list(nbt.TagString, nbt.String("minecraft:air"), nbt.String("minecraft:chest"), nbt.String("minecraft:stone")),
		"id":     list(nbt.TagCompound, comp("", nbt.String("minecraft:air")), comp("id", nbt.String("minecraft:chest"), "properties", comp("facing", nbt.String("north"))), comp("", nbt.String("minecraft:stone"))),
	}
}

func makeWorld(t *testing.T, pal *nbt.List, at anvil.Pos) World {
	t.Helper()
	w := World{t.TempDir()}
	data := make([]int64, 256)
	data[0] = 0x21 // (0,0,0) — скриня, (1,0,0) — камінь
	x, z := int32(at.X), int32(at.Z)
	root := &nbt.Root{Compound: comp("DataVersion", int32(3465), "xPos", x, "zPos", z, "Status", nbt.String("minecraft:full"),
		"isLightOn", int8(1), "Heightmaps", comp("WORLD_SURFACE", []int64{1}),
		"sections", list(nbt.TagCompound, comp("Y", int8(0), "block_states", comp("palette", pal, "data", data), "BlockLight", []byte{1})),
		"block_entities", list(nbt.TagCompound, comp("id", nbt.String("minecraft:chest"), "x", x*16, "y", int32(0), "z", z*16),
			comp("id", nbt.String("minecraft:furnace"), "x", x*16+5, "y", int32(0), "z", z*16)),
		"structures", comp("starts", comp("minecraft:igloo", comp("id", nbt.String("minecraft:igloo"), "ChunkX", x, "ChunkZ", z,
			"Children", list(nbt.TagCompound, comp("BB", []int32{x * 16, 0, z * 16, x*16 + 7, 5, z*16 + 7})))),
			"References", comp("minecraft:igloo", []int64{int64(uint64(uint32(x)) | uint64(uint32(z))<<32), 777})))}
	c, err := packChunk(root)
	if err != nil {
		t.Fatal(err)
	}
	ent, err := packChunk(&nbt.Root{Compound: comp("DataVersion", int32(3465), "Position", []int32{x, z}, "Entities",
		list(nbt.TagCompound, comp("id", nbt.String("minecraft:cow"), "Pos", list(nbt.TagDouble, float64(x)*16+1.5, 64.0, float64(z)*16+2.5))))})
	if err != nil {
		t.Fatal(err)
	}
	pos := anvil.RegionOf(at.X, at.Z)
	for kind, ch := range map[string]*anvil.Chunk{"region": c, "entities": ent} {
		r := &anvil.Region{Pos: pos}
		r.Chunks[anvil.Index(at.X, at.Z)] = ch
		files, err := r.Files()
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Join(w.Dir, kind), 0o755)
		for n, b := range files {
			if err := os.WriteFile(filepath.Join(w.Dir, kind, n), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

func load(t *testing.T, w World, kind string, at anvil.Pos) *nbt.Root {
	t.Helper()
	r, err := anvil.Open(filepath.Join(w.Dir, kind), anvil.RegionOf(at.X, at.Z))
	if err != nil {
		t.Fatal(err)
	}
	c := r.Chunks[anvil.Index(at.X, at.Z)]
	if c == nil {
		return nil
	}
	raw, err := c.Raw()
	if err != nil {
		t.Fatal(err)
	}
	root, err := nbt.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestReplaceKeepsFormat(t *testing.T) {
	for name, pal := range palettes() {
		t.Run(name, func(t *testing.T) {
			at := anvil.Pos{X: -3, Z: 5}
			w := makeWorld(t, pal, at)
			d := w.Dims()[0]
			s := &Stage{Dir: t.TempDir()}
			if err := w.ReplaceBlocks(context.Background(), s, d, w.Regions(d), nil, map[string]bool{"minecraft:chest": true}, "minecraft:gold_block", nil); err != nil {
				t.Fatal(err)
			}
			if s.Blocks != 1 || s.Chunks != 1 {
				t.Fatalf("блоків %d, чанків %d", s.Blocks, s.Chunks)
			}
			apply(t, w, s)
			root := load(t, w, "region", at)
			got := root.List("sections").Compounds()[0].Compound("block_states").List("palette")
			if got.Elem != pal.Elem || len(got.Items) != 3 {
				t.Fatalf("палітра змінила форму: %+v", got)
			}
			if n, _ := stateName(got.Items[1]); n != "minecraft:gold_block" {
				t.Fatalf("блок %q", n)
			}
			if stateProp(got.Items[1], "facing") != "" {
				t.Fatal("лишились властивості старого блока")
			}
			be := root.List("block_entities").Compounds()
			if len(be) != 1 || be[0].Str("id") != "minecraft:furnace" {
				t.Fatal("вміст скрині мав зникнути, а піч — лишитись")
			}
			if root.Has("Heightmaps") || root.List("sections").Compounds()[0].Has("BlockLight") {
				t.Fatal("світло й висоти мають перерахуватись")
			}
		})
	}
}

func TestSwapMovesEverything(t *testing.T) {
	a, b := anvil.Pos{X: -3, Z: 5}, anvil.Pos{X: 40, Z: -70}
	w := makeWorld(t, palettes()["Name"], a)
	d := w.Dims()[0]
	s := &Stage{Dir: t.TempDir()}
	if err := w.SwapChunks(s, d, a, b); err != nil {
		t.Fatal(err)
	}
	apply(t, w, s)
	if load(t, w, "region", a) != nil || load(t, w, "entities", a) != nil {
		t.Fatal("старе місце мало звільнитись")
	}
	r := load(t, w, "region", b)
	if x, _ := r.Int("xPos"); x != 40 {
		t.Fatal("xPos", x)
	}
	if x, _ := r.List("block_entities").Compounds()[1].Int("x"); x != 645 {
		t.Fatal("скриня", x)
	}
	st := r.Compound.Compound("structures")
	if bb := st.Compound("starts").Compound("minecraft:igloo").List("Children").Compounds()[0].Get("BB").([]int32); bb[0] != 640 || bb[5] != -1113 {
		t.Fatal("межі структури", bb)
	}
	if refs := st.Compound("References").Get("minecraft:igloo").([]int64); len(refs) != 1 || int32(refs[0]) != 40 || int32(refs[0]>>32) != -70 {
		t.Fatal("посилання", refs)
	}
	e := load(t, w, "entities", b)
	if p := e.Get("Position").([]int32); p[0] != 40 || p[1] != -70 {
		t.Fatal("Position", p)
	}
	if p := e.List("Entities").Compounds()[0].List("Pos").Items; p[0] != 641.5 || p[2] != -1117.5 {
		t.Fatal("Pos", p)
	}
}

func TestClearAndNewerVersionRefused(t *testing.T) {
	at := anvil.Pos{X: 1, Z: 1}
	w := makeWorld(t, palettes()["string"], at)
	d := w.Dims()[0]
	s := &Stage{Dir: t.TempDir()}
	if err := w.ClearChunks(s, d, []anvil.Pos{at, {X: 9, Z: 9}}); err != nil {
		t.Fatal(err)
	}
	apply(t, w, s)
	c, _ := w.CountRegion(context.Background(), d, anvil.Pos{})
	if len(c.Blocks) != 1 || c.Blocks["minecraft:air"] != 4096 {
		t.Fatal(c)
	}
	if load(t, w, "entities", at) != nil {
		t.Fatal("істоти мали зникнути")
	}
	root := load(t, w, "region", at)
	root.Set("DataVersion", int32(verTested+1))
	ch, _ := packChunk(root)
	if _, _, err := replaceInChunk(ch, map[string]bool{"minecraft:air": true}, "minecraft:stone"); err == nil {
		t.Fatal("новіший формат не можна переписувати")
	}
}

// TestRealEdits — правки на копіях справжніх світів.
func TestRealEdits(t *testing.T) {
	root := os.Getenv("SHAURMA_TEST_WORLDS")
	if root == "" {
		t.Skip("немає SHAURMA_TEST_WORLDS")
	}
	worlds, _ := os.ReadDir(root)
	ctx := context.Background()
	for _, e := range worlds {
		t.Run(e.Name(), func(t *testing.T) {
			src := World{filepath.Join(root, e.Name())}
			d := src.Dims()[0]
			w := World{t.TempDir()}
			regs := src.Regions(d)
			a := regs[len(regs)/2]
			for _, kind := range chunkKinds {
				b, err := os.ReadFile(filepath.Join(src.path(d, kind), anvil.FileName(a)))
				if err == nil {
					_ = os.MkdirAll(w.path(d, kind), 0o755)
					_ = os.WriteFile(filepath.Join(w.path(d, kind), anvil.FileName(a)), b, 0o644)
				}
			}
			before, err := w.CountRegion(ctx, d, a)
			if err != nil {
				t.Fatal(err)
			}
			snap := contents(t, w, d, a)
			b := anvil.Pos{X: a.X + 3, Z: a.Z - 2}
			for range 2 {
				s := &Stage{Dir: t.TempDir()}
				if err := w.SwapRegions(ctx, s, d, a, b); err != nil {
					t.Fatal(err)
				}
				apply(t, w, s)
				if s.Chunks != before.Chunks {
					t.Fatalf("переїхало %d з %d", s.Chunks, before.Chunks)
				}
			}
			again := contents(t, w, d, a)
			diff := 0
			for k, v := range snap {
				if !bytes.Equal(v, again[k]) {
					diff++
				}
			}
			// Різнитись можуть лише чанки, де були посилання на структури сусідніх регіонів.
			if len(again) != len(snap) {
				t.Fatalf("чанків %d, було %d", len(again), len(snap))
			}
			after, _ := w.CountRegion(ctx, d, a)
			if !maps.Equal(before.Blocks, after.Blocks) {
				t.Fatal("після подвійного обміну блоки інші")
			}
			t.Logf("чанків %d, без посилань на сусідів %d", len(snap), diff)
			if before.Blocks["minecraft:stone"] == 0 {
				return
			}
			s := &Stage{Dir: t.TempDir()}
			err = w.ReplaceBlocks(ctx, s, d, []anvil.Pos{a}, nil, map[string]bool{"minecraft:stone": true}, "minecraft:gold_block", nil)
			if e.Name() == "v1122" {
				if err == nil {
					t.Fatal("старий формат мав відмовити")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			apply(t, w, s)
			after, _ = w.CountRegion(ctx, d, a)
			if s.Blocks != before.Blocks["minecraft:stone"] || after.Blocks["minecraft:stone"] != 0 ||
				after.Blocks["minecraft:gold_block"] != before.Blocks["minecraft:gold_block"]+s.Blocks {
				t.Fatalf("замінено %d, було %d", s.Blocks, before.Blocks["minecraft:stone"])
			}
		})
	}
}

func contents(t *testing.T, w World, d Dim, pos anvil.Pos) map[int][]byte {
	t.Helper()
	r, err := anvil.Open(w.path(d, "region"), pos)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int][]byte{}
	for i, c := range r.Chunks {
		if c != nil {
			if out[i], err = c.Raw(); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out
}
