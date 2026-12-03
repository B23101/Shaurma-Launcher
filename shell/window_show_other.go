//go:build !windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

func showWindowInactive(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	win.Show()
}
