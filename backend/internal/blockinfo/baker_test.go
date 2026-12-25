package blockinfo

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func flat(c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func sbg(tex []string, quads ...[20]float32) []byte {
	var b bytes.Buffer
	b.Write([]byte{'S', 'B', 'G', 1, byte(len(tex))})
	for _, t := range tex {
		_ = binary.Write(&b, binary.BigEndian, uint16(len(t)))
		b.WriteString(t)
	}
	b.WriteByte(byte(len(quads)))
	for i, q := range quads {
		b.Write([]byte{byte(i), 1, 1})
		_ = binary.Write(&b, binary.BigEndian, q)
	}
	return b.Bytes()
}

// Блок із «дахом» зверху: колір карти — те, що видно згори, а не перша-ліпша текстура моделі.
func TestBakerBlock(t *testing.T) {
	game := filepath.Join(t.TempDir(), "[гра]")
	dir := BakerMapDir(game, "карта")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	top := func(y float32) [20]float32 {
		return [20]float32{0, y, 0, 0, 0, 0, y, 1, 0, 1, 1, y, 1, 1, 1, 1, y, 0, 1, 0}
	}
	files := map[string][]byte{
		"blockstates/create/a/1234.json": []byte(`{"variants":{"":{"model":"shaurma_baker:block/m/x"}}}`),
		"models/block/m/x.json":          []byte(`{"loader":"shaurma_baker:baked","geometry":"shaurma_baker:g","textures":{"t0":"shaurma_baker:block/t/red","t1":"shaurma_baker:block/t/blue","particle":"shaurma_baker:block/t/red"}}`),
		"baker_geometry/g.sbg":           sbg([]string{"t0", "t1"}, top(0), top(1)),
		"textures/block/t/red.png":       flat(color.NRGBA{200, 0, 0, 255}),
		"textures/block/t/blue.png":      flat(color.NRGBA{0, 0, 200, 255}),
	}
	f, err := os.Create(filepath.Join(dir, "resources.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, _ := zw.Create("assets/shaurma_baker/" + name)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	_ = f.Close()

	zips := BakerZips(game)
	if len(zips) != 1 || zips["карта"] == "" {
		t.Fatal("карту не знайдено", zips)
	}
	c := NewCatalog("", false, "", []Mod{BakerMod("карта", zips["карта"])})
	const id = "shaurma_baker:create/a/1234"
	c.Prepare([]string{id})
	if l, ok := c.Look(id); !ok || l.RGB != 0x0000C8 || l.Thin {
		t.Fatalf("%06x %v %v", l.RGB, l.Thin, ok)
	}
	if s, _ := c.State(id); s != Known {
		t.Fatal(s)
	}
	if len(c.Icons([]string{id})[id]) == 0 {
		t.Fatal("немає картинки")
	}
	// Файл не тримається відкритим: гра й Провідник можуть його замінити.
	if err := os.Rename(zips["карта"], zips["карта"]+".old"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, []byte("SBG"), {'S', 'B', 'G', 1, 255, 255, 255, 255, 15}, sbg([]string{"t"}, top(1))[:40]} {
		if q, err := readSBG(bad); err == nil {
			t.Fatal("пошкоджене прийнято", q)
		}
	}
}
