//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

// desktopDir повертає абсолютний шлях до Desktop поточного користувача.
func desktopDir() (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("ярлики підтримуються лише на Windows")
	}
	return windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
}

// createLNK створює .lnk.
func createLNK(lnkPath, exePath, args, workingDir, iconLocation, description string) error {
	if runtime.GOOS != "windows" {
		return errors.New("ярлики підтримуються лише на Windows")
	}
	if err := createShellLink(lnkPath, exePath, args, workingDir, iconLocation, description); err != nil {
		return fmt.Errorf("createLNK (%s): %w", lnkPath, err)
	}
	return nil
}

// startMenuDir повертає теку меню «Пуск» → Програми поточного користувача.
func startMenuDir() (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("ярлики підтримуються лише на Windows")
	}
	return windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
}

// shortcutFileExt — розширення файлу ярлика на Windows.
const shortcutFileExt = ".lnk"

// shortcutIconExt — Windows-ярлик бере іконку з .ico.
const shortcutIconExt = ".ico"
