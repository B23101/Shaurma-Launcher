package multibuild

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// replaced — вміст усіх файлів, які лаунчер відклав перед заміною.
func replaced(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	_ = filepath.WalkDir(service(dir, "replaced"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(p)
			all.Write(data)
		}
		return nil
	})
	return all.String()
}

// «Основа важливіша» замінює файл гравця, але його версія лишається.
func TestParentWinsKeepsOldVersion(t *testing.T) {
	v, parent, child := setup(t)
	rules := DefaultRules("main")
	rules.Categories[CatConfig] = Rule{Mode: ModeSync, Edit: EditParentWins}
	if err := SaveRules(child, rules); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	write(t, child, "config/a.properties", "x=гравець\n")
	write(t, parent, "config/a.properties", "x=основа\n")
	assemble(t, v)
	if read(child, "config/a.properties") != "x=основа\n" || !strings.Contains(replaced(t, child), "x=гравець") {
		t.Fatal(read(child, "config/a.properties"), replaced(t, child))
	}
}

// Назва в іншому регістрі на Windows — той самий файл.
func TestOwnFileInOtherCaseSurvives(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("лише там, де регістр назв не має значення")
	}
	v, parent, child := setup(t)
	write(t, child, "config/Extra.json", "моє")
	write(t, parent, "config/extra.json", "чуже")
	assemble(t, v)
	if !strings.Contains(replaced(t, child), "моє") {
		t.Fatal("свій файл затерто без копії")
	}
}

// Зникла тека модів основи — не привід забирати моди у варіанта.
func TestLostParentFolderStops(t *testing.T) {
	v, parent, child := setup(t)
	assemble(t, v)
	if err := os.Rename(filepath.Join(parent, "mods"), filepath.Join(parent, "mods old")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Assemble(); err == nil {
		t.Fatal("збирання мало зупинитись")
	}
	if read(child, "mods/sodium-1.jar") != "sodium v1" {
		t.Fatal("мод зник із варіанта")
	}
	write(t, parent, "mods/map-1.jar", "map v1") // тека є: решту модів справді прибрали
	assemble(t, v)
	if read(child, "mods/sodium-1.jar") != "<немає>" {
		t.Fatal("прибраний в основі мод лишився")
	}
}

func TestLinkedFolderIsVisible(t *testing.T) {
	v, parent, child := setup(t)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.Rename(filepath.Join(parent, "mods"), other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(parent, "mods")); err != nil {
		t.Skip("посилання недоступні: ", err)
	}
	assemble(t, v)
	if read(child, "mods/sodium-1.jar") != "sodium v1" {
		t.Fatal("моди з винесеної теки не видно")
	}
}

// Свій параметр, якого нова версія основи вже не має, злити нікуди: файл лишається гравцеві.
func TestMergeNeverDropsOwnValue(t *testing.T) {
	v, parent, child := setup(t)
	rules := DefaultRules("main")
	rules.Categories[CatConfig] = Rule{Mode: ModeSync, Edit: EditMerge}
	write(t, parent, "config/m.toml", "a = 1\nb = 1\n")
	if err := SaveRules(child, rules); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	write(t, child, "config/m.toml", "a = 1\nb = 7\n")
	write(t, parent, "config/m.toml", "a = 2\n")
	rep := assemble(t, v)
	if read(child, "config/m.toml") != "a = 1\nb = 7\n" || len(rep.Conflicts) != 1 {
		t.Fatal(read(child, "config/m.toml"), rep)
	}
	write(t, parent, "config/m.toml", "a = 2\nb = 1\n")
	if err := RestoreMissing(child); err != nil {
		t.Fatal(err)
	}
}

func sharedPair(t *testing.T, level string) (Group, string, string) {
	t.Helper()
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	write(t, a, "options.txt", "fov:70\n")
	write(t, b, "options.txt", "fov:70\n")
	g := Group{Store: Store{Root: filepath.Join(root, StoreDirName)}, Root: a, Dir: func(m string) (string, bool) { return filepath.Join(root, m), true }}
	if err := g.Share("options.txt", level, []string{"a", "b"}, "a", nil, nil); err != nil {
		t.Fatal(err)
	}
	return g, a, b
}

// Гра, що впала під час запису, лишає порожній файл: він не розходиться по варіантах.
func TestEmptySharedFileIsRestored(t *testing.T) {
	for _, level := range []string{LevelParams, LevelFile} {
		g, a, b := sharedPair(t, level)
		write(t, a, "options.txt", "")
		if _, _, err := g.Sync(); err != nil {
			t.Fatal(err)
		}
		if read(b, "options.txt") != "fov:70\n" || !strings.Contains(read(a, "options.txt"), "fov:70") {
			t.Fatalf("%s: %q %q", level, read(a, "options.txt"), read(b, "options.txt"))
		}
	}
}

func TestSharedSurvivesLostStore(t *testing.T) {
	g, a, b := sharedPair(t, LevelParams)
	if err := os.RemoveAll(filepath.Join(g.Store.Root, "objects")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.Sync(); err != nil {
		t.Fatal(err)
	}
	write(t, a, "options.txt", "fov:90\n")
	if _, _, err := g.Sync(); err != nil || read(b, "options.txt") != "fov:90\n" {
		t.Fatal(err, read(b, "options.txt"))
	}
}

// Поки стан не читається, невідомо, що ще потрібне: сховище чіпати не можна.
func TestReferencesReportBrokenState(t *testing.T) {
	v, _, child := setup(t)
	assemble(t, v)
	if err := References(child, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	write(t, child, ServiceDir+"/"+lockName, "{обірвано")
	if References(child, map[string]bool{}) == nil {
		t.Fatal("пошкоджений стан не помічено")
	}
	LoadLock(child)
	if read(child, ServiceDir+"/"+lockName+".broken") != "{обірвано" {
		t.Fatal("пошкоджений стан не відкладено")
	}
	if References(filepath.Join(child, "немає"), map[string]bool{}) == nil {
		t.Fatal("недоступну теку не помічено")
	}
}
