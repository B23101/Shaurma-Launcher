package launchermigrate

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME"} {
		t.Setenv(k, home)
	}
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("SystemDrive", "")
	return home
}

func TestScanMultiMC(t *testing.T) {
	root := filepath.Join(isolateHome(t), "MultiMC")
	write(t, filepath.Join(root, "multimc.cfg"), "InstanceDir=packs\n")
	write(t, filepath.Join(root, "icons", "flame.png"), "png")
	a := filepath.Join(root, "packs", "A")
	write(t, filepath.Join(a, "instance.cfg"), "name=Alpha\niconKey=flame\nMaxMemAlloc=4096\n")
	write(t, filepath.Join(a, "mmc-pack.json"), `{"components":[{"uid":"net.minecraft","version":"1.20.1"},{"uid":"net.minecraftforge","version":"47.2.0"}]}`)
	write(t, filepath.Join(a, ".minecraft", "options.txt"), "x")
	old := filepath.Join(root, "packs", "Old")
	write(t, filepath.Join(old, "instance.cfg"), "name=Old\nIntendedVersion=1.7.10\nForgeVersion=1.7.10-10.13.4\n")
	write(t, filepath.Join(old, "minecraft", "options.txt"), "x")

	l := scanMultiMC()
	if !l.Found || len(l.Packs) != 2 {
		t.Fatalf("%+v", l)
	}
	p := l.Packs[0]
	if p.Name != "Alpha" || p.Kind != LauncherMultiMC || p.Loader != "forge" || p.LoaderVersion != "47.2.0" || p.MaxRAMMB != 4096 || p.IconPath == "" {
		t.Errorf("%+v", p)
	}
	if p = l.Packs[1]; p.MCVersion != "1.7.10" || p.Loader != "forge" || p.LoaderVersion != "10.13.4" {
		t.Errorf("старий формат: %+v", p)
	}
}

func TestReadGDLauncherFormats(t *testing.T) {
	root := t.TempDir()
	c := filepath.Join(root, "instances", "carbon")
	write(t, filepath.Join(c, "instance.json"), `{"_version":"1","name":"Carbon","game_configuration":{"version":{"release":"1.21.1","modloaders":[{"type":"Neoforge","version":"21.1.5"}]},"memory":{"min_mb":1024,"max_mb":6144}}}`)
	write(t, filepath.Join(c, "instance", "mods", "a.jar"), "x")
	o := filepath.Join(root, "instances", "legacy")
	write(t, filepath.Join(o, "config.json"), `{"loader":{"loaderType":"fabric","loaderVersion":"0.14.9","mcVersion":"1.19.2"}}`)
	write(t, filepath.Join(o, "mods", "a.jar"), "x")
	write(t, filepath.Join(root, "instances", "junk", "config.json"), `{}`)

	res := ScanResult{}
	MergeFolder(&res, root)
	var l *Launcher
	for i := range res.Launchers {
		if res.Launchers[i].Kind == LauncherGDLauncher {
			l = &res.Launchers[i]
		}
	}
	if l == nil || len(l.Packs) != 2 || res.FoundLaunchers != 1 {
		t.Fatalf("%+v", res)
	}
	p := l.Packs[0]
	if p.Name != "Carbon" || p.Loader != "neoforge" || p.LoaderVersion != "21.1.5" || p.MaxRAMMB != 6144 || filepath.Base(p.GameDir) != "instance" {
		t.Errorf("%+v", p)
	}
	if p = l.Packs[1]; p.Name != "legacy" || p.Loader != "fabric" || p.LoaderVersion != "0.14.9" || p.GameDir != o {
		t.Errorf("%+v", p)
	}
}
