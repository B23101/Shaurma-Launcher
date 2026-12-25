package minecraft

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitWrapper(t *testing.T) {
	spaced := filepath.Join(t.TempDir(), "my wrap.exe")
	if err := os.WriteFile(spaced, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string][]string{
		"gamemoderun":                       {"gamemoderun"},
		"  prog --flag  x ":                 {"prog", "--flag", "x"},
		`"C:\Tools dir\w.exe" --a 'b c' ""`: {`C:\Tools dir\w.exe`, "--a", "b c", ""},
		spaced:                              {spaced},
	} {
		if got := splitWrapper(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, очікував %q", in, got, want)
		}
	}
	cmd := wrappedCommand("prog --x", "java", []string{"-jar"})
	if !reflect.DeepEqual(cmd.Args, []string{"prog", "--x", "java", "-jar"}) {
		t.Fatal(cmd.Args)
	}
}
