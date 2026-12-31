package worldbackup

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateRestoreUndo(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	level := filepath.Join(root, "My World", "level.dat")
	write(t, level, "v1")
	write(t, filepath.Join(root, "My World", "session.lock"), "x")

	b, err := Create(root, "My World", dir, KindManual, "pc", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Files != 1 {
		t.Fatalf("session.lock must be skipped, files=%d", b.Files)
	}
	write(t, level, "v2")
	preID, err := Restore(root, "My World", b.Path, dir, "pc")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, level); got != "v1" {
		t.Fatalf("restored %q", got)
	}
	pre, err := Find(preID, dir)
	if err != nil || pre.Kind != KindPreRestore || pre.World != "My World" {
		t.Fatalf("pre-restore copy: %+v %v", pre, err)
	}
	if _, err := Restore(root, "My World", pre.Path, dir, "pc"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, level); got != "v2" {
		t.Fatalf("undo gave %q", got)
	}
	name, err := RestoreAsNew(root, "My World", "My World (copy)", b.Path)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(root, name, "level.dat")) != "v1" || read(t, level) != "v2" {
		t.Fatal("restore as new must not touch the original")
	}
	left, _ := filepath.Glob(filepath.Join(root, ".shaurma-restore-*"))
	if len(left) != 0 {
		t.Fatalf("staging left behind: %v", left)
	}
}

func TestPruneKeepsNewestAndSafetyCopies(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "w", "level.dat"), "x")
	old := time.Now().AddDate(0, 0, -90)
	for i, kind := range []string{KindAuto, KindAuto, KindAuto, KindPreRestore} {
		b, err := Create(root, "w", dir, kind, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		when := old.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(b.Path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if n := Prune("w", Config{KeepDays: 30}, dir); n != 2 {
		t.Fatalf("removed %d", n)
	}
	if got := len(List("w", dir)); got != 2 {
		t.Fatalf("left %d", got)
	}
}

func TestMoveAndSimilarNames(t *testing.T) {
	root, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "w", "level.dat"), "a")
	write(t, filepath.Join(root, "w-2", "level.dat"), "b")
	for _, w := range []string{"w", "w-2"} {
		if _, err := Create(root, w, from, KindManual, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := MoveAll("w", from, to); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if len(List("w-2", from)) != 1 || len(List("w", to)) != 1 || len(List("w", from)) != 0 {
		t.Fatal("wrong copies moved")
	}
}

func TestInspectAndNames(t *testing.T) {
	var nbt bytes.Buffer
	nbt.WriteString("\x0a\x00\x00\x08\x00\x09LevelName\x00\x04Base\x04\x00\x0aLastPlayed")
	_ = binary.Write(&nbt, binary.BigEndian, int64(1700000000000))
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(nbt.Bytes())
	_ = zw.Close()
	root, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "w", "level.dat"), gz.String())
	b, err := Create(root, "w", dir, KindManual, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Inspect(b.Path)
	if err != nil || p.LevelName != "Base" || p.LastPlayed != 1700000000000 {
		t.Fatalf("%+v %v", p, err)
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "c:"} {
		if CheckName(bad) == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	if SafeSegment(`a<b>:c. `) != "a_b_c" {
		t.Errorf("segment %q", SafeSegment(`a<b>:c. `))
	}
}

// «Раз на добу» й денний ліміт діють на всі автокопії, навіть коли файл копії вже прибрано з ПК.
func TestDailyLimitSurvivesRemovedCopy(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "W", "level.dat"), "x")
	target := Target{Root: root, Settings: root, Owner: "o", Base: t.TempDir()}
	for _, c := range []Config{
		{Enabled: true, OnExit: true, OnStart: true, IntervalMin: 1440},
		{Enabled: true, OnExit: true, OnStart: true, MaxPerDay: 1},
	} {
		if err := SetWorld(root, "W", c); err != nil {
			t.Fatal(err)
		}
		info, err := target.Backup("W", KindAuto, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := target.Delete("W", info.ID); err != nil {
			t.Fatal(err)
		}
		// Збереження з вікна налаштувань не стирає записаний час копій.
		if err := target.Save("W", c); err != nil {
			t.Fatal(err)
		}
		if target.Wants("W", TriggerExit) || target.Wants("W", TriggerStart) {
			t.Fatalf("зайва автокопія: %+v", c)
		}
	}
}
