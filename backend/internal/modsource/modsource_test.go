package modsource

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setup(t *testing.T) (Store, string, string) {
	t.Helper()
	ResetReported()
	root := t.TempDir()
	return Store{Root: root, Name: NameMods}, filepath.Join(root, ".minecraft", "mods"), t.TempDir()
}

func TestFileSourceCopyUpdateRestore(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "mymod.jar")
	write(t, jar, "v1")
	if _, err := st.Add(KindFile, jar, mods); err != nil {
		t.Fatal(err)
	}

	res, err := st.Sync(mods, nil)
	if err != nil || res.Restored != 1 {
		t.Fatalf("перше копіювання: %+v %v", res, err)
	}
	if read(t, filepath.Join(mods, "mymod.jar")) != "v1" {
		t.Fatal("копія не збігається")
	}

	res, _ = st.Sync(mods, nil)
	if res.Changed() {
		t.Fatalf("зайва зміна: %+v", res)
	}

	write(t, jar, "v2")
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(jar, future, future)
	res, _ = st.Sync(mods, nil)
	if res.Copied != 1 || read(t, filepath.Join(mods, "mymod.jar")) != "v2" {
		t.Fatalf("оновлення: %+v", res)
	}

	_ = os.Remove(filepath.Join(mods, "mymod.jar"))
	res, _ = st.Sync(mods, nil)
	if res.Restored != 1 || read(t, filepath.Join(mods, "mymod.jar")) != "v2" {
		t.Fatalf("відновлення: %+v", res)
	}

	_ = os.Rename(filepath.Join(mods, "mymod.jar"), filepath.Join(mods, "mymod.jar.disabled"))
	write(t, jar, "v3")
	res, _ = st.Sync(mods, nil)
	if _, err := os.Stat(filepath.Join(mods, "mymod.jar")); err == nil {
		t.Fatal("вимкнений гравцем мод не має вмикатися синхронізацією")
	}
	if read(t, filepath.Join(mods, "mymod.jar.disabled")) != "v3" {
		t.Fatalf("вимкнена копія має оновлюватися: %+v", res)
	}

	ok, err := st.UnlinkByFile("mymod.jar.disabled", mods, false)
	if err != nil || !ok {
		t.Fatalf("відкріплення: %v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(mods, "mymod.jar.disabled")); err == nil {
		t.Fatal("копія мала зникнути після відкріплення")
	}
}

func TestMissingSourceReportedOnce(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "x")
	if _, err := st.Add(KindFile, jar, mods); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Sync(mods, nil); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(jar)

	res, _ := st.Sync(mods, nil)
	if len(res.Missing) != 1 {
		t.Fatalf("очікували 1 повідомлення: %+v", res)
	}
	if read(t, filepath.Join(mods, "a.jar")) != "x" {
		t.Fatal("копію не можна чіпати, коли джерела нема")
	}
	res, _ = st.Sync(mods, nil)
	if len(res.Missing) != 0 {
		t.Fatalf("повторне повідомлення: %+v", res)
	}
	ResetReported()
	res, _ = st.Sync(mods, nil)
	if len(res.Missing) != 1 {
		t.Fatalf("після нового запуску: %+v", res)
	}
}

