package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	shortcutWindowID     = "shortcut-launch"
	shortcutWindowW      = 360
	shortcutWindowH      = 420
	shortcutLoadingGrace = 2 * time.Minute
	shortcutSafetyReveal = 25 * time.Second

	shortcutModeWindow = "window"
	shortcutModePlain  = "plain"
)

// ShortcutWindowInfo — що показує вікно запуску ярлика.
type ShortcutWindowInfo struct {
	PackID     string `json:"packId"`
	Name       string `json:"name"`
	IconURL    string `json:"iconUrl"`
	PresetIcon string `json:"presetIcon"`
	Color      string `json:"color"`
}

var (
	shortcutMu        sync.Mutex
	shortcutOpen      bool
	shortcutInfo      ShortcutWindowInfo
	shortcutSessions  = map[string]time.Time{}
	shortcutColdStart atomic.Bool
)

// markShortcutStart викликається з backend_init, коли shell повідомив shortcut:true.
func markShortcutStart() {
	shortcutColdStart.Store(true)
	markBackgroundStart()
}

// shortcutWindowURL — URL сторінки вікна (аналог notifyWindowURL).
func shortcutWindowURL() string {
	if dev := os.Getenv("FRONTEND_DEVSERVER_URL"); dev != "" {
		return strings.TrimSuffix(dev, "/") + "/shortcut.html"
	}
	return "/shortcut.html"
}

// decideShortcutMode — вікно запуску чи звичайний запуск «як кнопка Грати».
func (a *App) decideShortcutMode() string {
	if !shortcutColdStart.Load() && bridgeWindowIsVisible("main") {
		return shortcutModePlain
	}
	return shortcutModeWindow
}

// openShortcutWindow створює вікно запуску ярлика (або перемикає вже відкрите на іншу збірку).
func (a *App) openShortcutWindow(packID string) {
	shortcutMu.Lock()
	already := shortcutOpen
	shortcutOpen = true
	shortcutInfo = ShortcutWindowInfo{PackID: packID}
	shortcutMu.Unlock()

	if already {
		a.emit("shortcut-window:info", ShortcutWindowInfo{PackID: packID})
		bridgeWindowOp(shortcutWindowID, "show")
		return
	}

	a.ensureTray()
	opts := windowOptions{
		Title:         "Shaurma Launcher",
		Width:         shortcutWindowW,
		Height:        shortcutWindowH,
		MinWidth:      shortcutWindowW,
		MinHeight:     shortcutWindowH,
		Frameless:     true,
		URL:           shortcutWindowURL(),
		Background:    "solid",
		BackgroundHex: "#0a0a0f",
		Hidden:        true,
	}
	if b, err := json.Marshal(opts); err == nil {
		bridgeWindowCreate(shortcutWindowID, string(b))
	}
	time.AfterFunc(3*time.Second, func() {
		shortcutMu.Lock()
		open := shortcutOpen
		shortcutMu.Unlock()
		if open {
			bridgeWindowOp(shortcutWindowID, "show")
		}
	})
}

// closeShortcutWindow знищує вікно запуску ярлика (no-op, якщо його немає).
func (a *App) closeShortcutWindow() bool {
	shortcutMu.Lock()
	was := shortcutOpen
	shortcutOpen = false
	shortcutMu.Unlock()
	if was {
		bridgeWindowOp(shortcutWindowID, "destroy")
	}
	return was
}

// escalateToMainWindow закриває вікно запуску й відкриває головний екран.
func (a *App) escalateToMainWindow() {
	a.closeShortcutWindow()
	a.revealMainWindow()
	bridgeWindowOp("main", "focus")
}

// shortcutWindowGameStarted — гра стартувала.
func (a *App) shortcutWindowGameStarted(buildID string) bool {
	shortcutMu.Lock()
	match := shortcutOpen && shortcutInfo.PackID == buildID
	if match {
		shortcutSessions[buildID] = time.Now()
	}
	shortcutMu.Unlock()
	if !match {
		return false
	}
	a.closeShortcutWindow()
	a.ensureTray()
	return true
}

// shortcutWindowLaunchFailed — запуск збірки закінчився помилкою (до старту гри).
func (a *App) shortcutWindowLaunchFailed(buildID string) {
	shortcutMu.Lock()
	match := shortcutOpen && shortcutInfo.PackID == buildID
	shortcutMu.Unlock()
	if match {
		a.escalateToMainWindow()
	}
}

// shortcutWindowGameExited — гра завершилась.
func (a *App) shortcutWindowGameExited(buildID string, code int, wasUserStop bool) bool {
	shortcutMu.Lock()
	started, ok := shortcutSessions[buildID]
	delete(shortcutSessions, buildID)
	shortcutMu.Unlock()
	if !ok || wasUserStop || code == 0 {
		return false
	}
	if time.Since(started) > shortcutLoadingGrace {
		return false
	}
	a.revealMainWindow()
	bridgeWindowOp("main", "focus")
	return true
}

// shortcutSafetyNet — запобіжник холодного старту з ярлика.
func (a *App) shortcutSafetyNet() {
	time.AfterFunc(shortcutSafetyReveal, func() {
		shortcutMu.Lock()
		open := shortcutOpen
		busy := len(shortcutSessions) > 0
		shortcutMu.Unlock()
		if open || busy {
			return
		}
		if a.sessionsM != nil && a.sessionsM.AnyRunning() {
			return
		}
		if bridgeWindowIsVisible("main") {
			return
		}
		a.revealMainWindow()
	})
}

func (a *App) TakeShortcutLaunchInfo() ShortcutWindowInfo {
	shortcutMu.Lock()
	defer shortcutMu.Unlock()
	return shortcutInfo
}

// ShortcutWindowReady — сторінка вікна змонтована: показуємо вікно.
func (a *App) ShortcutWindowReady() {
	shortcutMu.Lock()
	open := shortcutOpen
	shortcutMu.Unlock()
	if !open {
		return
	}
	bridgeWindowOp(shortcutWindowID, "show")
	bridgeWindowOp(shortcutWindowID, "focus")
}

// SetShortcutWindowInfo — приховане головне вікно повідомляє назву, іконку й колір збірки для вікна запуску.
func (a *App) SetShortcutWindowInfo(info ShortcutWindowInfo) {
	shortcutMu.Lock()
	if !shortcutOpen || shortcutInfo.PackID != info.PackID {
		shortcutMu.Unlock()
		return
	}
	shortcutInfo = info
	shortcutMu.Unlock()
	a.emit("shortcut-window:info", info)
}

func (a *App) ShortcutWindowEscalate() {
	a.escalateToMainWindow()
}

// ShortcutWindowCancel — кнопка «Скасувати» у вікні запуску (або закриття вікна).
func (a *App) ShortcutWindowCancel() {
	shortcutMu.Lock()
	packID := shortcutInfo.PackID
	shortcutMu.Unlock()
	a.closeShortcutWindow()
	if packID != "" {
		a.CancelGameInstall(packID)
		_ = a.StopInstance(packID)
	}
	a.revealMainWindow()
	bridgeWindowOp("main", "focus")
}
