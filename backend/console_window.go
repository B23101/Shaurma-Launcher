package main

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"shaurma-launcher-backend/internal/winbehavior"
)

var (
	consoleWinMu       sync.Mutex
	consoleWindowIDs   map[string]bool
	consoleAppQuitting atomic.Bool
)

// windowOptions — дзеркалить bridge.h options_json для window_create.
type windowOptions struct {
	Title         string `json:"title"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	MinWidth      int    `json:"minWidth"`
	MinHeight     int    `json:"minHeight"`
	Frameless     bool   `json:"frameless"`
	URL           string `json:"url"`
	Background    string `json:"background,omitempty"`
	BackgroundHex string `json:"backgroundHex,omitempty"`
	Hidden        bool   `json:"hidden,omitempty"`

	AlwaysOnTop                 bool   `json:"alwaysOnTop,omitempty"`
	HiddenOnTaskbar             bool   `json:"hiddenOnTaskbar,omitempty"`
	NoActivate                  bool   `json:"noActivate,omitempty"`
	DisableFramelessDecorations bool   `json:"disableFramelessDecorations,omitempty"`
	Position                    string `json:"position,omitempty"`
	X                           int    `json:"x,omitempty"`
	Y                           int    `json:"y,omitempty"`
	MarginX                     int    `json:"marginX,omitempty"`
	MarginY                     int    `json:"marginY,omitempty"`
}

// consoleWindowID — стабільний, generic ID вікна для bridge.
func consoleWindowID(buildID string) string {
	return "console-" + sanitizeWindowName(buildID)
}

// ShowConsoleWindowFor показує окреме вікно консолі конкретної збірки (створює при потребі).
func (a *App) ShowConsoleWindowFor(buildID string) {
	if buildID == "" {
		buildID = a.currentConsoleBuildID()
	}
	if buildID == "" {
		return
	}
	id := consoleWindowID(buildID)

	consoleWinMu.Lock()
	if consoleWindowIDs == nil {
		consoleWindowIDs = map[string]bool{}
	}
	exists := consoleWindowIDs[id]
	if !exists {
		consoleWindowIDs[id] = true
	}
	consoleWinMu.Unlock()

	if !exists {
		opts := windowOptions{
			Title:     "Shaurma Launcher — Консоль гри",
			Width:     1100,
			Height:    760,
			MinWidth:  640,
			MinHeight: 420,
			Frameless: true,
			URL:       consoleWindowURL() + "?build=" + url.QueryEscape(buildID) + "&win=" + url.QueryEscape(id),
		}
		optsJSON, _ := json.Marshal(opts)
		bridgeWindowCreate(id, string(optsJSON))
	}

	bridgeWindowOp(id, "show")
	bridgeWindowOp(id, "unminimise")
	bridgeWindowOp(id, "unmaximise")
	bridgeWindowOp(id, "focus")

	a.emit("console:focus", buildID)
}

// onShellWindowClosing — викликається з handleShellEvent (main.go), коли shell шле "window:closing:<id>".
func (a *App) onShellWindowClosing(id string) string {
	if id == shortcutWindowID {
		go a.ShortcutWindowCancel()
		return `{"action":"hide"}`
	}
	if consoleAppQuitting.Load() {
		return `{"action":"close"}`
	}
	return `{"action":"hide"}`
}

// currentConsoleBuildID — збірка, для якої показується «основне» вікно консолі (виклик без явного buildID).
func (a *App) currentConsoleBuildID() string {
	if a.activeInstanceID != "" {
		return a.activeInstanceID
	}
	return a.lastInstanceID
}

// sanitizeWindowName перетворює buildID на безпечний ідентифікатор (лише [A-Za-z0-9-_], решта — дефіси).
func sanitizeWindowName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "console"
	}
	return b.String()
}

var consoleNormalSize = map[string][2]int{}

// SetConsoleCollapsed згортає/розгортає окреме вікно консолі до «шапки».
func (a *App) SetConsoleCollapsed(buildID string, collapsed bool) {
	if buildID == "" {
		buildID = a.currentConsoleBuildID()
	}
	if buildID == "" {
		return
	}
	id := consoleWindowID(buildID)

	w, h := bridgeWindowGetSize(id)
	const headerH = 56
	if collapsed {
		if _, ok := consoleNormalSize[buildID]; !ok {
			consoleNormalSize[buildID] = [2]int{w, h}
		}
		bridgeWindowSetMinSize(id, 640, headerH)
		bridgeWindowSetSize(id, w, headerH)
	} else {
		if norm, ok := consoleNormalSize[buildID]; ok && norm[1] > headerH {
			bridgeWindowSetSize(id, norm[0], norm[1])
		}
		delete(consoleNormalSize, buildID)
		bridgeWindowSetMinSize(id, 640, 420)
	}
}

// ShowConsoleWindow показує вікно консолі для поточної активної збірки (сумісність: старий виклик без buildID).
func (a *App) ShowConsoleWindow() {
	a.ShowConsoleWindowFor(a.currentConsoleBuildID())
}

// OpenPackConsole відкриває окреме вікно консолі конкретної збірки (кнопка «Консоль» на сторінці збірки).
func (a *App) OpenPackConsole(packID string) {
	a.ShowConsoleWindowFor(packID)
}

// HideConsoleWindowFor ховає вікно консолі конкретної збірки (лог продовжує записуватись).
func (a *App) HideConsoleWindowFor(buildID string) {
	if buildID == "" {
		buildID = a.currentConsoleBuildID()
	}
	if buildID == "" {
		return
	}
	bridgeWindowOp(consoleWindowID(buildID), "hide")
}

// HideConsoleWindow ховає всі відкриті вікна консолей.
func (a *App) HideConsoleWindow() {
	consoleWinMu.Lock()
	ids := make([]string, 0, len(consoleWindowIDs))
	for id := range consoleWindowIDs {
		ids = append(ids, id)
	}
	consoleWinMu.Unlock()
	for _, id := range ids {
		bridgeWindowOp(id, "hide")
	}
	a.hideAllServerConsoleWindows()
}

// ToggleConsoleWindowFor — зручний перемикач для кнопки «відкрити вікно» у консолі.
func (a *App) ToggleConsoleWindowFor(buildID string) {
	if buildID == "" {
		buildID = a.currentConsoleBuildID()
	}
	if buildID == "" {
		return
	}
	if a.IsConsoleWindowOpen(buildID) {
		a.HideConsoleWindowFor(buildID)
	} else {
		a.ShowConsoleWindowFor(buildID)
	}
}

// ToggleConsoleWindow — перемикач для поточної активної збірки.
func (a *App) ToggleConsoleWindow() {
	a.ToggleConsoleWindowFor("")
}

// IsConsoleWindowOpen повертає, чи відкрите зараз вікно консолі конкретної збірки.
func (a *App) IsConsoleWindowOpen(buildID string) bool {
	if buildID == "" {
		buildID = a.currentConsoleBuildID()
	}
	return bridgeWindowIsVisible(consoleWindowID(buildID))
}

// maybeAutoShowConsole показує окреме вікно консолі для конкретної збірки згідно з налаштуваннями showConsoleOnLaunch /.
func (a *App) maybeAutoShowConsole(trigger, buildID string) {
	s := a.cfg.GetSettings()
	show := false
	if trigger == "launch" && s.ShowConsoleOnLaunch {
		show = true
	}
	if trigger == "crash" && s.ShowConsoleOnCrash {
		show = true
	}
	if trigger == "close" && s.ShowConsoleOnClose {
		show = true
	}
	if show {
		a.ShowConsoleWindowFor(buildID)
	}
}

// consoleWindowURL визначає URL сторінки консолі.
func consoleWindowURL() string {
	if dev := os.Getenv("FRONTEND_DEVSERVER_URL"); dev != "" {
		return strings.TrimSuffix(dev, "/") + "/console.html"
	}
	return "/console.html"
}

// QuitLauncher — завершення процесу з фронтенду (кнопка X у топбарі головного вікна).
func (a *App) QuitLauncher() {
	closeCtx := winbehavior.CloseContext{
		GameRunning: a.sessionsM != nil && a.sessionsM.AnyRunning(),
		P2PActive:   a.p2pAPI != nil && a.p2pAPI.HasActiveSessions(),
	}
	if reason := winbehavior.CloseTrayReason(a.windowSettings(), closeCtx); reason != winbehavior.TrayReasonNone {
		a.hideToTray("quit-launcher:" + reason)
		a.notifyTrayContinues(a.windowSettings(), closeCtx)
		return
	}
	if a.srvAPI != nil && a.srvAPI.HasRunningServers() {
		a.emit("server:quit-warning", nil)
		return
	}
	if a.syncMgr != nil && a.syncMgr.HasActive() && !forceQuitConfirmed {
		a.emit("sync:quit-warning", a.syncMgr.ActivePackIDs())
		return
	}
	if a.shareBusy() && !forceQuitConfirmed {
		a.emit("share:quit-warning")
		return
	}
	consoleAppQuitting.Store(true)
	if a.syncMgr != nil {
		a.syncMgr.PauseAll()
	}
	bridgeAppQuit()
}
