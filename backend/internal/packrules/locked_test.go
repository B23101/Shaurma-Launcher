package packrules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlayerCanTurnOffForcedRule(t *testing.T) {
	dir := t.TempDir()
	opts := filepath.Join(dir, OptionsFile)
	if err := os.WriteFile(opts, []byte("guiScale:4\nlang:en_us\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Rules{Values: []ValueRule{
		{Key: "guiScale", Value: "2", Mode: ModeForce},
		{Key: "lang", Value: "uk_ua", Mode: ModeForce},
		{Key: "fov", Value: "0.5", Mode: ModeDefault},
	}}
	list := LockedList(r, []string{"val:options.txt|guiScale"})
	if len(list) != 2 || !list[0].Off || list[1].Off {
		t.Fatalf("locked list: %+v", list)
	}
	Apply(dir, Without(r, []string{"val:options.txt|guiScale"}))
	data, _ := os.ReadFile(opts)
	d := Parse(FormatOptions, string(data))
	for key, want := range map[string]string{"guiScale": "4", "lang": "uk_ua", "fov": "0.5"} {
		if got, _ := d.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
