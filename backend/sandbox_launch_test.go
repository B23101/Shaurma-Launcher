package main

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/model"
)

// Режим збірки важливіший за загальний; порожній бере загальний.
func TestSandboxWantedOverride(t *testing.T) {
	a := &App{cfg: newTestConfig(t, t.TempDir())}
	for _, c := range []struct {
		global, pack string
		want         bool
	}{{"never", "", false}, {"never", "always", true}, {"always", "", true}, {"always", "never", false}} {
		s := a.cfg.GetSettings()
		s.SandboxMode = c.global
		if err := a.cfg.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		if got, _ := a.sandboxWanted("p", model.InstanceConfig{SandboxModeOverride: c.pack}); got != c.want {
			t.Errorf("%q/%q: %v, очікувалось %v", c.global, c.pack, got, c.want)
		}
	}
}

// Дозволені теки складаються із загальних і теки збірки; дані лаунчера не відкриваються.
func TestSandboxFoldersSkipsPrivate(t *testing.T) {
	root := t.TempDir()
	base, one, two := filepath.Join(root, "launcher"), filepath.Join(root, "one"), filepath.Join(root, "two")
	for _, d := range []string{base, one, two} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{cfg: newTestConfig(t, base)}
	_, rw := a.sandboxFolders(model.Settings{SandboxFolders: one + "\n" + base + "\n"}, model.InstanceConfig{SandboxFoldersOverride: two}, console.NewBuffer(10))
	if len(rw) != 2 || rw[0] != one || rw[1] != two {
		t.Fatalf("теки: %v", rw)
	}
}
