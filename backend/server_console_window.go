package main

import (
	"encoding/json"
	"net/url"
	"sync"
)

var (
	srvConsoleWinMu        sync.Mutex
	serverConsoleWindowIDs map[string]bool
)

// serverConsoleWindowID — стабільний ID вікна для bridge (shell тримає handle під цим рядком).
func serverConsoleWindowID(serverID string) string {
	return "server-console-" + sanitizeWindowName(serverID)
}

// ShowServerConsoleWindowFor показує окреме вікно консолі конкретного сервера (створює при потребі).
func (a *App) ShowServerConsoleWindowFor(serverID string) {
	if serverID == "" {
		return
	}
	id := serverConsoleWindowID(serverID)

	srvConsoleWinMu.Lock()
	if serverConsoleWindowIDs == nil {
		serverConsoleWindowIDs = map[string]bool{}
	}
	exists := serverConsoleWindowIDs[id]
	serverConsoleWindowIDs[id] = true
	srvConsoleWinMu.Unlock()

	if !exists {
		opts := windowOptions{
			Title:     "Shaurma Launcher — Консоль сервера",
			Width:     1100,
			Height:    760,
			MinWidth:  640,
			MinHeight: 420,
			Frameless: true,
			URL:       consoleWindowURL() + "?server=" + url.QueryEscape(serverID) + "&win=" + url.QueryEscape(id),
		}
		optsJSON, _ := json.Marshal(opts)
		bridgeWindowCreate(id, string(optsJSON))
	}

	bridgeWindowOp(id, "show")
	bridgeWindowOp(id, "unminimise")
	bridgeWindowOp(id, "unmaximise")
	bridgeWindowOp(id, "focus")
}

// OpenServerConsole — кнопка «відкрити у вікні» у вкладці консолі сервера.
func (a *App) OpenServerConsole(serverID string) {
	a.ShowServerConsoleWindowFor(serverID)
}

// HideServerConsoleWindowFor ховає вікно консолі сервера (лог продовжує записуватись).
func (a *App) HideServerConsoleWindowFor(serverID string) {
	if serverID == "" {
		return
	}
	bridgeWindowOp(serverConsoleWindowID(serverID), "hide")
}

// ToggleServerConsoleWindow — перемикач для кнопки у вкладці.
func (a *App) ToggleServerConsoleWindow(serverID string) {
	if serverID == "" {
		return
	}
	if a.IsServerConsoleWindowOpen(serverID) {
		a.HideServerConsoleWindowFor(serverID)
	} else {
		a.ShowServerConsoleWindowFor(serverID)
	}
}

// IsServerConsoleWindowOpen повертає.
func (a *App) IsServerConsoleWindowOpen(serverID string) bool {
	if serverID == "" {
		return false
	}
	return bridgeWindowIsVisible(serverConsoleWindowID(serverID))
}

// hideAllServerConsoleWindows ховає всі відкриті вікна консолей серверів.
func (a *App) hideAllServerConsoleWindows() {
	srvConsoleWinMu.Lock()
	ids := make([]string, 0, len(serverConsoleWindowIDs))
	for id := range serverConsoleWindowIDs {
		ids = append(ids, id)
	}
	srvConsoleWinMu.Unlock()
	for _, id := range ids {
		bridgeWindowOp(id, "hide")
	}
}
