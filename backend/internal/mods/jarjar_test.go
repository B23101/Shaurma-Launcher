package mods

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestJarJarWrapperIdentity(t *testing.T) {
	toml := func(id string) []byte {
		return []byte("modLoader=\"javafml\"\n[[mods]]\nmodId=\"" + id + "\"\nversion=\"1.0\"\ndisplayName=\"" + id + "\"\n")
	}
	inner := func(id string) []byte { return zipOf(t, map[string][]byte{"META-INF/neoforge.mods.toml": toml(id)}) }
	for name, c := range map[string]struct {
		files map[string][]byte
		want  string
	}{
		"connector-2.0.jar": {map[string][]byte{"META-INF/jarjar/org.sinytra.connector-2.0-mod.jar": inner("connector")}, "connector"},
		// Бібліотека, що несе чужий мод, не стає цим модом.
		"somelib-1.0.jar": {map[string][]byte{"META-INF/jarjar/jei-19.0.jar": inner("jei")}, "somelib-1.0"},
		// Власні метадані важливіші за вкладені.
		"create-6.jar": {map[string][]byte{"META-INF/neoforge.mods.toml": toml("create"), "META-INF/jarjar/flywheel-mod.jar": inner("flywheel")}, "create"},
	} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, zipOf(t, c.files), 0644); err != nil {
			t.Fatal(err)
		}
		if got := parseJar(path).ID; got != c.want {
			t.Errorf("%s: ID %q, очікували %q", name, got, c.want)
		}
	}
}
