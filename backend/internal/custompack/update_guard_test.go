package custompack

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func guardSetup(t *testing.T) (string, string, *Store, Pack) {
	t.Helper()
	dir := t.TempDir()
	store := NewStore(dir)
	p := Pack{ID: "p", Name: "P", MCVersion: "1.20.1", Loader: "forge", Source: "modrinth", SourceVersionID: "v1",
		SourceFiles: []string{"mods/old.jar", "mods/same.jar", "config/a.toml"}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(dir, "p", ".minecraft")
	putFile(t, game, "mods/old.jar", "old")
	putFile(t, game, "mods/same.jar", "same-1")
	putFile(t, game, "config/a.toml", "player")
	return dir, game, store, p
}

func putFile(t *testing.T, root, rel, body string) {
	t.Helper()
	f := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, root, rel, body string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if body == "" {
		if err == nil {
			t.Errorf("%s мало зникнути", rel)
		}
		return
	}
	if err != nil || string(b) != body {
		t.Errorf("%s = %q (%v), очікував %q", rel, b, err, body)
	}
}

func guardArchive(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "n.mrpack")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	files["modrinth.index.json"] = `{"formatVersion":1,"game":"minecraft","name":"P","versionId":"2","files":[],"dependencies":{"minecraft":"1.21","fabric-loader":"0.16.0"}}`
	for n, b := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(b))
	}
	if err := errors.Join(zw.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func runUpdate(t *testing.T, ctx context.Context, dir string, st *Store, p Pack, arc string) (Pack, error) {
	t.Helper()
	d, err := DetectArchive(arc)
	if err != nil {
		t.Fatal(err)
	}
	return UpdatePackFromSource(ctx, st, dir, p, arc, d, "v2", 2, nil, false, nil)
}

func TestUpdateThenManualRollback(t *testing.T) {
	dir, game, st, p := guardSetup(t)
	arc := guardArchive(t, map[string]string{"overrides/mods/new.jar": "new", "overrides/mods/same.jar": "same-2"})
	np, err := runUpdate(t, context.Background(), dir, st, p, arc)
	if err != nil {
		t.Fatal(err)
	}
	if np.SourceVersionID != "v2" || GetRollback(dir, "p") == nil {
		t.Fatalf("оновлення не зафіксовано: %+v", np)
	}
	wantFile(t, game, "mods/old.jar", "")
	wantFile(t, game, "mods/same.jar", "same-2") // той самий розмір, інший вміст
	back, err := RollbackUpdate(st, dir, "p")
	if err != nil {
		t.Fatal(err)
	}
	if back.SourceVersionID != "v1" || back.MCVersion != "1.20.1" || back.Loader != "forge" {
		t.Fatalf("запис збірки не повернуто: %+v", back)
	}
	wantFile(t, game, "mods/old.jar", "old")
	wantFile(t, game, "mods/same.jar", "same-1")
	wantFile(t, game, "mods/new.jar", "")
	if _, err := RollbackUpdate(st, dir, "p"); !errors.Is(err, ErrNoRollback) {
		t.Fatal("другий відкат мав відмовити")
	}
}

func TestFailedUpdateRestoresPack(t *testing.T) {
	dir, game, st, p := guardSetup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	arc := guardArchive(t, map[string]string{"overrides/mods/new.jar": "new"})
	if _, err := runUpdate(t, ctx, dir, st, p, arc); err == nil {
		t.Fatal("скасоване оновлення мало повернути помилку")
	}
	wantFile(t, game, "mods/old.jar", "old")
	wantFile(t, game, "mods/new.jar", "")
	if got, _ := st.Get("p"); got.SourceVersionID != "v1" {
		t.Fatal(got.SourceVersionID)
	}
}

func TestInterruptedUpdateRecoversOnStart(t *testing.T) {
	dir, game, st, p := guardSetup(t)
	if _, err := beginUpdate(filepath.Join(dir, "p"), game, p, append(p.SourceFiles, "mods/new.jar")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(game, "mods", "old.jar")); err != nil {
		t.Fatal(err)
	}
	putFile(t, game, "mods/new.jar", "half")
	putFile(t, game, "config/a.toml", "changed")
	if got := RecoverInterruptedUpdates(st, dir); len(got) != 1 {
		t.Fatal(got)
	}
	wantFile(t, game, "mods/old.jar", "old")
	wantFile(t, game, "mods/new.jar", "")
	wantFile(t, game, "config/a.toml", "player")
}

func TestRollbackKeepsPlayerSettings(t *testing.T) {
	dir, game, st, p := guardSetup(t)
	g, err := beginUpdate(filepath.Join(dir, "p"), game, p, p.SourceFiles)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, game, "config/a.toml", "from pack")
	g.commit()
	putFile(t, game, "config/a.toml", "edited after update")
	if _, err := RollbackUpdate(st, dir, "p"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, game, "config/a.toml", "edited after update")
}
