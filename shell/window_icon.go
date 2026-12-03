//go:build windows

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// setLauncherWindowIcon ставить на вікно іконку лаунчера.
func setLauncherWindowIcon(win *application.WebviewWindow) {
	if win == nil || runtime.GOOS != "windows" {
		return
	}
	hwnd := w32.HWND(win.NativeWindow())
	if hwnd == 0 {
		return
	}
	icon, err := application.NewIconFromResource(w32.GetModuleHandle(""), 1)
	if err != nil || icon == 0 {
		return
	}
	w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(icon))
	w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(icon))
}
