//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
)

// shortcutFileExt — ярлики на Linux — це .desktop-файли (freedesktop.org Desktop Entry).
const shortcutFileExt = ".desktop"

// shortcutIconExt — стільниці Linux надійно показують PNG, а не ICO.
const shortcutIconExt = ".png"

func linuxInFlatpak() bool {
	if os.Getenv("FLATPAK_ID") != "" {
		return true
	}
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

func linuxFlatpakAppID() string {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return id
	}
	data, err := os.ReadFile("/.flatpak-info")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "name="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// hostHome — домашня тека користувача (у Flatpak HOME теж указує на справжню теку).
func hostHome() (string, error) {
	return os.UserHomeDir()
}

// desktopDir — тека робочого столу з ~/.config/user-dirs.dirs (XDG_DESKTOP_DIR), інакше ~/Desktop.
func desktopDir() (string, error) {
	home, err := hostHome()
	if err != nil {
		return "", err
	}
	candidates := []string{filepath.Join(home, ".config", "user-dirs.dirs")}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" && !linuxInFlatpak() {
		candidates = append([]string{filepath.Join(x, "user-dirs.dirs")}, candidates...)
	}
	for _, f := range candidates {
		if dir := readXDGUserDir(f, "XDG_DESKTOP_DIR", home); dir != "" {
			return ensureShortcutDir(dir)
		}
	}
	return ensureShortcutDir(filepath.Join(home, "Desktop"))
}

// startMenuDir — меню застосунків: ~/.local/share/applications.
func startMenuDir() (string, error) {
	home, err := hostHome()
	if err != nil {
		return "", err
	}
	return ensureShortcutDir(filepath.Join(home, ".local", "share", "applications"))
}

func ensureShortcutDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("тека ярликів недоступна (%s): %w", dir, err)
	}
	return dir, nil
}

// shortcutCommand — команда, яку запускає ярлик: сам лаунчер або flatpak run <app-id> у пісочниці.
func shortcutCommand(exePath string) []string {
	if linuxInFlatpak() {
		if id := linuxFlatpakAppID(); id != "" {
			return []string{"flatpak", "run", id}
		}
	}
	return []string{exePath}
}

// createLNK пише .desktop-ярлик (ім'я збережено для спільного коду з Windows).
func createLNK(lnkPath, exePath, args, workingDir, iconLocation, description string) error {
	parts := shortcutCommand(exePath)
	parts = append(parts, strings.Fields(args)...)
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = desktopExecQuote(p)
	}
	icon := strings.TrimSuffix(iconLocation, ",0")
	name := strings.TrimSuffix(filepath.Base(lnkPath), shortcutFileExt)
	if d, _, ok := strings.Cut(description, " — "); ok && strings.TrimSpace(d) != "" {
		name = d
	}
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Version=1.0\n")
	b.WriteString("Name=" + desktopEscapeValue(name) + "\n")
	b.WriteString("Comment=" + desktopEscapeValue(description) + "\n")
	b.WriteString("Exec=" + desktopEscapeValue(strings.Join(quoted, " ")) + "\n")
	if icon != "" {
		b.WriteString("Icon=" + desktopEscapeValue(icon) + "\n")
	}
	b.WriteString("Terminal=false\n")
	b.WriteString("Categories=Game;\n")
	b.WriteString("StartupNotify=true\n")
	if err := atomicfile.WriteFile(lnkPath, []byte(b.String()), 0o755); err != nil {
		return fmt.Errorf("не вдалося записати ярлик: %w", err)
	}
	_ = os.Chmod(lnkPath, 0o755)
	markDesktopTrusted(lnkPath)
	return nil
}

// markDesktopTrusted — GNOME запускає ярлик зі стільниці лише з позначкою «довіряти» (gio metadata::trusted).
func markDesktopTrusted(path string) {
	if linuxInFlatpak() {
		return
	}
	gio, err := exec.LookPath("gio")
	if err != nil {
		return
	}
	_ = exec.Command(gio, "set", path, "metadata::trusted", "true").Run()
}

// readShellLink читає Exec= з .desktop і повертає виконуваний файл лаунчера та аргументи після нього.
func readShellLink(lnkPath string) (target, args string, err error) {
	data, err := os.ReadFile(lnkPath)
	if err != nil {
		return "", "", err
	}
	execLine := ""
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Exec="); ok {
			execLine = v
			break
		}
	}
	if execLine == "" {
		return "", "", errors.New("у ярлику немає Exec")
	}
	fields := splitDesktopExec(execLine)
	if len(fields) == 0 {
		return "", "", errors.New("порожній Exec")
	}
	if fields[0] == "flatpak" && len(fields) >= 3 && fields[1] == "run" {
		if id := linuxFlatpakAppID(); id != "" && fields[2] == id {
			return execPath(), strings.Join(fields[3:], " "), nil
		}
		return fields[2], strings.Join(fields[3:], " "), nil
	}
	return fields[0], strings.Join(fields[1:], " "), nil
}
