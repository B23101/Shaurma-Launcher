package main

import (
	"path/filepath"
	"testing"
)

func TestShortcutArgsWithSpaces(t *testing.T) {
	a := &App{}
	line := a.shortcutLaunchArgs("Снайпера дикий захід", ShortcutOptions{AccountID: "acc", AutoJoinServer: "host:1"})
	if line != `--launch "Снайпера дикий захід" --account acc --server host:1` {
		t.Fatal(line)
	}
	for _, s := range []string{line, "--launch Снайпера дикий захід --account acc --server host:1"} {
		pid, opts, ok := parseShortcutLaunchArgs(s)
		if !ok || pid != "Снайпера дикий захід" || opts.AccountID != "acc" || opts.AutoJoinServer != "host:1" {
			t.Errorf("%s → %q %+v", s, pid, opts)
		}
	}
	if pid, _, _ := parseShortcutLaunchArgs("--launch pack"); pid != "pack" {
		t.Error(pid)
	}
}

func TestHealTruncatedShortcut(t *testing.T) {
	const id = "Снайпера дикий захід"
	known := func(x string) bool { return x == id || x == "other" }
	pathOf := func(v string) string { return decodeShortcutEntry(v).Path }
	lnk := encodeShortcutEntry(shortcutEntry{Path: filepath.Join("d", "a.lnk")})

	// Обидва записи ведуть на той самий файл — саме так ярлик губив іконку після кожного старту.
	reg := shortcutRegistry{id: lnk, "Снайпера": lnk}
	if rw := healShortcutKeys(reg, pathOf, known, []string{id, "other"}); !rw[id] || len(reg) != 1 {
		t.Fatalf("%v %v", rw, reg)
	}
	// Лишився тільки обрізаний запис.
	reg = shortcutRegistry{"Снайпера": lnk}
	if rw := healShortcutKeys(reg, pathOf, known, []string{id, "other"}); !rw[id] || reg[id] == "" || len(reg) != 1 {
		t.Fatalf("%v %v", rw, reg)
	}
	// Неоднозначно або невідомо — нічого не чіпаємо.
	reg = shortcutRegistry{"Снайпера": lnk}
	if rw := healShortcutKeys(reg, pathOf, known, []string{id, "Снайпера покинуте місто"}); len(rw) != 0 || len(reg) != 1 {
		t.Fatalf("%v %v", rw, reg)
	}
}
