package sync

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// makeArchiveZips створює реальний .zip архів у .override-archives/ збірки.
func makeArchiveZips(t *testing.T, installDir, archiveKey string, files map[string]string) string {
	t.Helper()
	archivesDir := filepath.Join(installDir, ".override-archives")
	if err := os.MkdirAll(archivesDir, 0755); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(archivesDir, sanitizeName(archiveKey)+".zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func newRunnerForTest(installDir string) *Runner {
	return &Runner{
		InstallDir:   installDir,
		partialPaths: map[string]bool{},
	}
}

// TestExtractOverrideFolderRemovesZip: після розпакування архів видаляється.
func TestExtractOverrideFolderRemovesZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := makeArchiveZips(t, dir, "configs/my-config.zip", map[string]string{
		"options.txt": "width=800",
		"servers.txt": "localhost",
	})

	r := newRunnerForTest(dir)
	err := r.extractOverrideFolder(Task{
		Kind:        KindOverrideFolder,
		DestRelPath: "config",
		ManifestKey: "configs/my-config.zip",
	})
	if err != nil {
		t.Fatalf("розпаковка не мала впасти: %v", err)
	}

	if _, err := os.Stat(zipPath); !os.IsNotExist(err) {
		t.Errorf("zip після розпаковки має бути видалений, але файл досі існує: %s", zipPath)
	}

	for _, f := range []string{"options.txt", "servers.txt"} {
		if _, err := os.Stat(filepath.Join(dir, "config", f)); err != nil {
			t.Errorf("розпакований файл %s відсутній: %v", f, err)
		}
	}
}

// TestExtractOverrideFolderKeepsZipOnError — помилка розпаковки (битий zip) лишає файл на диску.
func TestExtractOverrideFolderKeepsZipOnError(t *testing.T) {
	dir := t.TempDir()
	archivesDir := filepath.Join(dir, ".override-archives")
	if err := os.MkdirAll(archivesDir, 0755); err != nil {
		t.Fatal(err)
	}
	badZip := filepath.Join(archivesDir, "broken.zip")
	if err := os.WriteFile(badZip, []byte("this is definitely not a zip file"), 0644); err != nil {
		t.Fatal(err)
	}

	r := newRunnerForTest(dir)
	err := r.extractOverrideFolder(Task{
		Kind:        KindOverrideFolder,
		DestRelPath: "config",
		ManifestKey: "broken",
	})
	if err == nil {
		t.Fatal("битий zip має дати помилку розпаковки")
	}

	if _, statErr := os.Stat(badZip); os.IsNotExist(statErr) {
		t.Errorf("битий zip має ЛИШИТИСЬ при помилці розпаковки (для resume), але видалений: %s", badZip)
	}
}

// applyArchive розпаковує архів і записує його файли в стан збірки.
func applyArchive(t *testing.T, r *Runner, key string) {
	t.Helper()
	if err := r.extractOverrideFolder(Task{Kind: KindOverrideFolder, DestRelPath: "config", ManifestKey: key, IsArchive: true}); err != nil {
		t.Fatal(err)
	}
	if r.State == nil {
		r.State = &InstallState{Files: map[string]FileRecord{}}
	}
	r.State.Files[key] = FileRecord{Path: key, LocalPath: "config", Entries: r.appliedEntries[key]}
}

func readCfg(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "config", filepath.FromSlash(name)))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

