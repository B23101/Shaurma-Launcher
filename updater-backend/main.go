// updater.dll — апдейтер як C ABI-модуль (той самий контракт, що backend.dll).
package main

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"shrm-updater-backend/internal/bridgeinvoke"
	"shrm-updater-backend/internal/core"
	"shrm-updater-backend/internal/download"
	"shrm-updater-backend/internal/manifest"
	"shrm-updater-backend/internal/prefs"
)

// App — тонкий шар над internal/core.
type App struct {
	installDir  string
	channel     core.Channel
	finalize    bool
	lang        string
	quick       bool
	splashShown atomic.Bool

	stateMu sync.Mutex
	state   map[string]any // остання подія кожного виду — для вікна, яке завантажилось пізніше

	ctx    context.Context
	cancel context.CancelFunc
}

var (
	appMu       sync.Mutex
	appInstance *App
	appValue    reflect.Value
)

//export backend_init
func backend_init(configJSON *C.char, callbacks unsafe.Pointer) C.int {
	appMu.Lock()
	defer appMu.Unlock()

	setBridgeCallbacks(callbacks)

	var cfg struct {
		InstallDir string `json:"installDir"`
		Lang       string `json:"lang"`
		Channel    string `json:"channel"`
		Finalize   bool   `json:"finalize"`
		Shortcut   bool   `json:"shortcut"`
	}
	_ = json.Unmarshal([]byte(C.GoString(configJSON)), &cfg)

	channel := core.ChannelShaurma
	if cfg.Channel == "base" {
		channel = core.ChannelBase
	}
	lang := cfg.Lang
	if lang != "en" {
		lang = "uk"
	}

	app := &App{
		installDir: cfg.InstallDir,
		channel:    channel,
		finalize:   cfg.Finalize,
		lang:       lang,
		quick:      cfg.Shortcut && !cfg.Finalize,
	}
	appInstance = app
	appValue = reflect.ValueOf(app)

	go app.runUpdate()
	return 0
}

//export backend_invoke
func backend_invoke(method *C.char, argsJSON *C.char) *C.char {
	res := dispatch(C.GoString(method), C.GoString(argsJSON))
	out, err := json.Marshal(res)
	if err != nil {
		out, _ = json.Marshal(invokeResult{OK: false, Error: "внутрішня помилка серіалізації"})
	}
	return C.CString(string(out))
}

//export backend_shutdown
func backend_shutdown() {
	appMu.Lock()
	defer appMu.Unlock()
	if appInstance != nil && appInstance.cancel != nil {
		appInstance.cancel()
	}
}

//export backend_free
func backend_free(s *C.char) {
	C.free(unsafe.Pointer(s))
}

// invokeResult — формат відповіді backend_invoke (той самий контракт, що у backend.dll).
type invokeResult struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

// dispatch — простий reflect-диспетчер по методах App.
func dispatch(method, argsJSON string) invokeResult {
	if appInstance == nil || appValue.Kind() == reflect.Invalid {
		return invokeResult{OK: false, Error: "updater не ініціалізований"}
	}

	if method == "__dispatch" {
		var args []string
		if err := json.Unmarshal([]byte(argsJSON), &args); err == nil && len(args) >= 1 {
			switch {
			case len(args) >= 1 && len(args[0]) > len("window:closing:") &&
				args[0][:len("window:closing:")] == "window:closing:":
				return invokeResult{OK: true, Result: `{"action":"close"}`}
			}
		}
		return invokeResult{OK: true, Result: ""}
	}

	m := appValue.MethodByName(method)
	if !m.IsValid() {
		return invokeResult{OK: false, Error: fmt.Sprintf("метод не знайдено: %s", method)}
	}

	var rawArgs []json.RawMessage
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &rawArgs); err != nil {
			return invokeResult{OK: false, Error: fmt.Sprintf("некоректний argsJson: %v", err)}
		}
	}
	mt := m.Type()
	if mt.NumIn() != len(rawArgs) {
		return invokeResult{OK: false, Error: fmt.Sprintf("%s: очікує %d аргументів, отримано %d", method, mt.NumIn(), len(rawArgs))}
	}
	callArgs := make([]reflect.Value, mt.NumIn())
	for i := 0; i < mt.NumIn(); i++ {
		paramPtr := reflect.New(mt.In(i))
		if err := json.Unmarshal(rawArgs[i], paramPtr.Interface()); err != nil {
			return invokeResult{OK: false, Error: fmt.Sprintf("%s: аргумент %d: %v", method, i, err)}
		}
		callArgs[i] = paramPtr.Elem()
	}
	out := m.Call(callArgs)

	result, errVal := bridgeinvoke.ExtractResults(out)
	if errVal != nil {
		return invokeResult{OK: false, Error: errVal.Error()}
	}
	return invokeResult{OK: true, Result: result}
}

// GetPrefs — налаштування персоналізації лаунчера для splash.
func (a *App) GetPrefs() map[string]string {
	winter := "0"
	if winterActive(a.installDir, time.Now()) {
		winter = "1"
	}
	return map[string]string{
		"winter":       winter,
		"lang":         a.GetLanguage(),
		"accent":       readPref(a.installDir, "accent", "orange"),
		"accentCustom": readPref(a.installDir, "accentCustom", "#ff8a00"),
		"theme":        readPref(a.installDir, "theme", "dark"),
	}
}

