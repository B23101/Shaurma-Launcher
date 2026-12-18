package main

import (
	_ "embed"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed appicon-winter.png
var winterAppIconPNG []byte

var winterIconOn bool

// setWinterIcon перемикає іконку вікна на зимову й назад.
func setWinterIcon(win *application.WebviewWindow, on bool) {
	winterIconOn = on
	png := appIconPNG
	if on {
		png = winterAppIconPNG
	}
	if app := application.Get(); app != nil {
		app.SetIcon(png)
	}
	if on {
		setLauncherWindowIconPNG(win, png)
	} else {
		setLauncherWindowIcon(win)
	}
}
