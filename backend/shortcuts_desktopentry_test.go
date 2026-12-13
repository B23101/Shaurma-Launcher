package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDesktopExecRoundTrip(t *testing.T) {
	parts := []string{"/opt/Shaurma Launcher/ShaurmLauncher", "--launch", "my-pack", "--server", `play.example.com:25565`, `we"ird$%`}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = desktopExecQuote(p)
	}
	line := desktopEscapeValue(strings.Join(quoted, " "))
	if got := splitDesktopExec(line); !reflect.DeepEqual(got, parts) {
		t.Fatalf("Exec не відновився:\n%q\n%q", got, parts)
	}
	if strings.Contains(line, "\n") {
		t.Fatal("Exec не має містити переносів")
	}
}

func TestReadXDGUserDir(t *testing.T) {
	f := filepath.Join(t.TempDir(), "user-dirs.dirs")
	os.WriteFile(f, []byte("# comment\nXDG_DESKTOP_DIR=\"$HOME/Робочий стіл\"\nXDG_DOWNLOAD_DIR=\"$HOME/Downloads\"\n"), 0o644)
	if got := readXDGUserDir(f, "XDG_DESKTOP_DIR", "/home/u"); got != "/home/u/Робочий стіл" {
		t.Fatalf("XDG_DESKTOP_DIR: %q", got)
	}
	os.WriteFile(f, []byte("XDG_DESKTOP_DIR=\"$HOME/\"\n"), 0o644)
	if got := readXDGUserDir(f, "XDG_DESKTOP_DIR", "/home/u"); got != "" {
		t.Fatalf("домашня тека не має вважатися робочим столом: %q", got)
	}
}
