package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/model"
	"time"
)

func (a *App) updateOneModBackup(packID string, m model.ModEntry) error {
	backupsDir := a.modsBackupsDir(packID)
	stamp := time.Now().Format("20060102-150405")
	if err := os.MkdirAll(filepath.Join(backupsDir, stamp), 0755); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(a.instanceModsDir(packID), m.FileName))
	if err != nil {
		return fmt.Errorf("не вдалось прочитати файл мода: %v", err)
	}
	bak := filepath.Join(stamp, m.FileName)
	if err := os.WriteFile(filepath.Join(backupsDir, bak), data, 0644); err != nil {
		return err
	}
	a.appendBackupEntry(packID, m, bak)
	return nil
}

func (a *App) backupsManifestPath(packID string) string {
	return filepath.Join(a.modsBackupsDir(packID), "manifest.json")
}

func (a *App) readBackups(packID string) []model.ModBackupEntry {
	data, err := os.ReadFile(a.backupsManifestPath(packID))
	if err != nil {
		return nil
	}
	var list []model.ModBackupEntry
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// modSourceURL будує посилання на сторінку мода за відомим джерелом і слагом/id.
func modSourceURL(m model.ModEntry) string {
	slug := m.ProjectSlug
	if slug == "" {
		slug = m.ProjectID
	}
	if slug == "" {
		return ""
	}
	switch m.Source {
	case "modrinth":
		return "https://modrinth.com/mod/" + slug
	case "curseforge":
		return "https://www.curseforge.com/minecraft/mc-mods/" + slug
	}
	return ""
}

func (a *App) appendBackupEntry(packID string, m model.ModEntry, bak string) {
	list := a.readBackups(packID)
	list = append(list, model.ModBackupEntry{
		ID: fmt.Sprintf("bak-%d", time.Now().UnixNano()), ModID: m.ID, Name: m.Name,
		Version: m.Version, FileName: m.FileName, BackupFile: bak, Date: time.Now().Format(time.RFC3339),
		SourceURL: modSourceURL(m),
	})
	_ = atomicfile.WriteJSONAtomic(a.backupsManifestPath(packID), list)
}

func (a *App) ListModBackups(packID string) []model.ModBackupEntry {
	return a.readBackups(packID)
}

// RestoreModBackup повертає стару версію мода.
func (a *App) RestoreModBackup(packID string, entry model.ModBackupEntry) error {
	if err := a.modsBusyErr(packID); err != nil {
		return err
	}
	if err := a.modsLockedErr(packID, ""); err != nil {
		return err
	}
	backupsDir := a.modsBackupsDir(packID)
	modsDir := a.instanceModsDir(packID)

	data, err := os.ReadFile(filepath.Join(backupsDir, entry.BackupFile))
	if err != nil {
		return fmt.Errorf("резервну копію не знайдено: %v", err)
	}
	if err := a.serverRunningErr(packID); err != nil {
		return err
	}
	// Спершу стара версія лягає на місце, і лише потім зникає нова.
	if err := atomicfile.WriteFile(filepath.Join(modsDir, entry.FileName), data, 0644); err != nil {
		return err
	}
	a.removeReplaced(modsDir, entry.FileName, nil)

	a.deleteBackupEntry(packID, entry.ID)

	a.invalidateModUpdateCache(packID, entry.FileName)
	return nil
}

// deleteBackupEntry видаляє один запис резервної копії з manifest.json за ID.
func (a *App) deleteBackupEntry(packID, entryID string) {
	list := a.readBackups(packID)
	filtered := list[:0]
	for _, e := range list {
		if e.ID != entryID {
			filtered = append(filtered, e)
		}
	}
	if len(filtered) == len(list) {
		return
	}
	_ = atomicfile.WriteJSONAtomic(a.backupsManifestPath(packID), filtered)
}
