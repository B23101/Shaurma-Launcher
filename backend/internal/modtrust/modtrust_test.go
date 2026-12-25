package modtrust

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/fsutil"
)

func jar(t *testing.T, path, body string) File {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := fsutil.SHA1File(path)
	if err != nil {
		t.Fatal(err)
	}
	return File{Name: filepath.Base(path), Path: path, SHA1: h, Size: int64(len(body))}
}

func project(t *testing.T, root string) {
	t.Helper()
	jar(t, filepath.Join(root, "build.gradle"), "x")
	if err := os.MkdirAll(filepath.Join(root, "build", "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func none([]File) (map[string]bool, error) { return nil, nil }

func TestLocallyBuiltJarIsTrustedAndRemembered(t *testing.T) {
	dir := t.TempDir()
	s, fresh := Open(filepath.Join(dir, "trust.json"))
	if !fresh {
		t.Fatal("нове сховище мало бути fresh")
	}
	root := filepath.Join(dir, "proj")
	project(t, root)
	built := jar(t, filepath.Join(root, "build", "libs", "my.jar"), "v1")
	if r := s.Check([]File{built}, none, none); len(r.Unknown) != 0 {
		t.Fatalf("%+v", r)
	}
	// Нова збірка, скопійована в mods вручну під іншою назвою.
	jar(t, filepath.Join(root, "build", "libs", "my.jar"), "v2")
	copied := jar(t, filepath.Join(dir, "mods", "renamed.jar"), "v2")
	if r := s.Check([]File{copied}, none, none); len(r.Unknown) != 0 {
		t.Fatalf("копію власного мода не впізнано: %+v", r)
	}
	other := jar(t, filepath.Join(dir, "mods", "other.jar"), "zz")
	if r := s.Check([]File{other}, none, none); len(r.Unknown) != 1 {
		t.Fatal("чужий файл пропущено")
	}
}

func TestUnpackedSourcesAreNotLocalBuild(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "trust.json"))
	root := filepath.Join(dir, "downloaded")
	jar(t, filepath.Join(root, "build.gradle"), "x")
	f := jar(t, filepath.Join(root, "build", "libs", "evil.jar"), "evil")
	if r := s.Check([]File{f}, none, none); len(r.Unknown) != 1 {
		t.Fatal("архів із теками збірки не має бути довіреним")
	}
}

func TestCatalogsAndUserDecision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trust.json")
	s, _ := Open(path)
	a, b, c := jar(t, filepath.Join(dir, "a.jar"), "a"), jar(t, filepath.Join(dir, "b.jar"), "bb"), jar(t, filepath.Join(dir, "c.jar"), "ccc")
	only := func(f File) Lookup {
		return func([]File) (map[string]bool, error) { return map[string]bool{f.SHA1: true}, nil }
	}
	r := s.Check([]File{a, b, c}, only(a), only(b))
	if len(r.Unknown) != 1 || r.Unknown[0].Name != "c.jar" || !r.Complete {
		t.Fatalf("%+v", r)
	}
	if err := s.Trust(r.Unknown); err != nil {
		t.Fatal(err)
	}
	s, _ = Open(path)
	fail := func([]File) (map[string]bool, error) { return nil, errors.New("offline") }
	if r = s.Check([]File{a, b, c}, fail, fail); len(r.Unknown) != 0 {
		t.Fatalf("рішення не збережено: %+v", r)
	}
	if err := s.Untrust(c.SHA1); err != nil {
		t.Fatal(err)
	}
	if r = s.Check([]File{c}, fail, fail); len(r.Unknown) != 1 || r.Complete {
		t.Fatalf("%+v", r)
	}
}