// GetLanguage — мова інтерфейсу (з БД лаунчера, дефолт "uk").
func (a *App) GetLanguage() string {
	if a.lang != "" {
		return a.lang
	}
	return detectLanguage(a.installDir)
}

// Retry — кнопка «Повторити» у splash-вікні: перезапускає весь runUpdate.
func (a *App) Retry() {
	a.stateMu.Lock()
	a.state = nil
	a.stateMu.Unlock()
	go a.runUpdate()
}

// CloseUpdater — кнопка «Закрити» у splash-вікні при помилці.
func (a *App) CloseUpdater() {
	bridgePhaseComplete()
}

// updaterSplashWindowID — ID вікна splash, яке створює shell (shell/updater_phase.go: splashWindowID).
const updaterSplashWindowID = "updater-splash"

const slowCheckShowDelay = 2500 * time.Millisecond

// showSplash показує splash у швидкому режимі (shell створив його схованим).
func (a *App) showSplash() {
	if !a.quick {
		return
	}
	if a.splashShown.CompareAndSwap(false, true) {
		bridgeWindowOp(updaterSplashWindowID, "show")
		a.emit("updater:shown", true)
	}
}

// GetState віддає останні події. Вікно малюється кілька секунд, і без цього перші з них губилися б.
func (a *App) GetState() map[string]any {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	out := make(map[string]any, len(a.state))
	for k, v := range a.state {
		out[k] = v
	}
	return out
}

func (a *App) emit(name string, data any) {
	a.stateMu.Lock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	a.state[name] = data
	a.stateMu.Unlock()
	b, err := json.Marshal(data)
	if err != nil {
		bridgeEmit(name, "null")
		return
	}
	bridgeEmit(name, string(b))
}

// runUpdate — головний потік апдейтера.
func (a *App) runUpdate() {
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	a.cancel = cancel
	defer cancel()

	if a.lang == "" {
		a.lang = detectLanguage(a.installDir)
	}

	cb := core.Callbacks{
		Lang:   a.lang,
		Quick:  a.quick,
		Manual: a.finalize,
		OnStatus: func(s core.Status, msg string) {
			switch s {
			case core.StatusDownloading, core.StatusInstalling, core.StatusError:
				a.showSplash()
			}
			a.emit("updater:status", map[string]any{
				"status":  statusToString(s),
				"message": msg,
			})
		},
		OnProgress: func(p download.Progress) {
			a.emit("updater:progress", map[string]any{
				"fileIndex":       p.FileIndex,
				"fileTotal":       p.FileTotal,
				"fileName":        p.FileName,
				"bytesDone":       p.BytesDone,
				"bytesTotal":      p.BytesTotal,
				"totalBytesDone":  p.TotalBytesDone,
				"totalBytesTotal": p.TotalBytesTotal,
			})
		},
		OnUpdateAvailable: func(version string, bytesTotal int64, fileCount int) {
			a.emit("updater:update", map[string]any{
				"version":    version,
				"bytesTotal": bytesTotal,
				"fileCount":  fileCount,
			})
		},
	}

	if a.quick {
		slow := time.AfterFunc(slowCheckShowDelay, a.showSplash)
		defer slow.Stop()
	}

	if local, err := manifest.Load(filepath.Join(a.installDir, "launcher-version.json")); err == nil {
		a.emit("updater:version", map[string]any{"current": local.Version})
	}

	if _, err := os.Stat(filepath.Join(a.installDir, "local-only.flag")); err == nil {
		a.emit("updater:status", map[string]any{
			"status":  "up_to_date",
			"message": "Локальна збірка: оновлення вимкнено",
		})
		if !a.quick {
			time.Sleep(250 * time.Millisecond)
		}
		bridgePhaseComplete()
		return
	}

	p := prefs.Load(a.installDir)
	installUpdates := a.finalize || p.AutoUpdate

	if err := core.Run(ctx, a.installDir, a.channel, p.UpdateChannel, installUpdates, cb); err != nil {
		a.emit("updater:status", map[string]any{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	if !a.quick || a.splashShown.Load() {
		time.Sleep(250 * time.Millisecond)
	}
	bridgePhaseComplete()
}

func statusToString(s core.Status) string {
	switch s {
	case core.StatusChecking:
		return "checking"
	case core.StatusUpToDate:
		return "up_to_date"
	case core.StatusUpdateAvailable:
		return "update_available"
	case core.StatusDownloading:
		return "downloading"
	case core.StatusInstalling:
		return "installing"
	case core.StatusLaunching:
		return "launching"
	default:
		return "error"
	}
}

func readPref(installDir, key, def string) string {
	raw, ok := prefs.Raw(installDir)
	if !ok {
		return def
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return def
	}
	if v, ok := s[key].(string); ok && v != "" {
		return v
	}
	return def
}

func detectLanguage(installDir string) string {
	raw, ok := prefs.Raw(installDir)
	if !ok {
		return "uk"
	}
	var s struct {
		Language string `json:"language"`
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return "uk"
	}
	if s.Language == "en" || s.Language == "uk" {
		return s.Language
	}
	return "uk"
}

func main() {}
