package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "a.txt")
	if err := WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "two" {
		t.Fatal(string(b))
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("tmp left behind")
	}
}

func TestWriteViaKeepsOldFileOnFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pack.mrpack")
	_ = os.WriteFile(path, []byte("old"), 0o644)
	err := WriteVia(path, func(tmp string) error {
		_ = os.WriteFile(tmp, []byte("half"), 0o644)
		return os.ErrClosed
	})
	if err == nil {
		t.Fatal("error lost")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatal("old file replaced by a broken one")
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatal(".part left behind")
	}
	if err := WriteVia(path, func(tmp string) error { return os.WriteFile(tmp, []byte("new"), 0o644) }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatal(string(b))
	}
}
