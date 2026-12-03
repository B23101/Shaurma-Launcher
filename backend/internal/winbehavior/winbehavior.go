// Package winbehavior — єдине місце, де описано, як вікно лаунчера поводиться на трьох етапах життя.
package winbehavior

import (
	"encoding/json"
	"time"
)

const (
	StartupNever      = "never"
	StartupWindow     = "window"
	StartupBackground = "background"
)

const (
	CloseQuit = "quit"
	CloseTray = "tray"
)

const (
	MinimizeTaskbar = "taskbar"
	MinimizeTray    = "tray"
)

const (
	LaunchKeep     = "keep"
	LaunchMinimize = "minimize"
	LaunchTray     = "tray"
)

const (
	ExitRestore = "restore"
	ExitStay    = "stay"
	ExitQuit    = "quit"
)

// Межі затримки згортання після старту гри (секунди).
const (
	MaxLaunchDelaySec = 120
)

// Settings — підмножина налаштувань лаунчера, яка стосується вікна.
type Settings struct {
	StartupMode        string
	CloseAction        string
	MinimizeAction     string
	GameLaunchAction   string
	GameLaunchDelaySec int
	GameExitAction     string
	RestoreOnCrash     bool
}

// Defaults — значення за замовчуванням для нової установки.
func Defaults() Settings {
	return Settings{
		StartupMode:        StartupWindow,
		CloseAction:        CloseQuit,
		MinimizeAction:     MinimizeTaskbar,
		GameLaunchAction:   LaunchKeep,
		GameLaunchDelaySec: 0,
		GameExitAction:     ExitRestore,
		RestoreOnCrash:     true,
	}
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// Normalize приводить значення до допустимих.
func Normalize(s Settings) Settings {
	d := Defaults()
	if !oneOf(s.StartupMode, StartupNever, StartupWindow, StartupBackground) {
		s.StartupMode = d.StartupMode
	}
	if !oneOf(s.CloseAction, CloseQuit, CloseTray) {
		s.CloseAction = d.CloseAction
	}
	if !oneOf(s.MinimizeAction, MinimizeTaskbar, MinimizeTray) {
		s.MinimizeAction = d.MinimizeAction
	}
	if !oneOf(s.GameLaunchAction, LaunchKeep, LaunchMinimize, LaunchTray) {
		s.GameLaunchAction = d.GameLaunchAction
	}
	if !oneOf(s.GameExitAction, ExitRestore, ExitStay, ExitQuit) {
		s.GameExitAction = d.GameExitAction
	}
	if s.GameLaunchDelaySec < 0 {
		s.GameLaunchDelaySec = 0
	}
	if s.GameLaunchDelaySec > MaxLaunchDelaySec {
		s.GameLaunchDelaySec = MaxLaunchDelaySec
	}
	return s
}

func rawBool(raw map[string]json.RawMessage, key string) (val, present bool) {
	b, ok := raw[key]
	if !ok {
		return false, false
	}
	var v bool
	if json.Unmarshal(b, &v) != nil {
		return false, true
	}
	return v, true
}

// MigrateLegacy переносить старі ключі settings.json у нові режими.
func MigrateLegacy(raw map[string]json.RawMessage, cur Settings) Settings {
	if _, ok := raw["startupMode"]; !ok {
		if on, _ := rawBool(raw, "openOnStartup"); on {
			cur.StartupMode = StartupWindow
		} else {
			cur.StartupMode = StartupNever
		}
	}
	if _, ok := raw["gameLaunchAction"]; !ok {
		if on, _ := rawBool(raw, "closeOnLaunch"); on {
			cur.GameLaunchAction = LaunchTray
		} else {
			cur.GameLaunchAction = LaunchKeep
		}
	}
	if _, ok := raw["gameExitAction"]; !ok {
		if on, _ := rawBool(raw, "exitOnGameClose"); on {
			cur.GameExitAction = ExitQuit
		} else {
			cur.GameExitAction = ExitRestore
		}
	}
	if _, ok := raw["closeAction"]; !ok {
		cur.CloseAction = CloseQuit
	}
	if _, ok := raw["minimizeAction"]; !ok {
		cur.MinimizeAction = MinimizeTaskbar
	}
	if _, ok := raw["restoreOnCrash"]; !ok {
		cur.RestoreOnCrash = true
	}
	return Normalize(cur)
}

// Прапорці командного рядка, з якими ОС запускає лаунчер при вході.
const (
	FlagBackground = "--background"
	FlagAutostart  = "--autostart"
)

// AutostartEnabled — чи треба реєструвати лаунчер в автозавантаженні.
func AutostartEnabled(mode string) bool {
	return mode == StartupWindow || mode == StartupBackground
}

// AutostartArgs — аргументи, з якими ОС запускатиме лаунчер.
func AutostartArgs(mode string) []string {
	switch mode {
	case StartupBackground:
		return []string{FlagAutostart, FlagBackground}
	case StartupWindow:
		return []string{FlagAutostart}
	}
	return nil
}

// HasFlag — чи є прапорець серед аргументів (для shell/second-instance).
func HasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// WindowAction — що зробити з головним вікном.
type WindowAction int

const (
	WindowNone WindowAction = iota
	WindowMinimize
	WindowHide
	WindowShow
	WindowQuit
)

func (a WindowAction) String() string {
	switch a {
	case WindowMinimize:
		return "minimize"
	case WindowHide:
		return "hide"
	case WindowShow:
		return "show"
	case WindowQuit:
		return "quit"
	}
	return "none"
}

// LaunchPlan — що зробити з вікном після старту гри і коли.
type LaunchPlan struct {
	Action WindowAction
	Delay  time.Duration
}

// PlanGameLaunch — рішення про вікно в момент успішного старту гри.
func PlanGameLaunch(s Settings) LaunchPlan {
	s = Normalize(s)
	var act WindowAction
	switch s.GameLaunchAction {
	case LaunchMinimize:
		act = WindowMinimize
	case LaunchTray:
		act = WindowHide
	default:
		return LaunchPlan{Action: WindowNone}
	}
	return LaunchPlan{Action: act, Delay: time.Duration(s.GameLaunchDelaySec) * time.Second}
}

// ExitContext — обставини завершення гри.
type ExitContext struct {
	OtherSessionsRunning bool
	Crashed              bool
	QuitBlocked          bool
}

// PlanGameExit — рішення про вікно, коли гра закрилась.
func PlanGameExit(s Settings, c ExitContext) WindowAction {
	s = Normalize(s)
	if c.OtherSessionsRunning {
		return WindowNone
	}
	if c.Crashed && s.RestoreOnCrash {
		return WindowShow
	}
	switch s.GameExitAction {
	case ExitQuit:
		if c.QuitBlocked {
			return WindowShow
		}
		return WindowQuit
	case ExitStay:
		return WindowNone
	default:
		return WindowShow
	}
}

// CloseContext — обставини закриття головного вікна.
type CloseContext struct {
	GameRunning bool
	P2PActive   bool
}

// CloseOutcome — що робити з запитом на закриття вікна.
type CloseOutcome int

const (
	CloseProceed CloseOutcome = iota
	CloseToTray
)

// Причини, з яких × ховає вікно в трей замість виходу (для логу й сповіщення).
const (
	TrayReasonNone        = ""
	TrayReasonGame        = "game-running"
	TrayReasonP2P         = "p2p-active"
	TrayReasonCloseAction = "close-action-tray"
)

// CloseTrayReason — чому × має сховати вікно в трей («» — не ховати).
func CloseTrayReason(s Settings, c CloseContext) string {
	s = Normalize(s)
	switch {
	case c.GameRunning:
		return TrayReasonGame
	case c.P2PActive:
		return TrayReasonP2P
	case s.CloseAction == CloseTray:
		return TrayReasonCloseAction
	}
	return TrayReasonNone
}

// CloseTrayForced — трей не за вибором користувача (гра/P2P при CloseAction=quit).
func CloseTrayForced(s Settings, c CloseContext) bool {
	r := CloseTrayReason(s, c)
	return r == TrayReasonGame || r == TrayReasonP2P
}

// PlanClose — рішення при ×.
func PlanClose(s Settings, c CloseContext) CloseOutcome {
	if CloseTrayReason(s, c) != TrayReasonNone {
		return CloseToTray
	}
	return CloseProceed
}
