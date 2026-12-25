package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

// Гра в пісочниці отримує копію бібліотек лаунчера у своїй теці, а спільна тека не змінюється.
func TestSandboxNatives(t *testing.T) {
	shared, home := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(shared, "lwjgl.dll"), "lib")
	write(filepath.Join(shared, "jna", "old.dll"), "extracted")
	dir, err := sandboxNatives(shared, home, "26.4.1")
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(home, dir); err != nil || rel != filepath.Join("natives", "26.4.1") {
		t.Fatal("тека поза домашньою:", dir)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "lwjgl.dll")); string(b) != "lib" {
		t.Fatal("бібліотеку не скопійовано")
	}
	if _, err := os.Stat(filepath.Join(dir, "jna")); err == nil {
		t.Fatal("скопійовано розпаковане іншою грою")
	}
	write(filepath.Join(shared, "lwjgl.dll"), "newer lib")
	if _, err := sandboxNatives(shared, home, "26.4.1"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "lwjgl.dll")); string(b) != "newer lib" {
		t.Fatal("оновлену бібліотеку не взято")
	}
}
