package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var tray *application.SystemTray

// traySet створює/оновлює трей (повторний виклик перестворює меню).
func traySet(iconB64, tooltip, menuJSON string) {
	app := application.Get()
	if app == nil {
		return
	}
	if tray != nil {
		tray.Destroy()
		tray = nil
	}
	icon, err := base64.StdEncoding.DecodeString(iconB64)
	if err != nil {
		return
	}
	var items []struct {
		ID        string `json:"id"`
		Label     string `json:"label"`
		Separator bool   `json:"separator"`
	}
	_ = json.Unmarshal([]byte(menuJSON), &items)

	tray = app.SystemTray.New()
	tray.SetLabel(trayLabel(tooltip))
	tray.SetIcon(icon)
	// Wails створює трей одразу в New() і в темній темі бере власну іконку «W»;
	// SetIcon її не замінює, тож ставимо нашу і для темної теми.
	tray.SetDarkModeIcon(icon)
	tray.SetTooltip(tooltip)

	menu := application.NewMenu()
	for _, it := range items {
		if it.Separator {
			menu.AddSeparator()
			continue
		}
		id := it.ID
		menu.Add(it.Label).OnClick(func(*application.Context) {
			backendDispatch("tray:click:"+id, "")
		})
	}
	tray.SetMenu(menu)
	tray.OnClick(func() {
		backendDispatch("tray:click:show", "")
	})
}

// trayLabel — підпис значка в треї; порожній замінюється назвою лаунчера.
func trayLabel(tooltip string) string {
	if s := strings.TrimSpace(tooltip); s != "" {
		return s
	}
	return launcherDisplayName()
}

func trayDestroy() {
	if tray != nil {
		tray.Destroy()
		tray = nil
	}
}
