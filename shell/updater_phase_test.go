package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestManifestHashChangesOnUpdate — перевірка детектора «оновлення реально встановилось».
func TestManifestHashChangesOnUpdate(t *testing.T) {
	dir := t.TempDir()

	if h := manifestHashOf(dir); h != "" {
		t.Fatalf("очікували порожній хеш без файлу, отримали %q", h)
	}

	old := []byte(`{"version":"2.0.0","components":[]}`)
	if err := os.WriteFile(filepath.Join(dir, "launcher-version.json"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	before := manifestHashOf(dir)
	if before == "" {
		t.Fatal("хеш наявного маніфесту не має бути порожнім")
	}

	next := []byte(`{"version":"2.1.0","components":[{"path":"backend.dll","sha256":"abc"}]}`)
	if err := os.WriteFile(filepath.Join(dir, "launcher-version.json"), next, 0o644); err != nil {
		t.Fatal(err)
	}
	after := manifestHashOf(dir)

	if after == before {
		t.Fatal("хеш маніфесту має змінитись після оновлення версії")
	}

	again := manifestHashOf(dir)
	if again != after {
		t.Fatal("хеш одного й того ж файлу має бути стабільним")
	}
}

func TestManifestHashNoFalsePositiveOnSameContent(t *testing.T) {
	dir := t.TempDir()
	content := []byte(`{"version":"2.0.0","components":[]}`)
	if err := os.WriteFile(filepath.Join(dir, "launcher-version.json"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	h1 := manifestHashOf(dir)
	h2 := manifestHashOf(dir)
	if h1 != h2 {
		t.Fatalf("незмінений маніфест має давати той самий хеш: %q != %q", h1, h2)
	}
}
