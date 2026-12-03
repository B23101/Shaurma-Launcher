package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func mkFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
}

// TestDirSizeParallel перевіряє.
func TestDirSizeParallel(t *testing.T) {
	tmp := t.TempDir()
	mkFile(t, filepath.Join(tmp, "a", "f1.bin"), 1000)
	mkFile(t, filepath.Join(tmp, "a", "b", "f2.bin"), 2000)
	mkFile(t, filepath.Join(tmp, "c", "f3.bin"), 4096)
	mkFile(t, filepath.Join(tmp, "c", "f4.bin"), 1)

	got := DirSize(tmp)
	if got != 7097 {
		t.Errorf("dirSizeParallel = %d, want 7097", got)
	}
	empty := t.TempDir()
	if got := DirSize(empty); got != 0 {
		t.Errorf("DirSize(empty) = %d, want 0", got)
	}
	if got := DirSize(filepath.Join(tmp, "nope")); got != 0 {
		t.Errorf("DirSize(missing) = %d, want 0", got)
	}
}

// TestSortStorageVersions перевіряє сортування списку версій за розміром.
func TestSortStorageVersions(t *testing.T) {
	list := []VersionEntry{
		{ID: "small", Bytes: 10},
		{ID: "big", Bytes: 5000},
		{ID: "mid", Bytes: 300},
	}
	sortStorageVersions(list)
	if list[0].ID != "big" || list[1].ID != "mid" || list[2].ID != "small" {
		t.Errorf("sortStorageVersions порядок неправильний: %+v", list)
	}
}

// TestCachedDirSize перевіряє кеш розмірів та інвалідацію.
func TestCachedDirSize(t *testing.T) {
	tmp := t.TempDir()
	mkFile(t, filepath.Join(tmp, "f.bin"), 1234)
	if got := CachedDirSize(tmp); got != 1234 {
		t.Fatalf("cachedDirSize = %d, want 1234", got)
	}
	if got := CachedDirSize(tmp); got != 1234 {
		t.Fatalf("cachedDirSize (hit) = %d, want 1234", got)
	}
	mkFile(t, filepath.Join(tmp, "f2.bin"), 100)
	InvalidateSizes()
	if got := CachedDirSize(tmp); got != 1334 {
		t.Errorf("cachedDirSize (after invalidate) = %d, want 1334", got)
	}
}

func TestRemoveVersionsKeepsUsedOnes(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"1.20.1", "1.19.2"} {
		dir := filepath.Join(root, "minecraft", "versions", id)
		mkFile(t, filepath.Join(dir, id+".jar"), 10)
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(`{"id":"`+id+`","type":"release"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Scanner{Root: root, Builds: []Build{{MC: "1.20.1", Loader: "vanilla"}}}
	if err := s.RemoveVersions([]string{"1.20.1", "1.19.2", "../../etc"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "minecraft", "versions", "1.20.1")); err != nil {
		t.Fatal("used version deleted")
	}
	if _, err := os.Stat(filepath.Join(root, "minecraft", "versions", "1.19.2")); !os.IsNotExist(err) {
		t.Fatal("unused version kept")
	}
}
