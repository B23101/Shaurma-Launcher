//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// showWindowInactive показує вікно і негайно повертає фокус попередньому власнику.
func showWindowInactive(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	prev := w32.GetForegroundWindow()
	win.Show()
	if prev == 0 {
		return
	}
	w32.SetForegroundWindow(prev)
}
