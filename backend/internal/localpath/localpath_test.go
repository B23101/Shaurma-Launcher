package localpath

import (
	"runtime"
	"testing"
)

func TestCheck(t *testing.T) {
	good := []string{"", "/home/me/a.json"}
	bad := []string{`\\evil\share\java.exe`, "//evil/share", `\\?\C:\x`, `\\.\pipe\x`, "relative/a.json", "a.json", "x\x00y"}
	if runtime.GOOS == "windows" {
		good = []string{"", `C:\Users\me\a.json`, "D:/Games/pack"}
		bad = append(bad, "C:relative", `\rooted\no-drive`)
	}
	for _, p := range good {
		if err := Check(p); err != nil {
			t.Errorf("%q rejected", p)
		}
	}
	for _, p := range bad {
		if err := Check(p); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
}
