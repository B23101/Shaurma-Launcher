//go:build windows

package main

import (
	"os"
	"path/filepath"
)

// exeDir — на Windows installDir завжди лишається текою, де фізично лежить ShaurmLauncher.exe.
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
