package modsource

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Під час гри джерело додається одразу, а оновлення наявного файлу чекає її зупинки.
func TestLiveSyncAddsButDefersUpdates(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "v1")
	if _, err := st.Add(KindFile, jar, mods); err != nil {
		t.Fatal(err)
	}
	if res, err := st.SyncLive(mods, nil); err != nil || res.Restored != 1 {
		t.Fatalf("новий мод: %+v %v", res, err)
	}
	write(t, jar, "v2-new")
	if res, _ := st.SyncLive(mods, nil); res.Deferred != 1 || res.Changed() {
		t.Fatalf("оновлення мало відкластись: %+v", res)
	}
	if read(t, filepath.Join(mods, "a.jar")) != "v1" {
		t.Fatal("зайнятий файл змінено під час гри")
	}
	if res, _ := st.Sync(mods, nil); res.Copied != 1 || read(t, filepath.Join(mods, "a.jar")) != "v2-new" {
		t.Fatalf("після зупинки файл не оновився: %+v", res)
	}
}

func TestLiveDetachRemovesCopyAfterStop(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "v1")
	src, err := st.Add(KindFile, jar, mods)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.Sync(mods, nil)
	if err := st.Detach(src.ID, mods, true); err != nil {
		t.Fatal(err)
	}
	v, _ := st.View()
	if len(v.Sources) != 0 || len(v.Removing) != 1 || !exists(filepath.Join(mods, "a.jar")) {
		t.Fatalf("джерело відкріплене, копія чекає: %+v", v)
	}
	if n, err := st.ApplyPending(mods); n != 1 || err != nil || exists(filepath.Join(mods, "a.jar")) {
		t.Fatalf("копія не видалилась: %d %v", n, err)
	}
	if len(st.Pending()) != 0 {
		t.Fatal("черга не спорожніла")
	}
}

// Повторно прикріплене джерело скасовує видалення своєї копії.
func TestReattachCancelsRemoval(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "v1")
	src, _ := st.Add(KindFile, jar, mods)
	_, _ = st.Sync(mods, nil)
	_ = st.Detach(src.ID, mods, true)
	if _, err := st.Add(KindFile, jar, mods); err != nil {
		t.Fatal(err)
	}
	_, _ = st.SyncLive(mods, nil)
	if n, _ := st.ApplyPending(mods); n != 0 || !exists(filepath.Join(mods, "a.jar")) {
		t.Fatal("потрібну копію видалено")
	}
}

func TestPendingSkipsReplacedFileAndDisables(t *testing.T) {
	st, mods, _ := setup(t)
	a, b := filepath.Join(mods, "a.jar"), filepath.Join(mods, "b.jar")
	write(t, a, "old")
	write(t, b, "b")
	_ = st.Postpone(mods, "a.jar", PendingRemove)
	_ = st.Postpone(mods, "b.jar", PendingDisable)
	write(t, a, "another file")
	_ = os.Chtimes(a, time.Now(), time.Now().Add(time.Minute))
	if _, err := st.ApplyPending(mods); err != nil {
		t.Fatal(err)
	}
	if !exists(a) || exists(b) || !exists(b+disabledSuffix) {
		t.Fatal("новий файл мав лишитись, а b.jar — вимкнутись")
	}
}

// Тека-джерело, прикріплена під час гри, стає повним дзеркалом після зупинки.
func TestLiveFolderMirrorsAfterStop(t *testing.T) {
	st, mods, ext := setup(t)
	write(t, filepath.Join(mods, "own.jar"), "own")
	write(t, filepath.Join(ext, "new.jar"), "new")
	if _, err := st.Add(KindFolder, ext, mods); err != nil {
		t.Fatal(err)
	}
	_, _ = st.SyncLive(mods, nil)
	if !exists(filepath.Join(mods, "own.jar")) || !exists(filepath.Join(mods, "new.jar")) {
		t.Fatal("під час гри мод лише додається")
	}
	_, _ = st.Sync(mods, nil)
	if exists(filepath.Join(mods, "own.jar")) || !exists(filepath.Join(mods, "new.jar")) {
		t.Fatal("після зупинки тека має збігатися з джерелом")
	}
	_ = os.Remove(filepath.Join(ext, "new.jar"))
	_, _ = st.SyncLive(mods, nil)
	if !exists(filepath.Join(mods, "new.jar")) {
		t.Fatal("файл видалено під час гри")
	}
	_, _ = st.Sync(mods, nil)
	if exists(filepath.Join(mods, "new.jar")) {
		t.Fatal("прибраний із джерела файл лишився")
	}
}
