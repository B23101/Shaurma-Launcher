package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsLegacyOnlineVersion(t *testing.T) {
	legacy := []string{"1.7.2", "1.7.5", "1.6.4", "1.5.2", "1.0", "b1.7.3", "a1.2.6", "c0.30_01c", "13w47e", "14w10c", "inf-20100618"}
	modern := []string{"1.7.6", "1.7.10", "1.8.9", "1.12.2", "1.20.1", "14w11a", "24w14a", ""}
	for _, v := range legacy {
		if !IsLegacyOnlineVersion(v) {
			t.Errorf("%s має бути старою", v)
		}
	}
	for _, v := range modern {
		if IsLegacyOnlineVersion(v) {
			t.Errorf("%s не має бути старою", v)
		}
	}
}

func writeAsset(t *testing.T, mcBase, hash, content string) {
	t.Helper()
	p := filepath.Join(mcBase, "assets", "objects", hash[:2], hash)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(content), 0o644)
}

func TestPrepareLegacyAssets(t *testing.T) {
	mcBase, gameDir := t.TempDir(), t.TempDir()
	writeAsset(t, mcBase, "aa11", "ogg")
	os.MkdirAll(filepath.Join(mcBase, "assets", "indexes"), 0o755)
	os.WriteFile(filepath.Join(mcBase, "assets", "indexes", "legacy.json"),
		[]byte(`{"virtual":true,"objects":{"sound/step/grass1.ogg":{"hash":"aa11","size":3},"../evil":{"hash":"aa11","size":3}}}`), 0o644)
	os.WriteFile(filepath.Join(mcBase, "assets", "indexes", "pre-1.6.json"),
		[]byte(`{"map_to_resources":true,"objects":{"sound3/step/grass1.ogg":{"hash":"aa11","size":3}}}`), 0o644)
	os.WriteFile(filepath.Join(mcBase, "assets", "indexes", "17.json"), []byte(`{"objects":{}}`), 0o644)

	dir, err := prepareLegacyAssets(mcBase, "legacy", gameDir)
	if err != nil || dir != filepath.Join(mcBase, "assets", "virtual", "legacy") {
		t.Fatalf("virtual: %q %v", dir, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sound", "step", "grass1.ogg")); string(b) != "ogg" {
		t.Fatal("virtual-асет не розкладено")
	}
	if _, err := os.Stat(filepath.Join(mcBase, "assets", "virtual", "evil")); err == nil {
		t.Fatal("шлях з .. вийшов за межі теки")
	}

	dir, err = prepareLegacyAssets(mcBase, "pre-1.6", gameDir)
	if err != nil || dir != filepath.Join(gameDir, "resources") {
		t.Fatalf("map_to_resources: %q %v", dir, err)
	}
	if b, _ := os.ReadFile(filepath.Join(gameDir, "resources", "sound3", "step", "grass1.ogg")); string(b) != "ogg" {
		t.Fatal("resources не розкладено")
	}

	if dir, _ := prepareLegacyAssets(mcBase, "17", gameDir); dir != "" {
		t.Fatalf("сучасний індекс: %q", dir)
	}
}
