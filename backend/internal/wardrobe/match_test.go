package wardrobe

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/model"
)

func testPNG(t *testing.T, shade uint8, level png.CompressionLevel) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < 64; i++ {
		img.SetNRGBA(i, i, color.NRGBA{R: shade, G: uint8(i), A: 255})
	}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: level}).Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Пресет упізнається, коли сервер зберіг той самий скін іншими байтами, а інший плащ чи тип рук — це інший пресет.
func TestMatchPreset(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	skin := write("skin.png", testPNG(t, 10, png.BestCompression))
	capeA := write("a.png", testPNG(t, 50, png.BestCompression))
	capeB := write("b.png", testPNG(t, 90, png.BestCompression))
	remote := testPNG(t, 10, png.NoCompression)
	if local, _ := os.ReadFile(skin); bytes.Equal(local, remote) {
		t.Fatal("для перевірки потрібні різні байти")
	}
	presets := []model.SkinPreset{
		{ID: "slim", SkinPath: skin, SlimArms: true, CapePath: capeA, CapeURL: "u/a", CapeSystem: "mojang"},
		{ID: "none", SkinPath: skin, CapeSystem: "mojang"},
		{ID: "b", SkinPath: skin, CapePath: capeB, CapeURL: "u/b", CapeSystem: "mojang"},
		{ID: "a", SkinPath: skin, CapePath: capeA, CapeURL: "u/a", CapeSystem: "mojang"},
		{ID: "sh", SkinPath: skin, CapeSystem: "shaurma"},
	}
	matcher := func(source string) CapeMatcher {
		return func(p model.SkinPreset) (bool, bool) { return true, p.CapeSystem == source }
	}
	withCape := currentLook{Skin: remote, Cape: testPNG(t, 50, png.NoCompression), CapeURL: "other/a"}
	for _, c := range []struct {
		look   currentLook
		source string
		want   string
	}{
		{withCape, "mojang", "a"},
		{currentLook{Skin: remote, CapeURL: "u/b"}, "mojang", "b"},
		{currentLook{Skin: remote}, "mojang", "none"},
		{withCape, "shaurma", "sh"},
		{currentLook{Skin: remote, CapeURL: "u/a", Slim: true}, "mojang", "slim"},
		{currentLook{Skin: testPNG(t, 11, png.NoCompression)}, "mojang", ""},
	} {
		if got := matchPreset(presets, c.look, matcher(c.source)); got != c.want {
			t.Errorf("source=%s cape=%q: %q, want %q", c.source, c.look.CapeURL, got, c.want)
		}
	}
}
