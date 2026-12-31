package blockinfo

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Іконка плоского предмета складається з текстур шарів його моделі.
func TestItemIconsFlatItem(t *testing.T) {
	var tex bytes.Buffer
	if err := png.Encode(&tex, image.NewNRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(t.TempDir(), "client.jar")
	f, err := os.Create(jar)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range map[string][]byte{
		"assets/minecraft/models/item/stick.json":  []byte(`{"parent":"item/generated","textures":{"layer0":"minecraft:item/stick"}}`),
		"assets/minecraft/textures/item/stick.png": tex.Bytes(),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	icons := NewCatalog(jar, true, "", nil).ItemIcons([]string{"minecraft:stick"})
	if len(icons["minecraft:stick"]) == 0 {
		t.Fatal("немає іконки")
	}
}
