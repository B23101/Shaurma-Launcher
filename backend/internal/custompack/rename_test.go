package custompack

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRenameFileBackendNoPhantom: після перейменування збірка є лише під новим ID.
func TestRenameFileBackendNoPhantom(t *testing.T) {
	configDir := t.TempDir()
	instancesDir := filepath.Join(configDir, "installations")
	s := NewStore(instancesDir)

	oldID := "mafia_dev"
	newID := "mafia_dev2"
	if err := os.MkdirAll(filepath.Join(instancesDir, oldID), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := s.Save(Pack{ID: oldID, Name: "Mafia Dev"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := s.Rename(instancesDir, oldID, newID); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if _, ok := s.Get(oldID); ok {
		t.Errorf("фантомна збірка зі старим ID %q лишилась у сховищі після перейменування", oldID)
	}
	if _, ok := s.Get(newID); !ok {
		t.Errorf("збірка з новим ID %q не знайдена після перейменування", newID)
	}
}

// TestRenameSQLiteNoPhantom: після перейменування не лишається запису зі старим ID.
func TestRenameSQLiteNoPhantom(t *testing.T) {
	configDir := t.TempDir()
	instancesDir := filepath.Join(configDir, "installations")
	s := NewStore(instancesDir)

	oldID := "mafia_dev"
	newID := "mafia_dev2"
	if err := os.MkdirAll(filepath.Join(instancesDir, oldID), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := s.Save(Pack{ID: oldID, Name: "Mafia Dev"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := s.Rename(instancesDir, oldID, newID); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if _, ok := s.Get(oldID); ok {
		t.Errorf("збірка зі старим ID %q лишилась у сховищі після перейменування", oldID)
	}
	if _, ok := s.Get(newID); !ok {
		t.Errorf("збірка з новим ID %q не знайдена після перейменування", newID)
	}

	list := s.List()
	if len(list) != 1 {
		t.Errorf("очікували рівно 1 запис, отримали %d", len(list))
	}
}

func TestRenameRemapsIconAndBackgroundPaths(t *testing.T) {
	configDir := t.TempDir()
	instancesDir := filepath.Join(configDir, "installations")
	s := NewStore(instancesDir)

	oldID := "mafia_dev"
	newID := "mafia_dev2"
	oldDir := filepath.Join(instancesDir, oldID)
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	iconPath := filepath.Join(oldDir, "icon.png")
	bgPath := filepath.Join(oldDir, "background.png")
	if err := os.WriteFile(iconPath, []byte("fake-icon"), 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}
	if err := os.WriteFile(bgPath, []byte("fake-bg"), 0o644); err != nil {
		t.Fatalf("write bg: %v", err)
	}

	if err := s.Save(Pack{
		ID:             oldID,
		Name:           "Mafia Dev",
		IconPath:       iconPath,
		BackgroundPath: bgPath,
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Rename(instancesDir, oldID, newID)
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}

	wantIcon := filepath.Join(instancesDir, newID, "icon.png")
	wantBg := filepath.Join(instancesDir, newID, "background.png")
	if got.IconPath != wantIcon {
		t.Errorf("IconPath = %q, want %q", got.IconPath, wantIcon)
	}
	if got.BackgroundPath != wantBg {
		t.Errorf("BackgroundPath = %q, want %q", got.BackgroundPath, wantBg)
	}
	if _, err := os.Stat(got.IconPath); err != nil {
		t.Errorf("іконка не знайдена за новим шляхом %q: %v", got.IconPath, err)
	}
	if _, err := os.Stat(got.BackgroundPath); err != nil {
		t.Errorf("фон не знайдений за новим шляхом %q: %v", got.BackgroundPath, err)
	}

	reloaded, ok := s.Get(newID)
	if !ok {
		t.Fatalf("збірка з новим ID не знайдена після Rename")
	}
	if reloaded.IconPath != wantIcon {
		t.Errorf("після перезчитування IconPath = %q, want %q", reloaded.IconPath, wantIcon)
	}
	if reloaded.BackgroundPath != wantBg {
		t.Errorf("після перезчитування BackgroundPath = %q, want %q", reloaded.BackgroundPath, wantBg)
	}
}
