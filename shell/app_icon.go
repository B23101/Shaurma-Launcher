package main

import (
	_ "embed"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed appicon.png
var appIconPNG []byte

// applyAppIcon встановлює іконку застосунку одразу після application.New.
func applyAppIcon(app *application.App) {
	if app == nil || len(appIconPNG) == 0 {
		return
	}
	app.SetIcon(appIconPNG)
}