func TestFolderSourceMirrorAndExclusive(t *testing.T) {
	st, mods, ext := setup(t)
	src := filepath.Join(ext, "mods")
	write(t, filepath.Join(src, "a.jar"), "A")
	write(t, filepath.Join(src, "b.jar.disabled"), "B")
	write(t, filepath.Join(src, "readme.txt"), "ignored")
	write(t, filepath.Join(mods, "own.jar"), "OWN")

	if _, err := st.Add(KindFolder, src, mods); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(ext, "x.jar")
	write(t, other, "x")
	if _, err := st.Add(KindFile, other, mods); err == nil {
		t.Fatal("файл поруч із текою-джерелом має бути відхилений")
	}

	res, _ := st.Sync(mods, nil)
	if res.Restored != 1 || res.Moved != 1 {
		t.Fatalf("перше дзеркалювання: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(mods, "own.jar")); err == nil {
		t.Fatal("сторонній мод мав піти з mods")
	}
	if _, err := os.Stat(filepath.Join(mods, "readme.txt")); err == nil {
		t.Fatal("не-jar копіювати не треба")
	}
	if _, err := os.Stat(filepath.Join(mods, "b.jar.disabled")); err == nil {
		t.Fatal("вимкнені моди теки-джерела не копіюються")
	}
	backups, _ := filepath.Glob(filepath.Join(st.preSourceDir(), "*", "own.jar"))
	if len(backups) != 1 {
		t.Fatalf("сторонній мод має бути збережений: %v", backups)
	}

	_ = os.Remove(filepath.Join(src, "a.jar"))
	res, _ = st.Sync(mods, nil)
	if res.Removed != 1 {
		t.Fatalf("видалення: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(mods, "a.jar")); err == nil {
		t.Fatal("a.jar мав зникнути")
	}

	cfg, _ := st.Load()
	if _, locked := cfg.Locks("anything.jar"); !locked {
		t.Fatal("із текою-джерелом усе заблоковано")
	}
}

func TestAddValidation(t *testing.T) {
	st, mods, ext := setup(t)
	write(t, filepath.Join(mods, "in.jar"), "x")
	if _, err := st.Add(KindFile, filepath.Join(mods, "in.jar"), mods); err == nil {
		t.Fatal("джерело всередині mods має бути відхилене")
	}
	txt := filepath.Join(ext, "a.txt")
	write(t, txt, "x")
	if _, err := st.Add(KindFile, txt, mods); err == nil {
		t.Fatal("не-jar має бути відхилений")
	}
	if _, err := st.Add(KindFolder, mods, mods); err == nil {
		t.Fatal("тека-джерело = власні mods має бути відхилена")
	}
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "x")
	if _, err := st.Add(KindFile, jar, mods); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Add(KindFile, jar, mods); err == nil {
		t.Fatal("дубль має бути відхилений")
	}
	if _, err := st.Add(KindFolder, ext, mods); err == nil {
		t.Fatal("тека при наявних файлових джерелах має бути відхилена")
	}
}

func TestRemoveFileSourceDeletesCopyAndUnlocks(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "x")
	src, _ := st.Add(KindFile, jar, mods)
	_, _ = st.Sync(mods, nil)
	cfg, _ := st.Load()
	if _, locked := cfg.Locks("a.jar"); !locked {
		t.Fatal("має бути заблоковано")
	}
	if err := st.Remove(src.ID, mods); err != nil {
		t.Fatal(err)
	}
	cfg, _ = st.Load()
	if _, locked := cfg.Locks("a.jar"); locked {
		t.Fatal("після відкріплення блокування має зникнути")
	}
	if _, err := os.Stat(filepath.Join(mods, "a.jar")); !os.IsNotExist(err) {
		t.Fatal("відкріплення файлового джерела має видалити копію")
	}
}

func TestMissingFileSourceKeepsCopy(t *testing.T) {
	st, mods, ext := setup(t)
	jar := filepath.Join(ext, "a.jar")
	write(t, jar, "x")
	_, _ = st.Add(KindFile, jar, mods)
	_, _ = st.Sync(mods, nil)
	_ = os.Remove(jar)
	if _, err := st.Sync(mods, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(mods, "a.jar")) != "x" {
		t.Fatal("зникнення файлу-джерела не має видаляти копію")
	}
}

func TestRemoveFolderSourceKeepsFiles(t *testing.T) {
	st, mods, ext := setup(t)
	write(t, filepath.Join(ext, "a.jar"), "x")
	src, err := st.Add(KindFolder, ext, mods)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.Sync(mods, nil)
	if err := st.Remove(src.ID, mods); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(mods, "a.jar")) != "x" {
		t.Fatal("відкріплення теки не повинно видаляти файли")
	}
}

func TestProgressReported(t *testing.T) {
	st, mods, ext := setup(t)
	for _, n := range []string{"a.jar", "b.jar", "c.jar"} {
		write(t, filepath.Join(ext, n), n)
		if _, err := st.Add(KindFile, filepath.Join(ext, n), mods); err != nil {
			t.Fatal(err)
		}
	}
	var last Progress
	calls := 0
	_, _ = st.Sync(mods, func(p Progress) { last = p; calls++ })
	if calls == 0 || last.Total != 3 || last.Percent != 100 {
		t.Fatalf("прогрес: %+v (викликів %d)", last, calls)
	}
}
