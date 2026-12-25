package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"shrm-updater-backend/internal/manifest"
)

// downloadsDir — тека завантажених компонентів. Лаунчер може заповнити її наперед, а обірване завантаження
// продовжується з того самого місця. Кожен файл перед встановленням звіряється з підписаним маніфестом.
const downloadsDir = "update-cache"

// prepareDownloads створює теку завантажень і прибирає з неї файли інших версій.
func prepareDownloads(installDir string, keep []manifest.Component) (string, error) {
	dir := filepath.Join(installDir, downloadsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	names := map[string]bool{}
	for _, c := range keep {
		names[c.CacheName()] = true
		names[c.CacheName()+".part"] = true
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !names[e.Name()] {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	return dir, nil
}

func clearDownloads(installDir string) { _ = os.RemoveAll(filepath.Join(installDir, downloadsDir)) }

// noticeFile читає головне вікно: чому оновлення не встановилося.
const noticeFile = "update-notice.json"

func saveNotice(installDir, version, reason string) {
	raw, _ := json.Marshal(map[string]any{"version": version, "error": reason, "at": time.Now().UTC()})
	_ = os.WriteFile(filepath.Join(installDir, noticeFile), raw, 0o644)
}

func clearNotice(installDir string) { _ = os.Remove(filepath.Join(installDir, noticeFile)) }
