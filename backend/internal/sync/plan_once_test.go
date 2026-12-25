package sync

import (
	"os"
	"path/filepath"
	"testing"
)

// Правила теки на прикладі одного ресурспака: що станеться, коли гравець його видалив і коли вийшла нова версія.
func TestLooseFileRules(t *testing.T) {
	const old, fresh = "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z"
	tasks := func(keep, at string, has, exists bool) int {
		state := &InstallState{Files: map[string]FileRecord{}}
		if has {
			state.Files["a.zip"] = FileRecord{UpdatedAt: old}
		}
		m := &PackManifest{HashMods: []HashMod{{FileName: "a.zip", DestPath: "resourcepacks/a.zip", SHA1: "x", UpdatedAt: at, Keep: keep}}}
		return len(buildPlanWithMods(m, state, func(string) bool { return exists }, func(string, string) bool { return false }, nil).HashModTasks)
	}
	for _, c := range []struct {
		name, keep, at string
		has, exists    bool
		want           int
	}{
		{"нова збірка", "", old, false, false, 1}, {"видалив", "", old, true, false, 1}, {"нова версія", "", fresh, true, true, 1},
		{"нова збірка", KeepMissing, old, false, false, 1}, {"видалив", KeepMissing, old, true, false, 1}, {"нова версія", KeepMissing, fresh, true, true, 0},
		{"нова збірка", KeepFirst, old, false, false, 1}, {"видалив", KeepFirst, old, true, false, 0}, {"нова версія", KeepFirst, fresh, true, true, 0},
	} {
		if got := tasks(c.keep, c.at, c.has, c.exists); got != c.want {
			t.Errorf("%q, %s: %d", c.keep, c.name, got)
		}
	}
}

func TestFolderRules(t *testing.T) {
	tasks := func(first, exists, installed bool, sha string) int {
		m := &PackManifest{OnMissingFolders: []OnMissingFolder{{LocalPath: "config", Path: "c.zip", SHA256: "new", First: first}}}
		st := &InstallState{Files: map[string]FileRecord{}, InstalledOnMissing: map[string]bool{"config": installed}}
		if sha != "" {
			st.Files["c.zip"] = FileRecord{LocalPath: "config", SHA: sha}
		}
		return len(BuildPlan(m, st, func(string) bool { return exists }, func(string, string) bool { return false }).OnMissingTasks)
	}
	if tasks(false, true, true, "new") != 0 || tasks(false, true, true, "old") != 1 || tasks(false, false, true, "new") != 1 {
		t.Error("«чого немає»: нові файли мають доходити, та сама версія — ні, зникла тека — повертатись")
	}
	if tasks(true, false, false, "") != 1 || tasks(true, true, false, "") != 0 || tasks(true, false, true, "old") != 0 {
		t.Error("«перший раз»: ставиться рівно один раз")
	}
}

// Нова версія теки «чого немає» додає файли, не чіпаючи змінених гравцем.
func TestExtractOnlyMissing(t *testing.T) {
	dir := t.TempDir()
	r := newRunnerForTest(dir)
	r.State = &InstallState{Files: map[string]FileRecord{}}
	_ = os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "config", "a.toml"), []byte("гравця"), 0o644)
	makeArchiveZips(t, dir, "c.zip", map[string]string{"a.toml": "збірки", "b.toml": "нове"})
	if err := r.extractOverrideFolder(Task{Kind: KindOverrideFolder, DestRelPath: "config", ManifestKey: "c.zip", OnlyMissing: true}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.toml": "гравця", "b.toml": "нове"} {
		if got, _ := os.ReadFile(filepath.Join(dir, "config", name)); string(got) != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
