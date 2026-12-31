package multibuild

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Мод основи, пропущений через власний, видно в стані варіанта; щойно власного не стане, мод береться.
func TestSkippedModIsRemembered(t *testing.T) {
	v, _, child := setup(t)
	write(t, child, "mods/my-sodium.jar", "sodium custom")
	assemble(t, v)
	for range 2 { // і в повторному збиранні теж
		if rep := assemble(t, v); !slices.Equal(rep.Skipped, []string{"mods/sodium-1.jar"}) {
			t.Fatalf("пропущений мод не названо: %+v", rep)
		}
	}
	own := OwnTwins(child, modID, map[string]bool{"sodium": true})
	if len(own) != 1 || !slices.Equal(own["sodium"], []string{"mods/my-sodium.jar"}) {
		t.Fatal("власний мод не знайдено:", own)
	}
	if err := os.Remove(filepath.Join(child, "mods", "my-sodium.jar")); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	if read(child, "mods/sodium-1.jar") != "sodium v1" || len(LoadLock(child).Skipped) != 0 {
		t.Fatal("мод основи не повернувся")
	}
}

// «Взяти з основи» замінює власний мод, але його файл лишається в теці замінених.
func TestPreferParentKeepsOwnCopy(t *testing.T) {
	v, _, child := setup(t)
	write(t, child, "mods/my-sodium.jar", "sodium custom")
	assemble(t, v)
	if err := v.PreferParent("mods/sodium-1.jar", "sodium"); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	if read(child, "mods/sodium-1.jar") != "sodium v1" || read(child, "mods/my-sodium.jar") != "<немає>" {
		t.Fatal("мод не замінено")
	}
	if !strings.Contains(replaced(t, child), "sodium custom") {
		t.Fatal("власний файл втрачено")
	}
}

// Повертається лише вибраний файл, решта чекає на рішення.
func TestRestoreOneMissing(t *testing.T) {
	v, _, child := setup(t)
	assemble(t, v)
	_ = os.Remove(filepath.Join(child, "mods", "sodium-1.jar"))
	_ = os.Remove(filepath.Join(child, "mods", "map-1.jar"))
	if rep := assemble(t, v); len(rep.Missing) != 2 {
		t.Fatalf("%+v", rep)
	}
	if err := RestoreMissing(child, "mods/map-1.jar"); err != nil {
		t.Fatal(err)
	}
	if rep := assemble(t, v); !slices.Equal(rep.Missing, []string{"mods/sodium-1.jar"}) || read(child, "mods/map-1.jar") != "map v1" {
		t.Fatalf("%+v", rep)
	}
}

// Помилка збирання називає файл, на якому воно зупинилося.
func TestAssembleErrorNamesFile(t *testing.T) {
	v, _, child := setup(t)
	// На місці мода стоїть непорожня тека: поставити файл неможливо.
	write(t, child, "mods/sodium-1.jar/x.txt", "x")
	_, err := v.Assemble()
	var fe *FileError
	if !errors.As(err, &fe) || fe.Path != "mods/sodium-1.jar" {
		t.Fatal("файл не названо:", err)
	}
}
