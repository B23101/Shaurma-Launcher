package worldedit

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/nbt"
)

func plainCatalog(t *testing.T) *blockinfo.Catalog {
	t.Helper()
	old := blockinfo.IndexDir
	blockinfo.IndexDir = t.TempDir()
	t.Cleanup(func() { blockinfo.IndexDir = old })
	return blockinfo.NewCatalog("", false, "", nil)
}

func TestCamoOf(t *testing.T) {
	state := func(n string) *nbt.Compound { return comp("Name", nbt.String(n)) }
	mat := func(n string) *nbt.Compound { return comp("material", state(n)) }
	for name, c := range map[string]struct {
		block string
		be    *nbt.Compound
		want  string
	}{
		"create":         {"create:copycat_panel", comp("Material", state("minecraft:oak_leaves")), "minecraft:oak_leaves"},
		"порожній":       {"create:copycat_panel", comp("Material", state("create:copycat_base")), ""},
		"framed":         {"framedblocks:framed_cube", comp("camo", comp("type", nbt.String("framedblocks:block"), "state", state("minecraft:dirt"))), "minecraft:dirt"},
		"старий framed":  {"framedblocks:framed_cube", comp("camo_state", state("minecraft:dirt")), "minecraft:dirt"},
		"верхня плита":   {"framedblocks:framed_double_slab", comp("camo", comp("state", state("minecraft:dirt")), "camo_two", comp("state", state("minecraft:stone"))), "minecraft:stone"},
		"лише друга":     {"framedblocks:framed_double_panel", comp("camo", comp(), "camo_two", comp("state", state("minecraft:stone"))), "minecraft:stone"},
		"шари":           {"copycats:copycat_slab", comp("material_data", comp("bottom", mat("minecraft:dirt"), "top", mat("minecraft:stone"))), "minecraft:stone"},
		"верх порожній":  {"copycats:copycat_slab", comp("material_data", comp("bottom", mat("minecraft:dirt"), "top", mat("create:copycat_base"))), "minecraft:dirt"},
		"без матеріалу":  {"copycats:copycat_slab", comp("id", nbt.String("copycats:copycat")), ""},
		"повітря в рамі": {"framedblocks:framed_cube", comp("camo", comp("state", state("minecraft:air"))), ""},
	} {
		if got := camoOf(c.block, c.be); got != c.want {
			t.Errorf("%s: %q, а має бути %q", name, got, c.want)
		}
	}
}

// Каркас отримує вигляд зі своїх даних, сусідній блок без даних — ні.
func TestCamoReachesMap(t *testing.T) {
	pal := list(nbt.TagCompound, comp("Name", nbt.String("minecraft:air")), comp("Name", nbt.String("create:copycat_panel")), comp("Name", nbt.String("minecraft:stone")))
	w := makeWorld(t, pal, anvil.Pos{})
	reg, err := anvil.Open(filepath.Join(w.Dir, "region"), anvil.Pos{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := reg.Chunks[0].Raw()
	root, err := nbt.DecodeView(raw, viewSkip)
	if err != nil {
		t.Fatal(err)
	}
	ch := openChunk(root)
	full, _ := nbt.Decode(raw)
	be := full.List("block_entities").Compounds()[0]
	be.Entries = append(be.Entries, nbt.Entry{Name: "Material", Value: comp("Name", nbt.String("minecraft:gold_block"))})
	if ch.raw, err = nbt.Encode(full); err != nil {
		t.Fatal(err)
	}
	slabs, _, _ := ch.slabs(plainCatalog(t), nil, NoCut)
	if len(slabs) != 1 || slabs[0].names[slabs[0].idx[0]] != "minecraft:gold_block" || slabs[0].names[slabs[0].idx[1]] != "minecraft:stone" {
		t.Fatalf("%+v", slabs[0].names)
	}
}

func TestChunkCacheRedrawsOnlyChanged(t *testing.T) {
	w := makeWorld(t, palettes()["Name"], anvil.Pos{})
	cat := plainCatalog(t)
	d := Dim{ID: "minecraft:overworld"}
	draw := func(c *ChunkCache) *Tile {
		tile, err := w.Render(context.Background(), d, anvil.Pos{}, cat, NoCut, c)
		if err != nil {
			t.Fatal(err)
		}
		return tile
	}
	first := draw(nil)
	raw, err := first.Cache.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeChunkCache(raw)
	if err != nil {
		t.Fatal(err)
	}
	second := draw(back)
	if first.Redrawn != 1 || second.Redrawn != 0 || !bytes.Equal(first.Image.Pix, second.Image.Pix) || len(second.Structures) != len(first.Structures) {
		t.Fatalf("%d %d", first.Redrawn, second.Redrawn)
	}
	back.chunks[0].sum[0]++ // чанк змінився
	if draw(back).Redrawn != 1 {
		t.Fatal("змінений чанк не перемальовано")
	}
	back, _ = DecodeChunkCache(raw)
	back.chunks[0].looks["minecraft:stone"]++ // змінився вигляд блока
	if draw(back).Redrawn != 1 {
		t.Fatal("чанк зі зміненим блоком не перемальовано")
	}
	for _, bad := range [][]byte{nil, raw[:len(raw)/2], []byte("не кеш")} {
		if _, err := DecodeChunkCache(bad); err == nil {
			t.Fatal("пошкоджений кеш прочитано")
		}
	}
}

func TestPhoto(t *testing.T) {
	w := makeWorld(t, palettes()["Name"], anvil.Pos{})
	cat := plainCatalog(t)
	d := Dim{ID: "minecraft:overworld"}
	var buf bytes.Buffer
	steps := 0
	area := Area{-3, -5, 21, 18}
	if err := w.Photo(context.Background(), d, area, PhotoStyle{Scale: 4, MaxY: NoCut}, cat, &buf, func(done, total int) { steps = total }); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 24*4 || b.Dy() != 23*4 || steps != 3 {
		t.Fatal(b, steps)
	}
	at := func(x, z int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At((x+3)*4+1, (z+5)*4+1)).(color.NRGBA)
	}
	if at(-1, -1).A != 0 || at(0, 0).A != 255 || at(1, 0) == at(5, 5) || at(17, 0).A != 0 {
		t.Fatal(at(-1, -1), at(0, 0), at(1, 0), at(5, 5), at(17, 0))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Photo(ctx, d, area, PhotoStyle{Scale: 4, MaxY: NoCut}, cat, &buf, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	full := errors.New("диск заповнений")
	if err := w.Photo(context.Background(), d, area, PhotoStyle{Scale: 16, MaxY: NoCut}, cat, failWriter{full}, nil); !errors.Is(err, full) {
		t.Fatal(err)
	}
	for _, x := range []struct {
		a     Area
		scale int
	}{{Area{0, 0, 0, 5}, 1}, {Area{0, 0, 5, 5}, 3}, {Area{0, 0, MaxPhotoSide + 1, 1}, 1}, {Area{0, 0, 2000, 2000}, 16}} {
		if CheckPhoto(x.a, x.scale) == nil {
			t.Error("дозволено", x)
		}
	}
}

type failWriter struct{ err error }

func (f failWriter) Write([]byte) (int, error) { return 0, f.err }
