package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateFileName(t *testing.T) {
	if got, err := ValidateFileName("  shot.png "); err != nil || got != "shot.png" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"", "..", "a/b", "a:b", "CON", "lpt1.txt", "name."} {
		if _, err := ValidateFileName(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestNameExistsIn(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Shot.PNG"), nil, 0o644)
	if !NameExistsIn(dir, "shot.png") || NameExistsIn(dir, "other.png") {
		t.Fatal("NameExistsIn")
	}
}
