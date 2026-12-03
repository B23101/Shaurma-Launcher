//go:build linux

package main

import (
	"os"
	"path/filepath"
)

func linuxDataDirName() string {
	exe, err := os.Executable()
	if err != nil {
		return "ShaurmLauncher"
	}
	base := filepath.Base(exe)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "ShaurmLauncher"
	}
	return base
}

// exeDir — записувана installDir на Linux.
func exeDir() string {
	dir, err := writableDataDir()
	if err != nil {
		if wd, wdErr := os.Getwd(); wdErr == nil {
			return wd
		}
		return "."
	}
	return dir
}

// writableDataDir повертає (і за потреби створює) XDG data-теку лаунчера.
func writableDataDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	dir := filepath.Join(base, linuxDataDirName())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// appImagePath повертає шлях до самого .AppImage-файлу (не до змонтованої read-only копії в /tmp).
func appImagePath() string {
	return os.Getenv("APPIMAGE")
}
