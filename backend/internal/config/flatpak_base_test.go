package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestFlatpakBaseDirIsPersistent: у Flatpak тека даних лежить у $XDG_DATA_HOME, а не в тимчасовому $HOME,
// і старий шлях $HOME/.shaurm з launcher-location.json ігнорується.
func TestFlatpakBaseDirIsPersistent(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Flatpak є лише на Linux")
	}
	home := t.TempDir()
	data := filepath.Join(home, ".var", "app", "com.shaurma.Launcher", "data")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("FLATPAK_ID", "com.shaurma.Launcher")

	want := filepath.Join(data, ".shaurm")
	if got := defaultBaseDir(); got != want {
		t.Fatalf("defaultBaseDir у Flatpak = %q, очікувалось %q", got, want)
	}

	installDir := filepath.Join(data, "ShaurmLauncher")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lost := filepath.Join(home, ".shaurm")
	cfg := `{"baseDir":"` + lost + `","installations":"` + filepath.Join(lost, "installations") + `"}`
	if err := os.WriteFile(filepath.Join(installDir, "launcher-location.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lost, "installations"), 0o755); err != nil {
		t.Fatal(err)
	}

	m := NewManager(installDir)
	if m.Dir() != want {
		t.Fatalf("Dir() = %q, очікувалось %q (старий $HOME/.shaurm має ігноруватись)", m.Dir(), want)
	}
	if got, wantInst := m.InstancesDir(), filepath.Join(want, "installations"); got != wantInst {
		t.Fatalf("InstancesDir() = %q, очікувалось %q", got, wantInst)
	}
	if err := m.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if _, err := os.Stat(filepath.Join(want, "installations")); err != nil {
		t.Fatalf("тека збірок не створена в постійному місці: %v", err)
	}
}

// Поза Flatpak поведінка не змінюється: $HOME/.shaurm.
func TestNonFlatpakBaseDirUnchanged(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip()
	}
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		t.Skip("тест запущено всередині Flatpak")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("FLATPAK_ID", "")
	t.Setenv("OS", "")
	if got, want := defaultBaseDir(), filepath.Join(home, ".shaurm"); got != want {
		t.Fatalf("defaultBaseDir = %q, очікувалось %q", got, want)
	}
}