// TestExtractOverrideFolderMergeKeepsPlayerConfigs: оновлення не скидає конфіги гравця.
func TestExtractOverrideFolderMergeKeepsPlayerConfigs(t *testing.T) {
	dir := t.TempDir()
	r := newRunnerForTest(dir)

	makeArchiveZips(t, dir, "cfg", map[string]string{
		"balance.toml": "damage=1",
		"client.toml":  "fov=70",
		"old.toml":     "legacy",
		"edited.toml":  "a=1",
	})
	applyArchive(t, r, "cfg")

	os.WriteFile(filepath.Join(dir, "config", "client.toml"), []byte("fov=110"), 0644)
	os.WriteFile(filepath.Join(dir, "config", "edited.toml"), []byte("a=2"), 0644)
	os.MkdirAll(filepath.Join(dir, "config", "jei"), 0755)
	os.WriteFile(filepath.Join(dir, "config", "jei", "bookmarks.ini"), []byte("mine"), 0644)

	makeArchiveZips(t, dir, "cfg", map[string]string{
		"balance.toml": "damage=2",
		"client.toml":  "fov=70",
	})
	applyArchive(t, r, "cfg")

	want := map[string]string{
		"balance.toml":      "damage=2",
		"client.toml":       "fov=110",
		"jei/bookmarks.ini": "mine",
		"old.toml":          "<missing>",
		"edited.toml":       "a=2",
	}
	for name, w := range want {
		if got := readCfg(t, dir, name); got != w {
			t.Errorf("%s = %q, очікувалось %q", name, got, w)
		}
	}
}

// TestExtractOverrideFolderLegacyStateKeepsForeignFiles — стан без списку Entries: чужі файли лишаються.
func TestExtractOverrideFolderLegacyStateKeepsForeignFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "config"), 0755)
	os.WriteFile(filepath.Join(dir, "config", "other-mod.toml"), []byte("x=5"), 0644)
	os.WriteFile(filepath.Join(dir, "config", "pack.toml"), []byte("v=1"), 0644)

	r := newRunnerForTest(dir)
	r.State = &InstallState{Files: map[string]FileRecord{"cfg": {Path: "cfg"}}}
	makeArchiveZips(t, dir, "cfg", map[string]string{"pack.toml": "v=2"})
	applyArchive(t, r, "cfg")

	if got := readCfg(t, dir, "other-mod.toml"); got != "x=5" {
		t.Errorf("чужий конфіг змінено/видалено: %q", got)
	}
	if got := readCfg(t, dir, "pack.toml"); got != "v=2" {
		t.Errorf("файл збірки не оновлено: %q", got)
	}
}

func TestExtractOverrideFolderResumeSameContent(t *testing.T) {
	dir := t.TempDir()
	zipPath := makeArchiveZips(t, dir, "cfg", map[string]string{"options.txt": "hello"})
	r := newRunnerForTest(dir)
	applyArchive(t, r, "cfg")

	makeArchiveZips(t, dir, "cfg", map[string]string{"options.txt": "hello"})
	if err := r.extractOverrideFolder(Task{Kind: KindOverrideFolder, DestRelPath: "config", ManifestKey: "cfg"}); err != nil {
		t.Fatal(err)
	}
	if got := readCfg(t, dir, "options.txt"); got != "hello" {
		t.Errorf("вміст змінився: %q", got)
	}
	if _, err := os.Stat(zipPath); !os.IsNotExist(err) {
		t.Errorf("архів мав бути прибраний")
	}
}

// Ресурспак переїхав з архіву теки в окремий список: оновлення архіву не має його стерти.
func TestExtractKeepsFilesListedSeparately(t *testing.T) {
	dir := t.TempDir()
	r := newRunnerForTest(dir)
	r.State = &InstallState{Files: map[string]FileRecord{}}
	task := Task{Kind: KindOverrideFolder, DestRelPath: "resourcepacks", ManifestKey: "rp.zip"}
	makeArchiveZips(t, dir, "rp.zip", map[string]string{"a.zip": "a", "old.zip": "old", "own.zip": "own"})
	if err := r.extractOverrideFolder(task); err != nil {
		t.Fatal(err)
	}
	r.State.Files["rp.zip"] = FileRecord{Path: "rp.zip", LocalPath: "resourcepacks", Entries: r.appliedEntries["rp.zip"]}
	r.listed = (&PackManifest{HashMods: []HashMod{{FileName: "a.zip", DestPath: "resourcepacks/a.zip"}}}).ListedPaths()
	makeArchiveZips(t, dir, "rp.zip", map[string]string{"own.zip": "own"})
	if err := r.extractOverrideFolder(task); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"a.zip": true, "own.zip": true, "old.zip": false} {
		if _, err := os.Stat(filepath.Join(dir, "resourcepacks", name)); (err == nil) != want {
			t.Errorf("%s: очікував наявність %v", name, want)
		}
	}
}
