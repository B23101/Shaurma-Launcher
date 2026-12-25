package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetachBreaksHardLinks(t *testing.T) {
	dir := t.TempDir()
	shared, mine := filepath.Join(dir, "store.jar"), filepath.Join(dir, "mods", "a.jar")
	os.MkdirAll(filepath.Dir(mine), 0o755)
	os.WriteFile(shared, []byte("good"), 0o644)
	if err := os.Link(shared, mine); err != nil {
		t.Skip(err)
	}
	if n, err := Detach([]string{filepath.Dir(mine), filepath.Join(dir, "none")}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	os.WriteFile(mine, []byte("evil"), 0o644)
	if b, _ := os.ReadFile(shared); string(b) != "good" {
		t.Fatal("спільний файл змінено")
	}
}
