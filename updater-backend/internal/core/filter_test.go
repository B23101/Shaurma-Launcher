package core

import (
	"os"
	"path/filepath"
	"testing"

	"shrm-updater-backend/internal/manifest"
)

// TestIsLockedComponent — файли поточного процесу.
func TestIsLockedComponent(t *testing.T) {
	if !manifest.IsLockedComponent("updater.dll") {
		t.Fatal("updater.dll (завантажена зараз DLL) має бути locked-компонентом -> .new")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if !manifest.IsLockedComponent(filepath.Base(exe)) {
		t.Fatalf("виконуваний зараз exe (%s) має бути locked-компонентом -> .new", filepath.Base(exe))
	}
	if manifest.IsLockedComponent("backend.dll") {
		t.Fatal("backend.dll під час фази оновлення НЕ завантажена — має оновлюватись на місці")
	}
	if manifest.IsLockedComponent("frontend.zip") {
		t.Fatal("frontend.zip має оновлюватись на місці")
	}
}

func TestMissingRequiredComponentsSkipsShell(t *testing.T) {
	dir := t.TempDir()
	remote := &manifest.Manifest{Components: []manifest.Component{
		{Path: "ShaurmLauncher.exe"},
		{Path: "ShaurmLauncherBase.exe"},
		{Path: "backend.dll"},
		{Path: "frontend.zip", Kind: "archive", ExtractTo: "frontend"},
	}}
	for _, c := range remote.Components {
		if c.Kind == "archive" {
			dir := filepath.Join(dir, c.ExtractTo)
			os.MkdirAll(dir, 0o755)
			os.WriteFile(filepath.Join(dir, "index.html"), []byte("x"), 0o644)
			continue
		}
		os.WriteFile(filepath.Join(dir, c.Path), []byte("x"), 0o644)
	}
	missing := missingRequiredComponents(dir, remote)
	if len(missing) != 0 {
		t.Fatalf("відсутні shell-компоненти не мають потрапляти у відновлення, отримано: %v", missing)
	}

	os.Remove(filepath.Join(dir, "backend.dll"))
	missing = missingRequiredComponents(dir, remote)
	if len(missing) != 1 || missing[0].Path != "backend.dll" {
		t.Fatalf("брак backend.dll має дати рівно його у відновленні, отримано: %v", missing)
	}
}

func TestDiffIncludesShell(t *testing.T) {
	local := &manifest.Manifest{Version: "1.0.0", Components: []manifest.Component{
		{Path: "ShaurmLauncher.exe", SHA256: "aaaa", Size: 1},
		{Path: "backend.dll", SHA256: "bbbb", Size: 1},
	}}
	remote := &manifest.Manifest{Version: "1.0.1", Components: []manifest.Component{
		{Path: "ShaurmLauncher.exe", SHA256: "cccc", Size: 2},
		{Path: "backend.dll", SHA256: "bbbb", Size: 1},
	}}
	diff := manifest.Diff(local, remote)
	found := false
	for _, c := range diff {
		if c.Path == "ShaurmLauncher.exe" {
			found = true
		}
	}
	if !found {
		t.Fatalf("змінений shell.exe має бути в Diff (self-update через .new): %v", diff)
	}
	if len(diff) != 1 {
		t.Fatalf("незмінений backend.dll не має качатись заново: %v", diff)
	}
}
