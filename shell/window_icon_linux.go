//go:build linux

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// setLauncherWindowIcon — на Linux немає прямого еквіваленту Win32 WM_SETICON per-вікно.
func setLauncherWindowIcon(win *application.WebviewWindow) {
	_ = win
}
