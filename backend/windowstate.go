package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

type windowState struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	X          int  `json:"x"`
	Y          int  `json:"y"`
	HasPos     bool `json:"hasPos"`
	Maximised  bool `json:"maximised"`
	Fullscreen bool `json:"fullscreen"`
}

// Мінімальні розміри вікна (мають збігатися з WebviewWindowOptions.MinWidth /MinHeight у shell/main.go).
const winMinW, winMinH = 960, 640

var (
	winStateMu    sync.Mutex
	winStateLast  windowState
	winStateTimer *time.Timer
)

func (a *App) windowStatePath() string {
	return filepath.Join(a.cfg.ConfigDir(), "window-state.json")
}

func (a *App) loadWindowState() windowState {
	data, err := os.ReadFile(a.windowStatePath())
	if err != nil {
		return windowState{Width: 1024, Height: 640}
	}
	var st windowState
	if json.Unmarshal(data, &st) != nil || st.Width < winMinW || st.Height < winMinH {
		return windowState{Width: 1024, Height: 640}
	}
	if st.Width > 16000 || st.Height > 16000 {
		return windowState{Width: 1024, Height: 640}
	}
	return st
}

// onWindowActive — подія "window:active" від shell.
func (a *App) onWindowActive(dataJSON string) {
	var st struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal([]byte(dataJSON), &st); err != nil {
		return
	}
	setNotifyMainWindowActive(st.Active)
	go launcherPriority.setWindow(st.Active)
	a.socialWindowActive(st.Active)
	webviewMemoryWindowActive(st.Active)
	if st.Active {
		go a.taskbarBadgeReapply()
	}
	a.emit("window:active", map[string]any{"active": st.Active})
}

// onShellWindowState — подія "window:state" від shell: розмір/позиція/ стан вікна змінились.
func (a *App) onShellWindowState(dataJSON string) {
	var st windowState
	if err := json.Unmarshal([]byte(dataJSON), &st); err != nil {
		return
	}
	winStateMu.Lock()
	if st.Maximised || st.Fullscreen {
		winStateLast.Maximised = st.Maximised
		winStateLast.Fullscreen = st.Fullscreen
	} else {
		// Розмір згорнутого / ще не показаного вікна — не справжній: лишаємо останній нормальний.
		if st.Width < winMinW || st.Height < winMinH || st.Width > 16000 || st.Height > 16000 {
			winStateMu.Unlock()
			return
		}
		if !st.HasPos {
			st.X, st.Y, st.HasPos = winStateLast.X, winStateLast.Y, winStateLast.HasPos
		}
		winStateLast = st
	}
	winStateMu.Unlock()
	a.scheduleWindowStateSave()
	a.emitWindowUIState()
}

// emitWindowUIState шле фронтенду поточний стан вікна (розгорнуте / повноекранне) подією "window:ui-state".
func (a *App) emitWindowUIState() {
	winStateMu.Lock()
	st := winStateLast
	winStateMu.Unlock()
	a.emit("window:ui-state", map[string]bool{
		"maximised":  st.Maximised,
		"fullscreen": st.Fullscreen,
	})
}

// shellWindowReadyState — подія "window:ready:main" від shell.
func (a *App) shellWindowReadyState(id string) string {
	_ = id
	st := a.loadWindowState()
	a.emitWindowUIState()
	b, _ := json.Marshal(st)
	return string(b)
}

// GetWindowUIState повертає поточний стан вікна (розгорнуте/повноекранне) як {maximised, fullscreen}.
func (a *App) GetWindowUIState() map[string]bool {
	winStateMu.Lock()
	st := winStateLast
	winStateMu.Unlock()
	if st.Width == 0 && !st.HasPos {
		st = a.loadWindowState()
	}
	return map[string]bool{"maximised": st.Maximised, "fullscreen": st.Fullscreen}
}

// SaveWindowPosition — викликається фронтендом через JS, передає screenX/Y вікна браузера.
func (a *App) SaveWindowPosition(x, y int) {
	if x == 0 && y == 0 {
		return
	}
	winStateMu.Lock()
	winStateLast.X = x
	winStateLast.Y = y
	winStateLast.HasPos = true
	winStateMu.Unlock()
	a.scheduleWindowStateSave()
}

// saveWindowStateNow пише in-memory стан на диск (atomic tmp+rename).
func (a *App) saveWindowStateNow() {
	winStateMu.Lock()
	st := winStateLast
	winStateMu.Unlock()
	if st.Width == 0 {
		return
	}
	_ = atomicfile.WriteJSONAtomic(a.windowStatePath(), st)
}

// scheduleWindowStateSave — відкладений запис (resize шле багато подій).
func (a *App) scheduleWindowStateSave() {
	winStateMu.Lock()
	if winStateTimer != nil {
		winStateTimer.Stop()
	}
	winStateTimer = time.AfterFunc(600*time.Millisecond, func() {
		a.saveWindowStateNow()
	})
	winStateMu.Unlock()
}

// saveWindowStateOnExit — фінальне збереження перед завершенням процесу (backend_shutdown).
func (a *App) saveWindowStateOnExit() {
	a.saveWindowStateNow()
}
