package modsource

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelinkFileSource(t *testing.T) {
	st, mods, ext := setup(t)
	old := filepath.Join(ext, "a.jar")
	write(t, old, "1")
	src, err := st.Add(KindFile, old, mods)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Sync(mods, nil); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(old)

	// Те саме ім'я в іншій теці: копія оновлюється на місці.
	moved := filepath.Join(ext, "new", "a.jar")
	write(t, moved, "2")
	if err := st.Relink(src.ID, moved, mods, false); err != nil {
		t.Fatal(err)
	}
	if res, _ := st.Sync(mods, nil); len(res.Missing) != 0 || read(t, filepath.Join(mods, "a.jar")) != "2" {
		t.Fatalf("копія не оновилась: %+v", res)
	}

	// Нова назва файлу: стара копія зникає, щоб мод не подвоївся.
	next := filepath.Join(ext, "new", "a-2.jar")
	write(t, next, "3")
	if err := st.Relink(src.ID, next, mods, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Sync(mods, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(mods, "a.jar")); err == nil {
		t.Fatal("стара копія лишилася")
	}
	if read(t, filepath.Join(mods, "a-2.jar")) != "3" {
		t.Fatal("нової копії немає")
	}
	if err := st.Relink(src.ID, ext, mods, false); err == nil {
		t.Fatal("відкріплене джерело не можна перевказати")
	}
}

func TestForgetKeepsCopies(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "1")
	src, err := st.Add(KindFile, jar, mods)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Sync(mods, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Forget(src.ID); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(mods, "a.jar")) != "1" {
		t.Fatal("копія мала лишитися")
	}
	if cfg, _ := st.Load(); len(cfg.Sources) != 0 {
		t.Fatalf("джерело лишилося: %+v", cfg)
	}
}
