package main

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/builds"
)

// Тека без версії гри в конфігурації не потрапляє до списку збірок і не отримує файлів від лаунчера.
func TestFolderWithoutConfigIsNotPack(t *testing.T) {
	a, cfg := newTestApp(t, t.TempDir(), "real", "1.21.1")
	stub := filepath.Join(cfg.ConfigDir(), "stub")
	if err := os.MkdirAll(stub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stub, "instance.json"), []byte(`{"id":"stub","loader":"vanilla","mcVersion":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"stub", "gone"} {
		a.buildsReg.SetInstalled(id, builds.KindCustom, "")
	}

	views := a.GetBuilds()
	if len(views) != 1 || views[0].Build.ID != "real" {
		t.Fatalf("збірки: %+v", views)
	}
	if _, ok := a.customPacks.Get("gone"); ok {
		t.Fatal("для запису реєстру без теки створено збірку")
	}
}
