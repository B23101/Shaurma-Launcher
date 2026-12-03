package gallery

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
}

func TestFolderRejectsEscapingNames(t *testing.T) {
	f := Folder{Dir: t.TempDir()}
	for _, name := range []string{"", "..", "../x.png", `..\x.png`, "a/b.png", "."} {
		if _, err := f.Path(name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

func TestFolderListRenameDelete(t *testing.T) {
	dir := t.TempDir()
	f := Folder{Dir: dir}
	writeTestPNG(t, filepath.Join(dir, "a.png"), 640, 360)
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)

	list := f.List(map[string]Meta{"a.png": {Title: "hi"}})
	if len(list) != 1 || list[0].Title != "hi" || list[0].Width != 640 {
		t.Fatalf("list: %+v", list)
	}
	if _, err := f.Thumbnail("a.png"); err != nil {
		t.Fatal(err)
	}
	name, err := f.Rename("a.png", "b")
	if err != nil || name != "b.png" {
		t.Fatalf("rename: %q %v", name, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, thumbnailDir)); len(entries) != 0 {
		t.Fatal("thumbnail of renamed file kept")
	}
	if err := f.Delete("b.png"); err != nil {
		t.Fatal(err)
	}
	if f.Signature() != "0:0" {
		t.Fatal(f.Signature())
	}
}

func TestFolderNewSince(t *testing.T) {
	dir := t.TempDir()
	f := Folder{Dir: dir}
	writeTestPNG(t, filepath.Join(dir, "old.png"), 2, 2)
	seen := map[string]int64{}
	noMeta := func(string) Meta { return Meta{} }
	if got := f.NewSince(seen, true, noMeta); len(got) != 0 {
		t.Fatal("baseline reported files")
	}
	writeTestPNG(t, filepath.Join(dir, "new.png"), 2, 2)
	got := f.NewSince(seen, false, noMeta)
	if len(got) != 1 || got[0].FileName != "new.png" {
		t.Fatalf("new: %+v", got)
	}
	if again := f.NewSince(seen, false, noMeta); len(again) != 0 {
		t.Fatal("reported twice")
	}
}
