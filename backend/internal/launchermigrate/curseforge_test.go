package launchermigrate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeCFInstance(t *testing.T, dir, json string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "a.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, cfInstanceFile), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCFLoaderFromName(t *testing.T) {
	cases := []struct{ name, mc, loader, ver string }{
		{"forge-47.2.0", "1.20.1", "forge", "47.2.0"},
		{"forge-1.12.2-14.23.5.2860", "1.12.2", "forge", "14.23.5.2860"},
		{"fabric-0.15.7-1.20.1", "1.20.1", "fabric", "0.15.7"},
		{"neoforge-21.1.77", "1.21.1", "neoforge", "21.1.77"},
		{"quilt-0.26.0-1.20.1", "1.20.1", "quilt", "0.26.0"},
		{"", "1.20.1", "vanilla", ""},
	}
	for _, c := range cases {
		l, v := cfLoaderFromName(c.name, c.mc)
		if l != c.loader || v != c.ver {
			t.Errorf("%q: got %s %s, want %s %s", c.name, l, v, c.loader, c.ver)
		}
	}
}

func TestScanCurseForgeDefaultAndFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("CURSEFORGE_INSTANCES_DIR", "")
	inst := filepath.Join(home, "curseforge", "minecraft", "Instances")
	writeCFInstance(t, filepath.Join(inst, "All the Mods 9"), `{"name":"All the Mods 9","gameVersion":"1.20.1",
		"baseModLoader":{"name":"forge-47.2.0","minecraftVersion":"1.20.1"},
		"allocatedMemory":8192,"isMemoryOverride":true,"javaArgsOverride":"-Xss4m"}`)
	writeCFInstance(t, filepath.Join(inst, "Broken"), `{not json`)
	if err := os.WriteFile(filepath.Join(inst, "All the Mods 9", "profile.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	l := scanCurseForge()
	if !l.Found || len(l.Packs) != 1 {
		t.Fatalf("found=%v packs=%d, want 1 pack", l.Found, len(l.Packs))
	}
	p := l.Packs[0]
	if p.Kind != LauncherCurseForge || p.Name != "All the Mods 9" || p.MCVersion != "1.20.1" ||
		p.Loader != "forge" || p.LoaderVersion != "47.2.0" || p.MaxRAMMB != 8192 || p.JvmArgs != "-Xss4m" || !p.HasConfig {
		t.Errorf("unexpected pack: %+v", p)
	}
	if p.IconPath == "" {
		t.Errorf("icon not found")
	}

	// тека, вибрана вручну (інший диск): одна збірка + та, що вже знайдена, не дублюється
	other := filepath.Join(t.TempDir(), "D-drive", "Instances")
	writeCFInstance(t, filepath.Join(other, "All the Mods 9"), `{"name":"ATM9 copy","gameVersion":"1.20.1","baseModLoader":{"name":"fabric-0.15.7-1.20.1","minecraftVersion":"1.20.1"}}`)
	res := ScanResult{Launchers: []Launcher{l}}
	MergeFolder(&res, other)
	MergeFolder(&res, inst) // повторно ті самі — без дублів
	cf := res.Launchers[0]
	if len(cf.Packs) != 2 {
		t.Fatalf("packs=%d, want 2: %+v", len(cf.Packs), cf.Packs)
	}
	if cf.Packs[0].ID == cf.Packs[1].ID {
		t.Errorf("IDs collide: %q", cf.Packs[1].ID)
	}
	if cf.Packs[1].Loader != "fabric" || cf.Packs[1].LoaderVersion != "0.15.7" {
		t.Errorf("manual pack: %+v", cf.Packs[1])
	}

	// сам інстанс як вибрана тека
	one := ScanFolder(filepath.Join(inst, "All the Mods 9"))
	if !one.Found || len(one.Packs) != 1 {
		t.Errorf("single instance folder: %+v", one)
	}
	// порожня тека
	if ScanFolder(t.TempDir()).Found {
		t.Errorf("empty folder reported as found")
	}
}

func TestCFInstanceFileNotCopied(t *testing.T) {
	if !CacheExcluded(cfInstanceFile) {
		t.Errorf("minecraftinstance.json must not be copied into the new pack")
	}
	if CacheExcluded("mods/a.jar") {
		t.Errorf("mods must be copied")
	}
}
