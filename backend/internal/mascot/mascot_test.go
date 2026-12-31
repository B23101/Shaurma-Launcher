package mascot

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pic(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCharacterLifecycle(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	if _, err := s.SaveCharacter(Item{Name: "x"}, pic(t, 50, 50), nil, false); err == nil {
		t.Fatal("чужий розмір скіна прийнято")
	}
	st, err := s.SaveCharacter(Item{Name: " Герой ", Pose: map[string]float64{"rax": 1, "bad": 99}, Seasons: []string{"winter", "?"}}, pic(t, 64, 64), pic(t, 64, 32), false)
	if err != nil {
		t.Fatal(err)
	}
	it := st.Items[0]
	if !st.Settings.On || st.Settings.Current != it.ID || it.Name != "Герой" || len(it.Pose) != 1 || len(it.Seasons) != 1 || it.Speed != 1 {
		t.Fatalf("%+v", st)
	}
	first := s.Path(it.File)
	it.Slim = true
	st, err = s.SaveCharacter(it, pic(t, 64, 64), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if next := st.Items[0]; next.File == it.File || next.Cape != "" || !next.Slim {
		t.Fatalf("%+v", next)
	}
	if _, err := os.Stat(first); err == nil {
		t.Fatal("старий скін лишився")
	}
	if s.Path("../mascots.json") != "" || s.Path("mascots.json") != "" {
		t.Fatal("віддає чужі файли")
	}
	st, err = s.Delete(it.ID)
	if err != nil || len(st.Items) != 0 || st.Settings.Current != "" {
		t.Fatal(st, err)
	}
	if left, _ := filepath.Glob(filepath.Join(s.Dir, "*.png")); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAddFiles(t *testing.T) {
	src := t.TempDir()
	put := func(name string, data []byte) string {
		p := filepath.Join(src, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	s := &Store{Dir: t.TempDir()}
	if _, err := s.AddFile(put("cat.png", pic(t, 10, 20))); err != nil {
		t.Fatal(err)
	}
	put("body.bin", []byte{1, 2, 3})
	st, err := s.AddFile(put("fox.gltf", []byte(`{"asset":{"version":"2.0"},"buffers":[{"uri":"body.bin","byteLength":3}]}`)))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(s.Path(st.Items[1].File))
	if st.Items[1].Kind != KindModel || !strings.Contains(string(data), "base64,AQID") {
		t.Fatalf("%s", data)
	}
	for name, body := range map[string]string{
		"a.exe": "MZ", "b.png": "не картинка", "c.glb": "glTF", "d.gltf": "{}",
		"e.gltf": `{"asset":{},"buffers":[{"uri":"../secret.bin"}]}`, "f.gltf": `{"asset":{},"images":[{"uri":"немає.png"}]}`,
	} {
		if _, err := s.AddFile(put(name, []byte(body))); err == nil {
			t.Errorf("%s прийнято", name)
		}
	}
	if st, _ := s.Get(); len(st.Items) != 2 {
		t.Fatal(len(st.Items))
	}
}

func TestBrokenIndexKeepsFiles(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	if err := os.WriteFile(s.index(), []byte("{обірвано"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get()
	if err != nil || len(st.Items) != 0 || st.Settings.Size != 55 {
		t.Fatal(st, err)
	}
	if _, err := os.Stat(s.index() + ".broken"); err != nil {
		t.Fatal("пошкоджений перелік не відкладено")
	}
}

func TestCompanionSettings(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	// Перелік без полів супутника: діють типові значення, а не нулі.
	if err := os.WriteFile(s.index(), []byte(`{"settings":{"on":true,"mode":"one","side":"left"},"items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get()
	if err != nil || st.Settings.Roam || st.Settings.AI || st.Settings.RoamSize != 130 || st.Settings.Talk != "normal" {
		t.Fatalf("%+v %v", st.Settings, err)
	}
	st.Settings.Roam, st.Settings.RoamSize, st.Settings.Talk = true, 9000, "?"
	if st, err = s.SaveSettings(st.Settings); err != nil || !st.Settings.Roam || st.Settings.RoamSize != 260 || st.Settings.Talk != "normal" {
		t.Fatalf("%+v %v", st.Settings, err)
	}
}
