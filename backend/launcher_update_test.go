package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoteSeenVersion(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ version, want string }{{"2.8.0", ""}, {"2.8.0", ""}, {"2.9.0", "2.8.0"}, {"2.9.0", ""}, {"2.8.5", ""}} {
		if got := noteSeenVersion(dir, c.version); got != c.want {
			t.Errorf("%s: %q, очікувалось %q", c.version, got, c.want)
		}
	}
}

func TestReadUpdateNotice(t *testing.T) {
	dir := t.TempDir()
	if v, _ := readUpdateNotice(dir); v != "" {
		t.Fatal("без файлу причини немає")
	}
	_ = os.WriteFile(filepath.Join(dir, updateNoticeFile), []byte(`{"version":"2.9.0","error":"немає місця"}`), 0o644)
	if v, reason := readUpdateNotice(dir); v != "2.9.0" || reason != "немає місця" {
		t.Fatalf("%q %q", v, reason)
	}
}
