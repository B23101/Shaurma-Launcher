package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func fabricJar(t *testing.T, path, id, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	w, err := z.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`{"schemaVersion":1,"id":"` + id + `","name":"` + id + `","version":"` + version + `"}`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// Варіант називає файл, якого не отримав, і причину, а обидва рішення гравця спрацьовують.
func TestVariantProblemsNameFileAndReason(t *testing.T) {
	a := newCloudTestApp(t)
	base := a.gameDir("x")
	fabricJar(t, filepath.Join(base, "mods", "alpha-1.jar"), "alpha", "1.0")
	fabricJar(t, filepath.Join(base, "mods", "beta-1.jar"), "beta", "1.0")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	mods := filepath.Join(a.gameDir(id), "mods")
	problems := func() []VariantProblem {
		t.Helper()
		if _, err := a.SyncVariant(id); err != nil {
			t.Fatal(err)
		}
		for _, v := range a.GetMultiBuild(id).Variants {
			if v.ID == id {
				return v.Problems
			}
		}
		t.Fatal("варіант не знайдено")
		return nil
	}
	if p := problems(); len(p) != 0 {
		t.Fatalf("зайві зауваження: %+v", p)
	}

	if err := os.Remove(filepath.Join(mods, "alpha-1.jar")); err != nil {
		t.Fatal(err)
	}
	if p := problems(); len(p) != 1 || p[0].Kind != "missing" || p[0].Path != "mods/alpha-1.jar" || p[0].Own != "" {
		t.Fatalf("%+v", p)
	}
	// На його місці з'явилася власна версія того самого мода.
	fabricJar(t, filepath.Join(mods, "alpha-9.jar"), "alpha", "9.0")
	if p := problems(); len(p) != 1 || p[0].Own != "alpha-9.jar" {
		t.Fatalf("%+v", p)
	}
	if err := a.ResolveOwnMod(id, "mods/alpha-1.jar", true); err != nil {
		t.Fatal(err)
	}
	if p := problems(); len(p) != 0 || !pathExists(filepath.Join(mods, "alpha-1.jar")) || pathExists(filepath.Join(mods, "alpha-9.jar")) {
		t.Fatalf("мод основи не взято: %+v", p)
	}

	if err := os.Remove(filepath.Join(mods, "beta-1.jar")); err != nil {
		t.Fatal(err)
	}
	fabricJar(t, filepath.Join(mods, "beta-2.jar"), "beta", "2.0")
	problems()
	if err := a.ResolveOwnMod(id, "mods/beta-1.jar", false); err != nil {
		t.Fatal(err)
	}
	if p := problems(); len(p) != 0 || !pathExists(filepath.Join(mods, "beta-2.jar")) {
		t.Fatalf("свій мод мав лишитися: %+v", p)
	}
}
