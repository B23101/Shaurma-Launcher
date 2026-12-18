package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"log"
	"shaurma-launcher-backend/internal/crashguard"
	"time"

	"shaurma-launcher-backend/internal/imageconvert"
	"shaurma-launcher-backend/internal/winbehavior"
)

//go:embed build/appicon.png
var iconPNG []byte

var trayRunning bool

var forceQuitConfirmed bool

// trayMenuJSON — пункти меню трею (формат bridge.h menuJson).
func trayMenuJSON() string {
	items := []map[string]any{
		{"id": "show", "label": "Показати лаунчер"},
		{"id": "ai_off", "label": "Вимкнути ШІ-агента (MCP)"},
		{"id": "quit", "label": "Вийти", "separator": true},
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// trayIconSide — сторона іконки трею в пікселях.
const trayIconSide = 64

// ensureTray піднімає системний трей один раз (повторні виклики — no-op).
func (a *App) ensureTray() {
	if trayRunning {
		return
	}
	trayRunning = true
	a.setTray()
}

// setTray створює або перестворює трей із сезонною іконкою.
func (a *App) setTray() {
	png := iconPNG
	if winterIcon() {
		png = winterIconPNG
	}
	b64 := base64.StdEncoding.EncodeToString(imageconvert.ResizePNGToFit(png, trayIconSide))
	bridgeTraySet(b64, launcherDisplayName(), trayMenuJSON())
}

// launcherDisplayName — людяна назва для підпису трею/вікон.
func launcherDisplayName() string {
	return "Shaurma Launcher"
}

// onTrayClick — клік по пункту меню трею (подія "tray:click:<id>" від shell через __dispatch).
func (a *App) onTrayClick(id string) {
	switch id {
	case "show":
		a.showWindow()
	case "ai_off":
		_, _ = a.SetAIAgentEnabled(false)
	case "quit":
		if a.warnIfActive() {
			a.revealMainWindow()
			return
		}
		a.quitNow()
	}
}

// showWindow розгортає головне вікно лаунчера назад з трею.
func (a *App) showWindow() {
	a.revealMainWindow()
}

// ConfirmQuitWhileSyncing викликається фронтендом.
func (a *App) ConfirmQuitWhileSyncing() {
	forceQuitConfirmed = true
	if a.syncMgr != nil {
		a.syncMgr.PauseAll()
	}
	bridgeWindowOp("main", "close")
}

// shutdown викликається один раз, коли процес реально завершується.
func (a *App) shutdown() {
	a.saveWindowStateOnExit()
	stopModIconServer()
	a.aiAgentStop()
	a.autoSaveLauncherErrorLog()
	if a.rpc != nil {
		a.rpc.Stop()
	}
	a.shareShutdown()
	if a.p2pAPI != nil {
		if err := a.p2pAPI.StopAllP2PHosts(); err != nil {
			log.Printf("p2p host shutdown: %v", err)
		}
		a.purgeTempP2PAddresses(4 * time.Second)
		if err := a.p2pAPI.StopP2PGuestService(); err != nil {
			log.Printf("p2p guest shutdown: %v", err)
		}
	}
	bridgeTrayDestroy()
	crashguard.MarkCleanExit()
}

func (a *App) onMainWindowClosing() string {
	closeCtx := winbehavior.CloseContext{
		GameRunning: a.sessionsM != nil && a.sessionsM.AnyRunning(),
	}
	if reason := winbehavior.CloseTrayReason(a.windowSettings(), closeCtx); reason != winbehavior.TrayReasonNone {
		logHideToTray("window-close:" + reason)
		a.ensureTray()
		setNotifyMainWindowActive(false)
		maybeReleaseMemory()
		a.notifyTrayContinues(a.windowSettings(), closeCtx)
		return `{"action":"hide"}`
	}

	if a.syncMgr != nil && a.syncMgr.HasActive() && !forceQuitConfirmed {
		logHideToTray("window-close:sync-active")
		a.ensureTray()
		a.emit("sync:quit-warning", a.syncMgr.ActivePackIDs())
		return `{"action":"hide"}`
	}

	if a.shareBusy() && !forceQuitConfirmed {
		logHideToTray("window-close:share-active")
		a.ensureTray()
		a.emit("share:quit-warning")
		return `{"action":"hide"}`
	}

	if !consoleAppQuitting.Load() && a.warnIfActive() {
		// Відповіді «скасувати» в shell немає: ховаємо й одразу повертаємо вікно з діалогом.
		time.AfterFunc(150*time.Millisecond, a.revealMainWindow)
		return `{"action":"hide"}`
	}

	consoleAppQuitting.Store(true)
	if a.syncMgr != nil {
		a.syncMgr.PauseAll()
	}
	return `{"action":"close"}`
}
