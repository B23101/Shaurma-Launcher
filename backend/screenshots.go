package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/gallery"
)

const (
	screenshotWatchInterval = 1500 * time.Millisecond
	screenshotWatchGrace    = 20 * time.Second
)

// ScreenshotEntry — один скриншот у галереї збірки.
type ScreenshotEntry = gallery.Entry

// NewScreenshotEvent — дані події «gallery:new-screenshot».
type NewScreenshotEvent struct {
	PackID   string          `json:"packId"`
	PackName string          `json:"packName"`
	Entry    ScreenshotEntry `json:"entry"`
}

// startScreenshotWatcher повідомляє про скриншоти, зроблені під час гри.
func (a *App) startScreenshotWatcher() {
	seen := map[string]map[string]int64{}
	stoppedAt := map[string]time.Time{}
	go func() {
		defer crashguard.Recover("startScreenshotWatcher")
		ticker := time.NewTicker(screenshotWatchInterval)
		defer ticker.Stop()
		for range ticker.C {
			a.screenshotWatchTick(seen, stoppedAt)
		}
	}()
}

func (a *App) screenshotWatchTick(seen map[string]map[string]int64, stoppedAt map[string]time.Time) {
	if a.sessionsM == nil {
		return
	}
	running := map[string]string{}
	for _, s := range a.sessionsM.Snapshot() {
		running[s.BuildID] = s.BuildName
	}
	now := time.Now()
	for packID := range seen {
		if _, ok := running[packID]; ok {
			delete(stoppedAt, packID)
			continue
		}
		if t, ok := stoppedAt[packID]; ok {
			if now.Sub(t) > screenshotWatchGrace {
				delete(seen, packID)
				delete(stoppedAt, packID)
			}
			continue
		}
		stoppedAt[packID] = now
	}
	for packID, packName := range running {
		folder, err := a.screenshotFolder(packID)
		if err != nil {
			continue
		}
		known, ok := seen[packID]
		if !ok {
			known = map[string]int64{}
			seen[packID] = known
		}
		for _, entry := range folder.NewSince(known, !ok, func(name string) gallery.Meta { return a.gallery.Get(packID, name) }) {
			a.emit("gallery:new-screenshot", NewScreenshotEvent{PackID: packID, PackName: packName, Entry: entry})
		}
	}
}

// screenshotFolder повертає теку скриншотів збірки.
func (a *App) screenshotFolder(packID string) (gallery.Folder, error) {
	if packID == "" {
		return gallery.Folder{}, fmt.Errorf("не вказано packID")
	}
	return gallery.Folder{Dir: filepath.Join(a.packMinecraftDir(packID), "screenshots")}, nil
}

// screenshotPath повертає повний шлях до наявного скриншоту.
func (a *App) screenshotPath(packID, fileName string) (string, error) {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return "", err
	}
	return folder.Existing(fileName)
}

// ListScreenshots повертає скриншоти збірки, найновіші першими.
func (a *App) ListScreenshots(packID string) ([]ScreenshotEntry, error) {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return nil, err
	}
	return folder.List(a.gallery.GetAll(packID)), nil
}

// ScreenshotsSignature змінюється, коли скриншоти додаються або замінюються.
func (a *App) ScreenshotsSignature(packID string) (string, error) {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return "", err
	}
	return folder.Signature(), nil
}

// GetScreenshotAsset повертає скриншот як data: URL.
func (a *App) GetScreenshotAsset(packID, fileName string) (string, error) {
	abs, err := a.screenshotPath(packID, fileName)
	if err != nil {
		return "", err
	}
	return localFileDataURL(abs)
}

// GetScreenshotThumbnail повертає маленьку JPEG-мініатюру як data: URL.
func (a *App) GetScreenshotThumbnail(packID, fileName string) (string, error) {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return "", err
	}
	return folder.Thumbnail(fileName)
}

// RenameScreenshot перейменовує скриншот разом із підписом.
func (a *App) RenameScreenshot(packID, fileName, newName string) error {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return err
	}
	renamed, err := folder.Rename(fileName, newName)
	if err != nil {
		return err
	}
	_ = a.gallery.Rename(packID, fileName, renamed)
	return nil
}

// DeleteScreenshot видаляє скриншот і його підпис.
func (a *App) DeleteScreenshot(packID, fileName string) error {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return err
	}
	if err := folder.Delete(fileName); err != nil {
		return err
	}
	_ = a.gallery.Delete(packID, fileName)
	return nil
}

// SetScreenshotMeta зберігає назву й опис скриншоту.
func (a *App) SetScreenshotMeta(packID, fileName, title, description string) error {
	return a.gallery.Set(packID, fileName, gallery.Meta{Title: strings.TrimSpace(title), Description: strings.TrimSpace(description)})
}

// RevealScreenshot показує скриншот у файловому менеджері.
func (a *App) RevealScreenshot(packID, fileName string) error {
	abs, err := a.screenshotPath(packID, fileName)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", "/select,"+abs).Start()
	}
	return xdgOpen(filepath.Dir(abs))
}

// OpenScreenshotInDefaultApp відкриває скриншот у системному переглядачі.
func (a *App) OpenScreenshotInDefaultApp(packID, fileName string) error {
	abs, err := a.screenshotPath(packID, fileName)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return openFileDefault(abs)
	}
	return xdgOpen(abs)
}

// CopyScreenshotPathToClipboard копіює шлях до файлу скриншоту.
func (a *App) CopyScreenshotPathToClipboard(packID, fileName string) error {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return err
	}
	abs, err := folder.Path(fileName)
	if err != nil {
		return err
	}
	return setClipboardText(abs)
}

// CopyScreenshotToClipboard копіює саму картинку скриншоту.
func (a *App) CopyScreenshotToClipboard(packID, fileName string) error {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return err
	}
	abs, err := folder.Path(fileName)
	if err != nil {
		return err
	}
	img, err := gallery.Decode(abs)
	if err != nil {
		return err
	}
	return setClipboardImage(img)
}

// CopyEditedImageToClipboard копіює в буфер картинку з редактора скриншотів.
func (a *App) CopyEditedImageToClipboard(dataURL string) error {
	img, err := gallery.DecodeDataURL(dataURL)
	if err != nil {
		return err
	}
	return setClipboardImage(img)
}

// SaveEditedScreenshot перезаписує скриншот відредагованою картинкою.
func (a *App) SaveEditedScreenshot(packID, fileName, dataURL string) error {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return err
	}
	if _, err := folder.Existing(fileName); err != nil {
		return err
	}
	img, err := gallery.DecodeDataURL(dataURL)
	if err != nil {
		return err
	}
	return folder.Overwrite(fileName, img)
}

// SaveEditedScreenshotAsCopy питає, куди зберегти відредаговану картинку, і повертає назву файлу.
func (a *App) SaveEditedScreenshotAsCopy(packID, fileName, dataURL string) (string, error) {
	folder, err := a.screenshotFolder(packID)
	if err != nil {
		return "", err
	}
	defaultName := folder.CopyName(fileName)
	target := bridgeDialogSaveFile("Зберегти копію скріншоту", defaultName, map[string][]string{"PNG image": {"png"}})
	if target == "" {
		return "", nil
	}
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		target = filepath.Join(target, defaultName)
	}
	if filepath.Ext(target) == "" {
		target += ".png"
	}
	img, err := gallery.DecodeDataURL(dataURL)
	if err != nil {
		return "", err
	}
	if err := folder.SaveCopy(target, img); err != nil {
		return "", err
	}
	return filepath.Base(target), nil
}
