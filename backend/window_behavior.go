package main

import (
	"log"
	"os"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/autostart"
	"shaurma-launcher-backend/internal/config"
	"shaurma-launcher-backend/internal/winbehavior"
)

// startBackground — лаунчер запущено з прапорцем --background (автозапуск «у фоні»).
var startBackground atomic.Bool

// markBackgroundStart викликається з backend_init, коли shell повідомив background:true у конфігу ініціалізації.
func markBackgroundStart() {
	startBackground.Store(true)
	setNotifyMainWindowActive(false)
}

// consumeBackgroundStart — true рівно один раз (перший UIReady) для фонового старту.
func consumeBackgroundStart() bool {
	return startBackground.Swap(false)
}

// windowSettings — поточні налаштування вікна (нормалізовані).
func (a *App) windowSettings() winbehavior.Settings {
	return winbehavior.Normalize(config.WindowSettings(a.cfg.GetSettings()))
}

// syncAutostart приводить автозавантаження ОС у відповідність до режиму startupMode.
func (a *App) syncAutostart() {
	w := a.windowSettings()
	enabled := winbehavior.AutostartEnabled(w.StartupMode)
	if err := autostart.Set(enabled, execPath(), winbehavior.AutostartArgs(w.StartupMode)...); err != nil {
		log.Printf("autostart sync (%s): %v", w.StartupMode, err)
	}
}

// logHideToTray — один рядок у лозі на кожне приховування вікна в трей.
func logHideToTray(reason string) {
	log.Printf("window: hide to tray, reason=%s", reason)
}

// notifyTrayContinues — × примусово сховало вікно (гра / P2P при closeAction=quit).
func (a *App) notifyTrayContinues(s winbehavior.Settings, c winbehavior.CloseContext) {
	if !winbehavior.CloseTrayForced(s, c) {
		return
	}
	_ = a.NotifyOS("Shaurma Launcher", "Лаунчер продовжить працювати в треї")
}

// notifyRestartedAfterCrash — shell-нагляд перезапустив лаунчер після збою (змінна SHAURMA_RESTARTED=1).
func (a *App) notifyRestartedAfterCrash() {
	if os.Getenv("SHAURMA_RESTARTED") == "" {
		return
	}
	_ = os.Unsetenv("SHAURMA_RESTARTED")

	msg := "Перезапущено після збою"
	if safeModeActive() {
		msg = "Перезапущено після збою (безпечний режим: без GPU, Discord і прогресу в таскбарі)"
	}
	_ = a.NotifyOS("Shaurma Launcher", msg)
}

// revealMainWindow показує головне вікно (з трею/фону/згорнутого стану).
func (a *App) revealMainWindow() {
	startBackground.Store(false)
	webviewMemoryRestore()
	bridgeWindowOp("main", "show")
	bridgeWindowOp("main", "unminimise")
}

// MinimizeLauncher — кнопка «Згорнути» (–) у топбарі.
func (a *App) MinimizeLauncher() {
	if a.windowSettings().MinimizeAction == winbehavior.MinimizeTray {
		a.hideToTray("minimize-action-tray")
		return
	}
	bridgeWindowOp("main", "minimise")
	trimNowForHiddenWindow()
}

// quitNow — повний вихід із лаунчера (та сама підготовка, що й у пункті «Вийти» трею).
func (a *App) quitNow() {
	consoleAppQuitting.Store(true)
	if a.syncMgr != nil {
		a.syncMgr.PauseAll()
	}
	bridgeAppQuit()
}

// quitBlocked — чи небезпечно виходити з лаунчера просто зараз.
func (a *App) quitBlocked() bool {
	if a.srvAPI != nil && a.srvAPI.HasRunningServers() {
		return true
	}
	if a.syncMgr != nil && a.syncMgr.HasActive() && !forceQuitConfirmed {
		return true
	}
	return false
}

// applyWindowAction виконує рішення winbehavior.
func (a *App) applyWindowAction(act winbehavior.WindowAction) {
	switch act {
	case winbehavior.WindowMinimize:
		bridgeWindowOp("main", "minimise")
	case winbehavior.WindowHide:
		a.hideToTray("game-launch-action")
	case winbehavior.WindowShow:
		a.revealMainWindow()
	case winbehavior.WindowQuit:
		a.quitNow()
	}
}

// applyGameLaunchWindow — гру успішно запущено.
func (a *App) applyGameLaunchWindow() {
	plan := winbehavior.PlanGameLaunch(a.windowSettings())
	if plan.Action == winbehavior.WindowNone {
		return
	}
	if plan.Delay <= 0 {
		a.applyWindowAction(plan.Action)
		return
	}
	time.AfterFunc(plan.Delay, func() {
		if a.sessionsM != nil && a.sessionsM.AnyRunning() {
			a.applyWindowAction(plan.Action)
		}
	})
}

// applyGameExitWindow — гра завершилась: повернути вікно / вийти / не чіпати за gameExitAction.
func (a *App) applyGameExitWindow(code int, wasUserStop bool) {
	act := winbehavior.PlanGameExit(a.windowSettings(), winbehavior.ExitContext{
		OtherSessionsRunning: a.sessionsM != nil && a.sessionsM.AnyRunning(),
		Crashed:              code != 0 && !wasUserStop,
		QuitBlocked:          a.quitBlocked(),
	})
	a.applyWindowAction(act)
}
