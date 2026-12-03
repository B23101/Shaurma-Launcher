package servers

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wiMakeZip(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(dir, "src.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func wiWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestImportWorldZipNestedRoot(t *testing.T) {
	srv, tmp := t.TempDir(), t.TempDir()
	zp := wiMakeZip(t, tmp, map[string]string{
		"Archive/My World/level.dat":          "L",
		"Archive/My World/region/r.0.0.mca":   "R",
		"Archive/My World/session.lock":       "lock",
		"Archive/My World/DIM-1/region/x.mca": "N",
		"__MACOSX/Archive/._level.dat":        "junk",
		"Archive/readme.txt":                  "outside the world",
	})
	pv, err := PreviewWorldImport(srv, zp)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Kind != "zip" || pv.Name != "My World" || pv.Files != 3 || pv.LevelPath != "Archive/My World" {
		t.Fatalf("preview: %+v", pv)
	}
	var last int
	w, err := ImportWorld(srv, zp, pv.Name, func(done, total int) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if last != 3 || w.Name != "My World" {
		t.Fatalf("progress=%d world=%+v", last, w)
	}
	for _, rel := range []string{"level.dat", "region/r.0.0.mca", "DIM-1/region/x.mca"} {
		if _, err := os.Stat(filepath.Join(srv, "My World", filepath.FromSlash(rel))); err != nil {
			t.Errorf("немає %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"session.lock", "readme.txt"} {
		if _, err := os.Stat(filepath.Join(srv, "My World", rel)); err == nil {
			t.Errorf("%s не мав потрапити у світ", rel)
		}
	}
	entries, _ := os.ReadDir(srv)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".shaurma-import-") {
			t.Errorf("лишилась тимчасова тека %s", e.Name())
		}
	}
}

func TestImportWorldFolder(t *testing.T) {
	srv, src := t.TempDir(), t.TempDir()
	wiWrite(t, filepath.Join(src, "saves", "Survival", "level.dat"), "L")
	wiWrite(t, filepath.Join(src, "saves", "Survival", "region", "r.mca"), "R")
	wiWrite(t, filepath.Join(src, "saves", "Survival", "session.lock"), "x")

	pv, err := PreviewWorldImport(srv, src)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Kind != "folder" || pv.Name != "Survival" || pv.Files != 2 {
		t.Fatalf("preview: %+v", pv)
	}
	if _, err := ImportWorld(srv, src, "Survival", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(srv, "Survival", "region", "r.mca")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(srv, "Survival", "session.lock")); err == nil {
		t.Fatal("session.lock не мав копіюватись")
	}
	if _, err := ImportWorld(srv, src, "Survival", nil); err == nil {
		t.Fatal("очікував помилку: світ уже існує")
	}
}

func TestImportWorldRejects(t *testing.T) {
	srv, tmp := t.TempDir(), t.TempDir()

	noLevel := wiMakeZip(t, tmp, map[string]string{"world/region/r.mca": "R"})
	if _, err := PreviewWorldImport(srv, noLevel); err == nil || !strings.Contains(err.Error(), "level.dat") {
		t.Fatalf("zip без level.dat: %v", err)
	}

	two := wiMakeZip(t, t.TempDir(), map[string]string{"a/level.dat": "1", "b/level.dat": "2"})
	if _, err := PreviewWorldImport(srv, two); err == nil || !strings.Contains(err.Error(), "кілька світів") {
		t.Fatalf("два світи: %v", err)
	}

	slip := wiMakeZip(t, t.TempDir(), map[string]string{"world/level.dat": "L", "world/../../evil.txt": "x"})
	if _, err := ImportWorld(srv, slip, "world", nil); err == nil {
		t.Fatal("zip-slip мав бути відхилений")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(srv), "evil.txt")); err == nil {
		t.Fatal("файл записано за межі теки сервера")
	}
	if _, err := os.Stat(filepath.Join(srv, "world")); err == nil {
		t.Fatal("напівімпортований світ лишився")
	}

	good := wiMakeZip(t, t.TempDir(), map[string]string{"level.dat": "L"})
	for _, bad := range []string{"", "../x", "a/b", "a\\b", "Мій світ", " "} {
		if _, err := ImportWorld(srv, good, bad, nil); err == nil {
			t.Errorf("назва %q мала бути відхилена", bad)
		}
	}
}

func TestWorldNames(t *testing.T) {
	srv := t.TempDir()
	if err := os.Mkdir(filepath.Join(srv, "world"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := uniqueWorldName(srv, "world"); got != "world-2" {
		t.Errorf("unique: %q", got)
	}
	if got := sanitizeWorldName("Мій світ"); got != "" {
		t.Errorf("кирилиця: %q", got)
	}
	if got := sanitizeWorldName("CON"); got != "CON-world" {
		t.Errorf("reserved: %q", got)
	}
	if got := sanitizeWorldName("mods"); got != "mods-world" {
		t.Errorf("reserved dir: %q", got)
	}
	if got := sanitizeWorldName(" my:world? "); got != "my_world_" {
		t.Errorf("chars: %q", got)
	}
}

func TestListWorldsActiveAndBackupIsolation(t *testing.T) {
	srv := t.TempDir()
	wiWrite(t, filepath.Join(srv, "world", "level.dat"), "L")
	wiWrite(t, filepath.Join(srv, "world-2", "level.dat"), "L")
	wiWrite(t, filepath.Join(srv, "server.properties"), "level-name=world-2\n")

	var active string
	for _, w := range ListWorlds(srv) {
		if w.Active {
			if active != "" {
				t.Fatal("два активних світи")
			}
			active = w.Name
		}
	}
	if active != "world-2" {
		t.Fatalf("активний = %q", active)
	}

	bdir := filepath.Join(srv, ".shaurma", "backups")
	for _, n := range []string{
		"world-20260101-000000.zip", "world-2-20260101-000000.zip",
		"world-2-pre-restore-20260102-000000.zip", "world-20260103-000000-1.zip",
	} {
		wiWrite(t, filepath.Join(bdir, n), "z")
	}
	if got := ListBackups(srv, "world", ""); len(got) != 2 {
		t.Errorf("world: %d бекапів, очікував 2", len(got))
	}
	if got := ListBackups(srv, "world-2", ""); len(got) != 2 {
		t.Errorf("world-2: %d бекапів, очікував 2", len(got))
	}
}
