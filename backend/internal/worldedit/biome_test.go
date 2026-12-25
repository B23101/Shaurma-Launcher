package worldedit

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

func TestSetBiomeAndMovePlayer(t *testing.T) {
	at := anvil.Pos{X: 1, Z: 2}
	w := makeWorld(t, palettes()["Name"], at)
	root := load(t, w, "region", at)
	sec := root.Compound.List("sections").Compounds()[0]
	sec.Set("biomes", comp("palette", list(nbt.TagString, nbt.String("minecraft:plains"), nbt.String("minecraft:desert")), "data", []int64{5}))
	c, _ := packChunk(root)
	r := &anvil.Region{Pos: anvil.RegionOf(at.X, at.Z)}
	r.Chunks[anvil.Index(at.X, at.Z)] = c
	files, _ := r.Files()
	s := &Stage{Dir: t.TempDir()}
	for n, b := range files {
		if err := s.put("region/"+n, b); err != nil {
			t.Fatal(err)
		}
	}
	apply(t, w, s)

	d := Dim{ID: "minecraft:overworld"}
	s = &Stage{Dir: t.TempDir()}
	if err := w.SetBiome(s, d, []anvil.Pos{at}, "minecraft:snowy_plains"); err != nil || s.Chunks != 1 {
		t.Fatal(err, s.Chunks)
	}
	apply(t, w, s)
	ch := openChunk(load(t, w, "region", at))
	if got := ch.biomes()(3, 5, 7); got != "minecraft:snowy_plains" {
		t.Fatal(got)
	}

	// Гравець одиночного світу: змінюються і playerdata, і level.dat.
	uuid := []int32{1, 2, 3, 4}
	player := func() *nbt.Compound {
		return comp("UUID", uuid, "Pos", list(nbt.TagDouble, 0.0, 100.0, 0.0), "Dimension", nbt.String("minecraft:overworld"), "Health", float32(20), "playerGameType", int32(0))
	}
	rel := "playerdata/" + uuidOf(uuid) + ".dat"
	s = &Stage{Dir: t.TempDir()}
	if err := s.Put(rel, &Doc{Root: &nbt.Root{Compound: player()}, kind: 1}); err != nil {
		t.Skip(err)
	}
	if err := s.Put("level.dat", &Doc{Root: &nbt.Root{Compound: comp("Data", comp("Player", player()))}, kind: 1}); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(w.Dir, "playerdata"), 0o755)
	apply(t, w, s)
	solid := func(n []string) []bool {
		out := make([]bool, len(n))
		for i := range n {
			out[i] = !isAir(n[i])
		}
		return out
	}
	s = &Stage{Dir: t.TempDir()}
	y, err := w.MovePlayer(s, rel, d, 16, 32, solid)
	if err != nil || y != 1 || len(s.Writes) != 2 {
		t.Fatal(y, err, len(s.Writes))
	}
	apply(t, w, s)
	s = &Stage{Dir: t.TempDir()}
	if err := w.SavePlayer(s, rel, map[string]string{"Health": "7.5", "playerGameType": "creative"}); err != nil {
		t.Fatal(err)
	}
	apply(t, w, s)
	f, err := w.PlayerSettings(rel)
	if err != nil || len(f) < 2 || f[0].Value != "creative" || f[1].Value != "7.5" {
		t.Fatal(f, err)
	}
}
