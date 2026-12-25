package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/model"
)

// Варіант лежить у <головна>/variants/<назва>, але час гри й налаштування ведуться за його ID.
func TestVariantInsideMainPack(t *testing.T) {
	dir := t.TempDir()
	inst := filepath.Join(dir, "installations")
	path := filepath.Join(inst, "x--y", "variants", "a--b", InstanceFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	// ID у файлі застарів: головну перейменували в Провіднику.
	if err := os.WriteFile(path, []byte(`{"id":"old--a","name":"V","multi":{"group":"x--y"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(dir, "config"), inst)
	if err != nil {
		t.Fatal(err)
	}
	const id = "x--y--a--b"
	if err := s.AddPlaytime(id, 60); err != nil {
		t.Fatal(err)
	}
	if pt, _ := s.LoadPlaytime(); pt[id] != 60 {
		t.Fatal("час гри:", pt)
	}
	if err := s.AddPlaytimeSession(id, "acc", "Гравець", 60, time.Now()); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.LoadPlaytimeSessions(""); len(list) != 1 || list[0].InstanceID != id {
		t.Fatal("сесії:", list)
	}
	if err := s.SaveInstanceConfig(model.InstanceConfig{ID: id, MaxRAMOverride: 4096}); err != nil {
		t.Fatal(err)
	}
	if cfg, ok, _ := s.GetInstanceConfig(id); !ok || cfg.ID != id || cfg.MaxRAMOverride != 4096 {
		t.Fatalf("налаштування: %+v %v", cfg, ok)
	}
	if n := s.ScanAndRegisterInstances(); n != 1 {
		t.Fatal("зареєстровано:", n)
	}
	entries, err := os.ReadDir(inst)
	if err != nil || len(entries) != 1 {
		t.Fatal("поруч із головною з'явилась зайва тека:", entries, err)
	}
}
