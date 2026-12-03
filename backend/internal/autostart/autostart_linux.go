//go:build linux

// Package autostart (Linux) — «Запускати при старті системи» через freedesktop.org XDG Autostart.
package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// desktopFileName — стабільне ім'я файлу, під яким лаунчер себе реєструє.
const desktopFileName = "shaurma-launcher-autostart.desktop"

// insideFlatpak — чи процес працює в Flatpak-пісочниці.
func insideFlatpak() bool {
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		return true
	}
	return os.Getenv("FLATPAK_ID") != ""
}

// flatpakAppID повертає app-id поточного Flatpak-застосунку.
func flatpakAppID() string {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return id
	}
	data, err := os.ReadFile("/.flatpak-info")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "name="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// autostartDir повертає ~/.config/autostart.
func autostartDir() (string, error) {
	if !insideFlatpak() {
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "autostart"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart"), nil
}

// Set вмикає або вимикає автозапуск лаунчера з Linux-сесії.
func Set(enabled bool, exePath string, args ...string) error {
	if exePath == "" {
		return nil
	}
	dir, err := autostartDir()
	if err != nil {
		return fmt.Errorf("autostart dir: %w", err)
	}
	path := filepath.Join(dir, desktopFileName)

	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("autostart remove: %w", err)
		}
		return nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("autostart mkdir: %w", err)
	}

	exec := execLine(exePath, args)
	if appID := flatpakAppID(); appID != "" {
		exec = execLine("flatpak", append([]string{"run", appID}, args...))
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shaurma Launcher
Exec=%s
X-GNOME-Autostart-enabled=true
NoDisplay=true
Terminal=false
`, exec)

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("autostart write: %w", err)
	}
	return nil
}

// IsEnabled повертає поточний стан автозапуску.
func IsEnabled() bool {
	dir, err := autostartDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, desktopFileName))
	return err == nil
}
