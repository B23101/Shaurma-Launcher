package modsource

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func jar(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for n, body := range files {
		w, _ := z.Create(n)
		_, _ = w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func fabricMod(id, version string) map[string]string {
	return map[string]string{"fabric.mod.json": `{"schemaVersion":1,"id":"` + id + `","name":"` + id + `","version":"` + version + `"}`, "a/Main.class": version}
}

func uses(list []Candidate) map[string]bool {
	out := map[string]bool{}
	for _, c := range list {
		if c.Use {
			out[c.FileName] = true
		}
	}
	return out
}

func TestCandidatesRecogniseRealMods(t *testing.T) {
	dir := t.TempDir()
	jar(t, filepath.Join(dir, "alpha-1.jar"), fabricMod("alpha", "1"))
	jar(t, filepath.Join(dir, "alpha-2.jar"), fabricMod("alpha", "2"))
	_ = os.Chtimes(filepath.Join(dir, "alpha-1.jar"), time.Now(), time.Now().Add(-time.Hour))
	src := fabricMod("alpha", "2")
	delete(src, "a/Main.class")
	src["a/Main.java"] = "class Main {}"
	jar(t, filepath.Join(dir, "alpha-2-sources.jar"), src)
	jar(t, filepath.Join(dir, "lib.jar"), map[string]string{"b/Lib.class": "x"})
	write(t, filepath.Join(dir, "fake.jar"), "не архів")

	list, err := Candidates(dir, nil, nil)
	if err != nil || len(list) != 5 {
		t.Fatalf("%d %v", len(list), err)
	}
	if got := uses(list); len(got) != 1 || !got["alpha-2.jar"] {
		t.Fatalf("мав лишитись лише новий справжній мод: %v", got)
	}
	list, _ = Candidates(dir, []string{"alpha@fabric"}, []string{"file:lib.jar"})
	if got := uses(list); len(got) != 1 || !got["lib.jar"] {
		t.Fatalf("вибір гравця не враховано: %v", got)
	}
}

// Вибір теки копіює лише позначені моди, не чіпає чужі й тримається після зміни версії.
func TestPickSyncFollowsSelection(t *testing.T) {
	st, mods, ext := setup(t)
	write(t, filepath.Join(mods, "own.jar"), "own")
	jar(t, filepath.Join(ext, "a-1.jar"), fabricMod("a", "1"))
	jar(t, filepath.Join(ext, "b-1.jar"), fabricMod("b", "1"))
	src, err := st.Add(KindPick, ext, mods)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetPick(src.ID, []string{"b@fabric"}, nil); err != nil {
		t.Fatal(err)
	}
	_, _ = st.Sync(mods, nil)
	in := func(n string) bool { return exists(filepath.Join(mods, n)) }
	if !in("a-1.jar") || in("b-1.jar") || !in("own.jar") {
		t.Fatal("скопійовано не те, що вибрано")
	}
	_ = os.Remove(filepath.Join(ext, "a-1.jar"))
	jar(t, filepath.Join(ext, "a-2.jar"), fabricMod("a", "2"))
	jar(t, filepath.Join(ext, "b-2.jar"), fabricMod("b", "2"))
	_, _ = st.Sync(mods, nil)
	if in("a-1.jar") || !in("a-2.jar") || in("b-2.jar") || !in("own.jar") {
		t.Fatal("нова версія мала замінити стару, а знятий мод — лишитись знятим")
	}
	// Недописаний збиранням файл не забирає робочу копію.
	write(t, filepath.Join(ext, "a-2.jar"), "ще пишеться")
	_, _ = st.Sync(mods, nil)
	if !in("a-2.jar") {
		t.Fatal("копію видалено через недописане джерело")
	}
	jar(t, filepath.Join(ext, "a-2.jar"), fabricMod("a", "2"))

	if ok, err := st.UnlinkByFile("a-2.jar", mods, false); !ok || err != nil || in("a-2.jar") {
		t.Fatalf("видалення мода з теки: %v %v", ok, err)
	}
	_, _ = st.Sync(mods, nil)
	if in("a-2.jar") {
		t.Fatal("видалений мод повернувся")
	}
}
