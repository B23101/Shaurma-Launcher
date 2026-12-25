package blockinfo

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testJar(t *testing.T, files map[string]string) string {
	t.Helper()
	pic := func(c color.NRGBA) string {
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	files["textures/block/red.png"] = pic(color.NRGBA{200, 0, 0, 255})
	files["textures/block/gray.png"] = pic(color.NRGBA{150, 150, 150, 255})
	path := filepath.Join(t.TempDir(), "client.jar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, data := range files {
		w, err := z.Create("assets/minecraft/" + name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(data))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTopFollowsState(t *testing.T) {
	old := IndexDir
	IndexDir = ""
	t.Cleanup(func() { IndexDir = old })
	half := `{"textures":{"t":"minecraft:block/red"},"elements":[{"from":[8,0,0],"to":[16,16,16],"faces":{"up":{"texture":"#t"}}}]}`
	cross := `{"textures":{"c":"minecraft:block/gray"},"elements":[{"from":[0,0,8],"to":[16,16,8],"faces":{"north":{"texture":"#c","tintindex":0},"south":{"texture":"#c","tintindex":0}}}]}`
	c := NewCatalog(testJar(t, map[string]string{
		"blockstates/oak_stairs.json":  `{"variants":{"facing=east":{"model":"minecraft:block/half"},"facing=south":{"model":"minecraft:block/half","y":90},"facing=west":{"model":"minecraft:block/half","y":180}}}`,
		"models/block/half.json":       half,
		"blockstates/short_grass.json": `{"variants":{"":{"model":"minecraft:block/cross"}}}`,
		"models/block/cross.json":      cross,
		"blockstates/barrier.json":     `{"variants":{"":{"model":"minecraft:block/barrier"}}}`,
		"models/block/barrier.json":    `{"textures":{"particle":"minecraft:block/red"}}`,
	}), true, "", nil)
	c.Prepare([]string{"minecraft:oak_stairs", "minecraft:short_grass", "minecraft:barrier"})

	for state, want := range map[string][4]bool{ // захід, схід, північ, південь
		"facing=east":  {false, true, true, true},
		"facing=west":  {true, false, true, true},
		"facing=south": {true, true, false, true},
	} {
		top := c.Top("minecraft:oak_stairs", state, 16)
		if top.Image == nil || top.Solid {
			t.Fatalf("%s: %+v", state, top)
		}
		on := func(x, y int) bool { return top.Image.NRGBAAt(x, y).A > 200 }
		got := [4]bool{on(1, 14) || on(1, 1), on(14, 14) || on(14, 1), on(1, 1) || on(14, 1), on(1, 14) || on(14, 14)}
		if got != want {
			t.Errorf("%s: %v, а має бути %v", state, got, want)
		}
	}
	grass := c.Top("minecraft:short_grass", "", 16)
	if grass.Hued == nil || grass.Solid || grass.Hued.NRGBAAt(4, 8).A == 0 || grass.Hued.NRGBAAt(4, 2).A != 0 {
		t.Errorf("трава має бути тонкою лінією, яку фарбує біом: %+v", grass)
	}
	if b := c.Top("minecraft:barrier", "", 16); !b.Hidden || b.Solid {
		t.Error("бар'єра на знімку бути не повинно")
	}
}
