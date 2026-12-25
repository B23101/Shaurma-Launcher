package ai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestForSharingHidesPrivateData(t *testing.T) {
	in := `[12:00:01] [Render thread/INFO]: Setting user: Steve_01
[12:00:02] Steve_01 Steve_01 joined the game, uuid 069a79f4-44e9-4726-a5be-fca90e38aaf5
--accessToken eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijk
Connecting to play.example.net, 25565
Reload user interface done`
	out := ForSharing(in, []string{"Steve_01", "User"})
	for _, bad := range []string{"Steve_01", "069a79f4", "eyJhbGci", "play.example.net"} {
		if strings.Contains(out, bad) {
			t.Errorf("лишилось %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "[Render thread/INFO]") {
		t.Errorf("корисний текст зіпсовано:\n%s", out)
	}
}

func TestForSharingKeepsWordsContainingNickname(t *testing.T) {
	out := ForSharing("UserInterface loaded, superuser ok", []string{"User"})
	if out != "UserInterface loaded, superuser ok" {
		t.Fatalf("зіпсовано слова: %s", out)
	}
}

func TestHideHomeUserWithSpaces(t *testing.T) {
	out := hideHomeUser(`at C:\Users\Ivan Petrov\AppData\x.jar`, filepath.FromSlash("C:/Users/Ivan Petrov"))
	if strings.Contains(out, "Petrov") {
		t.Fatal(out)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if got := ForSharing(filepath.Join(home, "mods"), nil); strings.Contains(got, filepath.Base(home)+string(filepath.Separator)) {
			t.Fatal(got)
		}
	}
}
