package launchermigrate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadATLInstance(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "MyPack")
	writeFile(t, filepath.Join(dir, "instance.json"), `{
		"id": "1.20.1",
		"launcher": {
			"name": "Better Pack",
			"loaderVersion": {"version": "47.2.0", "rawVersion": "1.20.1-47.2.0", "type": "Forge"},
			"maximumMemory": 6144,
			"javaArguments": "-XX:+UseG1GC"
		}
	}`)
	writeFile(t, filepath.Join(dir, "instance.png"), "png")
	p, ok := readATLInstance(dir)
	if !ok {
		t.Fatal("інстанс не розпізнано")
	}
	if p.Name != "Better Pack" || p.MCVersion != "1.20.1" || p.Loader != "forge" || p.LoaderVersion != "47.2.0" || p.MaxRAMMB != 6144 || p.JvmArgs != "-XX:+UseG1GC" || p.IconPath == "" {
		t.Fatalf("неправильно розібрано: %+v", p)
	}

	vanilla := filepath.Join(t.TempDir(), "V")
	writeFile(t, filepath.Join(vanilla, "instance.json"), `{"id":"1.21.4","launcher":{"name":"Vanilla","loaderVersion":null}}`)
	if p, ok := readATLInstance(vanilla); !ok || p.Loader != "vanilla" {
		t.Fatalf("ванільний інстанс: %+v %v", p, ok)
	}
}

func TestParseFTBModLoader(t *testing.T) {
	cases := []struct{ in, mc, loader, ver string }{
		{"1.20.1-forge-47.2.20", "1.20.1", "forge", "47.2.20"},
		{"neoforge-21.1.77", "1.21.1", "neoforge", "21.1.77"},
		{"fabric-loader-0.15.11-1.20.1", "1.20.1", "fabric", "0.15.11"},
		{"", "1.20.1", "vanilla", ""},
	}
	for _, c := range cases {
		l, v := parseFTBModLoader(c.in, c.mc)
		if l != c.loader || v != c.ver {
			t.Errorf("%q: %s %s, очікували %s %s", c.in, l, v, c.loader, c.ver)
		}
	}
}

func TestReadFTBInstance(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uuid-1")
	writeFile(t, filepath.Join(dir, "instance.json"), `{"uuid":"uuid-1","name":"FTB StoneBlock 3","mcVersion":"1.18.2","modLoader":"1.18.2-forge-40.2.4","memory":8192,"minMemory":4096,"jvmArgs":""}`)
	p, ok := readFTBInstance(dir)
	if !ok || p.Name != "FTB StoneBlock 3" || p.Loader != "forge" || p.LoaderVersion != "40.2.4" || p.MaxRAMMB != 8192 || p.MinRAMMB != 4096 {
		t.Fatalf("FTB: %+v %v", p, ok)
	}
}

func TestTechnicLoaderFromVersion(t *testing.T) {
	v := technicVersionJSON{ID: "1.12.2-forge-14.23.5.2860", Libraries: []struct {
		Name string `json:"name"`
	}{{Name: "net.minecraftforge:forge:1.12.2-14.23.5.2860"}}}
	mc, l, lv := technicLoaderFromVersion(v)
	if mc != "1.12.2" || l != "forge" || lv != "14.23.5.2860" {
		t.Fatalf("forge 1.12.2: %s %s %s", mc, l, lv)
	}
	old := technicVersionJSON{ID: "1.7.10-Forge10.13.4.1614-1.7.10", Libraries: []struct {
		Name string `json:"name"`
	}{{Name: "net.minecraftforge:forge:1.7.10-10.13.4.1614-1.7.10"}}}
	if mc, l, lv := technicLoaderFromVersion(old); mc != "1.7.10" || l != "forge" || lv != "10.13.4.1614" {
		t.Fatalf("forge 1.7.10: %s %s %s", mc, l, lv)
	}
}

func TestScanTechnicFolder(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "modpacks", "tekkit-legends")
	writeFile(t, filepath.Join(game, "bin", "version.json"), `{"id":"1.7.10","libraries":[{"name":"net.minecraftforge:forge:1.7.10-10.13.4.1614-1.7.10"}]}`)
	writeFile(t, filepath.Join(root, "installedPacks"), `{"installedPacks":{"tekkit-legends":{"name":"tekkit-legends","directory":"%MODPACKS%\\tekkit-legends"}}}`)
	p, ok := readTechnicPack(root, "tekkit-legends", game)
	if !ok || p.Name != "Tekkit Legends" || p.MCVersion != "1.7.10" || p.Loader != "forge" {
		t.Fatalf("Technic: %+v %v", p, ok)
	}
}
