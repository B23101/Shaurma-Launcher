package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type PackFileEntry = FileEntry
type PackDirListing = DirListing
type PackFileContent = FileContent

// packGameDir повертає абсолютний шлях до .minecraft теки кастомної збірки.
func (a *App) packGameDir(packID string) (string, error) {
	cp, ok := a.customPacks.Get(packID)
	if !ok {
		return "", fmt.Errorf("кастомну збірку не знайдено: %s", packID)
	}
	return filepath.Join(a.cfg.GetSettings().InstanceDir, cp.ID, ".minecraft"), nil
}

// ListPackFiles повертає вміст теки .minecraft збірки (теки перші, потім файли за алфавітом).
func (a *App) ListPackFiles(packID, relPath string) (PackDirListing, error) {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return PackDirListing{}, err
	}
	listing, err := listDir(gameDir, relPath, packID)
	if err != nil {
		return PackDirListing{}, err
	}
	return listing, nil
}

// ReadPackTextFile читає файл збірки.
func (a *App) ReadPackTextFile(packID, relPath string) (PackFileContent, error) {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return PackFileContent{}, err
	}
	return readTextFile(gameDir, relPath)
}

// WritePackTextFile зберігає відредагований текстовий файл збірки (атомарно: тимчасовий файл + перейменування).
func (a *App) WritePackTextFile(packID, relPath, content string) error {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	return writeTextFile(gameDir, relPath, content)
}

// RenamePackEntry перейменовує файл/теку збірки.
func (a *App) RenamePackEntry(packID, relPath, newName string) error {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	return renameEntry(gameDir, relPath, newName)
}

// CreatePackFolder створює теку в збірці.
func (a *App) CreatePackFolder(packID, relPath, name string) error {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	return createFolder(gameDir, relPath, name)
}

// CreatePackFile створює порожній файл у вказаній теці збірки (кнопка «Створити файл» у провіднику).
func (a *App) CreatePackFile(packID, relPath, name string) error {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	return createFile(gameDir, relPath, name)
}

// DeletePackEntry видаляє файл/теку збірки (рекурсивно для теки).
func (a *App) DeletePackEntry(packID, relPath string) error {
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	return deleteEntry(gameDir, relPath)
}

// RevealPackFile відкриває Провідник Windows з виділеним файлом/текою збірки (кнопка «Показати у теці»).
func (a *App) RevealPackFile(packID, relPath string) error {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return err
	}
	abs, err := resolveRelPath(gameDir, relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("елемент не знайдено: %s", relPath)
	}
	return exec.Command("explorer.exe", "/select,"+abs).Start()
}

// GetPackFileAsset повертає файл збірки як data URL (для перегляду зображень у провіднику).
func (a *App) GetPackFileAsset(packID, relPath string) (string, error) {
	gameDir, err := a.packGameDir(packID)
	if err != nil {
		return "", err
	}
	abs, err := resolveRelPath(gameDir, relPath)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		return "", fmt.Errorf("файл не знайдено: %s", relPath)
	}
	return localFileDataURL(abs)
}

func init() {
}
