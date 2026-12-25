package worldedit

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/nbt"
)

func TestSettingsKeepTypes(t *testing.T) {
	w := World{t.TempDir()}
	root := &nbt.Root{Compound: comp("Data", comp("LevelName", nbt.String("a"), "allowCommands", int8(0), "GameType", int32(0), "Difficulty", int8(2),
		"SpawnX", int32(5), "GameRules", comp("keepInventory", nbt.String("false"), "randomTickSpeed", nbt.String("3")),
		"Player", comp("playerGameType", int32(0))), "fml", comp("x", int32(1)))}
	b, err := nbt.WriteFile(root, nbt.GzipFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Dir, "level.dat"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(m map[string]string) error {
		s := &Stage{Dir: t.TempDir()}
		if err := w.SaveSettings(s, m); err != nil {
			return err
		}
		apply(t, w, s)
		return nil
	}
	if err := save(map[string]string{"LevelName": "Мій світ 😀", "allowCommands": "true", "GameType": "creative", "Difficulty": "hard", "keepInventory": "true", "randomTickSpeed": "20"}); err != nil {
		t.Fatal(err)
	}
	d, err := w.OpenDoc("level.dat")
	if err != nil {
		t.Fatal(err)
	}
	data := d.Root.Compound.Compound("Data")
	r := data.Compound("GameRules")
	if data.Str("LevelName") != "Мій світ 😀" || data.Get("allowCommands") != int8(1) || data.Get("GameType") != int32(1) || data.Get("Difficulty") != int8(3) ||
		r.Get("keepInventory") != nbt.String("true") || r.Get("randomTickSpeed") != nbt.String("20") || data.Compound("Player").Get("playerGameType") != int32(1) {
		t.Fatalf("%+v", data)
	}
	if !d.Root.Has("fml") || data.Get("SpawnX") != int32(5) {
		t.Fatal("зникли чужі дані")
	}
	for _, bad := range []map[string]string{{"Difficulty": "x"}, {"SpawnX": "99999999999"}, {"LevelName": " "}, {"немає": "1"}, {"randomTickSpeed": "abc"}} {
		if save(bad) == nil {
			t.Errorf("прийнято %v", bad)
		}
	}
}

func TestTreeEdits(t *testing.T) {
	d := &Doc{Root: &nbt.Root{Compound: comp("a", int8(1), "l", list(nbt.TagInt, int32(1), int32(2)), "c", comp("s", nbt.String("x")))}}
	if _, err := d.Set([]string{"a"}, "200"); err == nil {
		t.Fatal("byte не вміщає 200")
	}
	if _, err := d.Set([]string{"l", "1"}, "7"); err != nil {
		t.Fatal(err)
	}
	if err := d.Add([]string{"l"}, "", "", "9"); err != nil {
		t.Fatal(err)
	}
	if err := d.Add([]string{"c"}, "s", "int", "1"); err == nil {
		t.Fatal("дубль назви")
	}
	if err := d.Remove([]string{"l", "0"}); err != nil {
		t.Fatal(err)
	}
	if got := format(d.Root.List("l").Items[0]) + format(d.Root.List("l").Items[1]); got != "79" {
		t.Fatal(got)
	}
	if _, err := d.Bytes(); err != nil {
		t.Fatal(err)
	}
}
