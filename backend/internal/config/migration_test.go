package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMigrateLegacyLocationConfig перевіряє міграцію launcher-location.json зі старого шляху %LOCALAPPDATA%\ShaurmLauncher.
func TestMigrateLegacyLocationConfig(t *testing.T) {
	dir := t.TempDir()
	installDir := filepath.Join(dir, "install")
	legacyDir := filepath.Join(dir, "legacy-config")

	legacyPath := filepath.Join(legacyDir, "ShaurmLauncher", "launcher-location.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0755); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	const legacyJSON = `{"baseDir":"C:\\Games\\Data","installations":"D:\\Mine","java":"E:\\Java"}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	t.Setenv("LOCALAPPDATA", legacyDir)
	t.Setenv("APPDATA", filepath.Join(dir, "_roaming"))

	m := NewManager(installDir)
	if got := m.InstancesDir(); got != filepath.Join(`C:\Games\Data`, "installations") {
		t.Errorf("InstancesDir = %q, want C:\\Games\\Data\\installations (завжди всередині baseDir)", got)
	}
	if got := m.JavaDir(); got != filepath.Join(`C:\Games\Data`, "java") {
		t.Errorf("JavaDir = %q, want C:\\Games\\Data\\java", got)
	}

	newPath := filepath.Join(installDir, "launcher-location.json")
	data, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatalf("launcher-location.json не перенесений у installDir: %v", err)
	}
	if string(data) != legacyJSON {
		t.Errorf("вміст перенесеного файлу відрізняється: %s", string(data))
	}
}

func TestNoMigrateWhenLocalExists(t *testing.T) {
	dir := t.TempDir()
	installDir := filepath.Join(dir, "install")
	legacyDir := filepath.Join(dir, "legacy-config")

	if err := os.MkdirAll(installDir, 0755); err != nil {
		t.Fatalf("mkdir install: %v", err)
	}
	const localJSON = `{"baseDir":"C:\\New\\Place"}`
	if err := os.WriteFile(filepath.Join(installDir, "launcher-location.json"), []byte(localJSON), 0644); err != nil {
		t.Fatalf("write local: %v", err)
	}

	legacyPath := filepath.Join(legacyDir, "ShaurmLauncher", "launcher-location.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0755); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"baseDir":"C:\\Old"}`), 0644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	t.Setenv("LOCALAPPDATA", legacyDir)
	t.Setenv("APPDATA", filepath.Join(dir, "_roaming"))

	m := NewManager(installDir)
	if got := m.Dir(); got != `C:\New\Place` {
		t.Errorf("Dir = %q, want C:\\New\\Place (локальний файл має пріоритет)", got)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Errorf("legacy файл зник: %v", err)
	}
}

func TestSetupCompleteForcesDerivedPaths(t *testing.T) {
	dir := t.TempDir()

	m := NewManager(dir)
	if err := m.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer func() { _ = m.st.Close() }()

	gamesDir := filepath.Join(dir, "Games")
	if err := m.SetAppDir(filepath.Join(gamesDir, ".shaurm")); err != nil {
		t.Fatalf("SetAppDir: %v", err)
	}

	bad := m.GetSettings()
	bad.InstanceDir = filepath.Join(gamesDir, "installations")
	bad.JavaPath = filepath.Join(gamesDir, "java")
	if err := m.SetupComplete(bad); err != nil {
		t.Fatalf("SetupComplete: %v", err)
	}

	got := m.GetSettings()
	wantInst := filepath.Join(gamesDir, ".shaurm", "installations")
	if got.InstanceDir != wantInst {
		t.Errorf("InstanceDir = %q, want %q (бекенд має підставити дериватив .shaurm)", got.InstanceDir, wantInst)
	}
	wantJava := filepath.Join(gamesDir, ".shaurm", "java")
	if got.JavaPath != wantJava {
		t.Errorf("JavaPath = %q, want %q (бекенд має підставити дериватив .shaurm)", got.JavaPath, wantJava)
	}
}
