// backend.dll — весь бекенд лаунчера як C ABI-модуль.
package main

/*
#include <stdlib.h>
#include <string.h>
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"unsafe"

	"shaurma-gameprocess"
	"shaurma-launcher-backend/internal/bridgeinvoke"
	"shaurma-launcher-backend/internal/crashguard"
)

var (
	appInstance *App
	appValue    reflect.Value
	initMu      sync.Mutex
)

// initConfig — config_json.
type initConfig struct {
	RuntimeHelper bool   `json:"runtimeHelper"`
	InstallDir    string `json:"installDir"`
	Lang          string `json:"lang"`
	Channel       string `json:"channel"`
	Background    bool   `json:"background"`
	Shortcut      bool   `json:"shortcut"`
}

// backendInitConfig — збережений конфіг старту (потрібен пізніше, напр. GetInstallDir для запуску апдейтера).
var backendInitConfig initConfig

//export backend_init
func backend_init(configJSON *C.char, callbacks unsafe.Pointer) (result C.int) {
	initMu.Lock()
	defer initMu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			msg := fmt.Sprintf("паніка в ServiceStartup: %v\n%s", r, stack)
			log.Print(msg)
			crashguard.Report("backend_init", r, []byte(stack))
			result = 1
		}
	}()

	_ = json.Unmarshal([]byte(C.GoString(configJSON)), &backendInitConfig)
	gameprocess.HelperAvailable.Store(backendInitConfig.RuntimeHelper)
	if backendInitConfig.Shortcut {
		markShortcutStart()
	} else if backendInitConfig.Background {
		markBackgroundStart()
	}

	setBridgeCallbacks(callbacks)

	leaveCoresForUI()
	appInstance = NewApp()
	appValue = reflect.ValueOf(appInstance)
	if err := appInstance.serviceStartup(); err != nil {
		appInstance.emit("backend:ready", map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	appInstance.emit("backend:ready", map[string]any{"ok": true, "version": readLauncherVersion(backendInitConfig.InstallDir)})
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
	if appInstance != nil {
		appInstance.shutdown()
	}
}

//export backend_free
func backend_free(s *C.char) {
	C.free(unsafe.Pointer(s))
}

// invokeResult — формат відповіді backend_invoke (дзеркало bridge.h).
type invokeResult struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

// quoteJSON екранує рядок як JSON-літерал (для вбудовування в emit-дані).
func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// dispatch виконує реальний виклик методу через reflect.
func dispatch(method string, argsJSON string) (res invokeResult) {
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			res = invokeResult{OK: false, Error: fmt.Sprintf("%s: паніка: %v", method, r)}
			if appInstance != nil {
				appInstance.logErrorDetail("bridge."+method, fmt.Sprintf("паніка: %v", r), stack)
			}
			log.Printf("backend_invoke: паніка в %s: %v\n%s", method, r, stack)
			crashguard.Report("invoke."+method, r, []byte(stack))
		}
	}()

	if appValue.Kind() == reflect.Invalid || appInstance == nil {
		return invokeResult{OK: false, Error: "backend не ініціалізований (backend_init не викликано)"}
	}

	if method == "__dispatch" {
		var args []string
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return invokeResult{OK: false, Error: "__dispatch: " + err.Error()}
		}
		if len(args) < 2 {
			return invokeResult{OK: false, Error: "__dispatch: очікує [event, dataJson]"}
		}
		action := appInstance.handleShellEvent(args[0], args[1])
		return invokeResult{OK: true, Result: action}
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
		return invokeResult{OK: false, Error: fmt.Sprintf(
			"%s: очікує %d аргумент(ів), отримано %d", method, mt.NumIn(), len(rawArgs))}
	}

	if err := bridgePathGuard(method, rawArgs); err != nil {
		return invokeResult{OK: false, Error: err.Error()}
	}
	if err := appInstance.aiEditGuard(method, rawArgs); err != nil {
		return invokeResult{OK: false, Error: err.Error()}
	}

	callArgs := make([]reflect.Value, mt.NumIn())
	for i := 0; i < mt.NumIn(); i++ {
		paramPtr := reflect.New(mt.In(i))
		if err := json.Unmarshal(rawArgs[i], paramPtr.Interface()); err != nil {
			return invokeResult{OK: false, Error: fmt.Sprintf(
				"%s: аргумент %d не вдалось розпакувати: %v", method, i, err)}
		}
		callArgs[i] = paramPtr.Elem()
	}

	defer perfCallBegin(method)()
	out := m.Call(callArgs)

	result, errVal := bridgeinvoke.ExtractResults(out)

	if errVal != nil {
		return invokeResult{OK: false, Error: errVal.Error()}
	}
	result = slimBridgeResult(method, result)
	return invokeResult{OK: true, Result: result}
}

// handleShellEvent — внутрішній канал подій shell->backend (метод "__dispatch" у bridge.h).
func (a *App) handleShellEvent(event, dataJSON string) string {
	switch {
	case strings.HasPrefix(event, "window:closing:"):
		id := strings.TrimPrefix(event, "window:closing:")
		if id == "main" {
			return a.onMainWindowClosing()
		}
		return a.onShellWindowClosing(id)
	case event == "window:state":
		a.onShellWindowState(dataJSON)
		return ""
	case event == "window:reveal":
		startBackground.Store(false)
		return ""
	case event == "window:active":
		a.onWindowActive(dataJSON)
		return ""
	case strings.HasPrefix(event, "window:ready:"):
		return a.shellWindowReadyState(strings.TrimPrefix(event, "window:ready:"))
	case strings.HasPrefix(event, "tray:click:"):
		a.onTrayClick(strings.TrimPrefix(event, "tray:click:"))
		return ""
	case event == "shortcut:launch":
		p := PendingShortcutLaunch{}
		if err := json.Unmarshal([]byte(dataJSON), &p); err != nil || p.PackID == "" {
			var pid string
			if err := json.Unmarshal([]byte(dataJSON), &pid); err == nil && pid != "" {
				p.PackID = pid
			}
		}
		p.World = decodeWorldArg(p.World)
		if p.PackID != "" {
			p.Mode = a.decideShortcutMode()
			if p.Mode == shortcutModeWindow {
				a.openShortcutWindow(p.PackID)
			}
			setPendingShortcutLaunch(p)
			a.emit("shortcut:launch", p)
		}
		return ""
	case event == "packfile:open":
		path := ""
		var pfo struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(dataJSON), &pfo); err == nil && pfo.Path != "" {
			path = pfo.Path
		} else {
			var s string
			if err := json.Unmarshal([]byte(dataJSON), &s); err == nil && s != "" {
				path = s
			}
		}
		if path != "" {
			setPendingPackImportFile(path)
			a.emit("packfile:open", path)
		}
		return ""
	case event == "launch:link":
		var ll struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal([]byte(dataJSON), &ll); err == nil && ll.URL != "" {
			setPendingLaunchLink(ll.URL)
			a.emit("launch:link", nil)
			a.FocusMainWindow()
		}
		return ""
	case event == "friend:open":
		var fo struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal([]byte(dataJSON), &fo); err == nil && fo.URL != "" {
			setPendingFriendLink(fo.URL)
			a.emit("friend:open", fo.URL)
			a.FocusMainWindow()
		}
		return ""
	default:
		return ""
	}
}

func main() {}
