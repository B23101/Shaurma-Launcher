//go:build !windows && !linux

package main

import "errors"

var errShortcutsWindowsOnly = errors.New("ярлики підтримуються лише на Windows")

// desktopDir — на Linux ярлики робочого столу поки не реалізовані.
func desktopDir() (string, error) {
	return "", errShortcutsWindowsOnly
}

// createLNK — на Linux немає .lnk; еквівалент був би .desktop-файл, поки не реалізовано.
func createLNK(lnkPath, exePath, args, workingDir, iconLocation, description string) error {
	return errShortcutsWindowsOnly
}

// startMenuDir — на Linux немає єдиного "меню Пуск".
func startMenuDir() (string, error) {
	return "", errShortcutsWindowsOnly
}

// readShellLink — на Linux .lnk не читаємо.
func readShellLink(lnkPath string) (target, args string, err error) {
	return "", "", errShortcutsWindowsOnly
}

const shortcutFileExt = ".lnk"

const shortcutIconExt = ".ico"
