package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/worldedit"
)

func TestWorldPhotoKeepsOldFileOnFailure(t *testing.T) {
	a := newWorldTestApp(t)
	testWorld(t, filepath.Join(a.gameDir("x"), "saves", "W"))
	path := filepath.Join(t.TempDir(), "карта.png")
	put(t, path, "старе")
	q := WorldPhotoRequest{Kind: "pack", ID: "x", World: "W", Dim: "minecraft:overworld", Scale: 16}
	if err := a.writeWorldPhoto(q, worldedit.Area{X0: 0, Z0: 0, X1: 9999, Z1: 9999}, path); err == nil {
		t.Fatal("завелику ділянку дозволено")
	}
	if b, _ := os.ReadFile(path); string(b) != "старе" {
		t.Fatal("попередній файл зіпсовано")
	}
	if err := a.writeWorldPhoto(q, worldedit.Area{X0: 0, Z0: 0, X1: 16, Z1: 8}, path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if c, err := png.DecodeConfig(f); err != nil || c.Width != 256 || c.Height != 128 {
		t.Fatal(c, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".shaurma-photo-*")); len(left) > 0 {
		t.Fatal(left)
	}
}

func TestWorldListSizes(t *testing.T) {
	a := newWorldTestApp(t)
	saves := filepath.Join(a.gameDir("x"), "saves")
	testWorld(t, filepath.Join(saves, "W"))
	put(t, filepath.Join(saves, "W", "data", "big.bin"), string(make([]byte, 2<<20)))
	v, err := a.GetWorldBackups("pack", "x")
	if err != nil || len(v.Worlds) != 1 {
		t.Fatal(v, err)
	}
	if w := v.Worlds[0]; !w.Measuring && w.SizeMB < 2 || w.Info == nil || w.Modified.IsZero() {
		t.Fatalf("%+v", w)
	}
}
