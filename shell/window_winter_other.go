//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// setLauncherWindowIconPNG — поза Windows досить іконки застосунку.
func setLauncherWindowIconPNG(*application.WebviewWindow, []byte) {}
