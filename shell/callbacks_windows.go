//go:build windows

package main

import (
	"encoding/json"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// cbEmit — a.emit() backend'а: надсилає подію у Wails EventManager (frontend слухає через Events.On).
func cbEmit(eventPtr, dataPtr uintptr) uintptr {
	defer recoverCb("cbEmit")
	event := goStr(eventPtr)
	data := goStr(dataPtr)
	if app := application.Get(); app != nil {
		d := make([]byte, len(data))
		copy(d, data)
		func() {
			dropped := false
			defer func() {
				if r := recover(); r != nil {
					dropped = true
					bootstrapLog(exeDir(), "cbEmit: InvokeAsync panic (app not ready?): %v — event %q dropped", r, event)
				}
			}()
			safeInvokeAsync(func() {
				app.Event.Emit(event, json.RawMessage(d))
			})
			_ = dropped
		}()
	}
	return 0
}

func cbWindowCreate(idPtr, optsPtr uintptr) uintptr {
	defer recoverCb("cbWindowCreate")
	id := goStr(idPtr)
	optsJSON := goStr(optsPtr)
	safeInvokeAsync(func() { windowCreate(id, optsJSON) })
	return 0
}

func cbWindowOp(idPtr, opPtr uintptr) uintptr {
	defer recoverCb("cbWindowOp")
	id := goStr(idPtr)
	op := goStr(opPtr)
	safeInvokeAsync(func() { windowOp(id, op) })
	return 0
}

func cbWindowSetSize(idPtr, w, h uintptr) uintptr {
	defer recoverCb("cbWindowSetSize")
	id := goStr(idPtr)
	safeInvokeAsync(func() { windowSetSize(id, int(w), int(h)) })
	return 0
}

func cbWindowSetMinSize(idPtr, w, h uintptr) uintptr {
	defer recoverCb("cbWindowSetMinSize")
	id := goStr(idPtr)
	safeInvokeAsync(func() { windowSetMinSize(id, int(w), int(h)) })
	return 0
}

// cbWindowGetSize — синхронний запит розміру вікна.
func cbWindowGetSize(idPtr uintptr) uintptr {
	defer recoverCb("cbWindowGetSize")
	id := goStr(idPtr)
	var w, h int
	safeInvokeSync(func() {
		if win := getWindow(id); win != nil {
			w, h = win.Size()
		}
	})
	return allocCString(`{"w":` + strconv.Itoa(w) + `,"h":` + strconv.Itoa(h) + `}`)
}

func cbWindowIsVisible(idPtr uintptr) uintptr {
	defer recoverCb("cbWindowIsVisible")
	id := goStr(idPtr)
	vis := false
	safeInvokeSync(func() {
		if win := getWindow(id); win != nil {
			vis = win.IsVisible()
		}
	})
	if vis {
		return 1
	}
	return 0
}

func cbTraySet(iconPtr, tipPtr, menuPtr uintptr) uintptr {
	defer recoverCb("cbTraySet")
	iconB64 := goStr(iconPtr)
	tooltip := goStr(tipPtr)
	menuJSON := goStr(menuPtr)
	safeInvokeAsync(func() { traySet(iconB64, tooltip, menuJSON) })
	return 0
}

func cbTrayDestroy() uintptr {
	defer recoverCb("cbTrayDestroy")
	safeInvokeAsync(func() { trayDestroy() })
	return 0
}

func cbDialogOpenFile(optsPtr uintptr) uintptr {
	defer recoverCb("cbDialogOpenFile")
	return allocCString(dialogOpenFile(goStr(optsPtr)))
}

func cbDialogOpenFiles(optsPtr uintptr) uintptr {
	defer recoverCb("cbDialogOpenFiles")
	return allocCString(dialogOpenFiles(goStr(optsPtr)))
}

func cbDialogSaveFile(optsPtr uintptr) uintptr {
	defer recoverCb("cbDialogSaveFile")
	return allocCString(dialogSaveFile(goStr(optsPtr)))
}

// openExternalURL відкриває URL у системному браузері користувача.
func openExternalURL(url string) {
	if url == "" {
		return
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return
	}
	_ = windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

func cbBrowserOpenURL(urlPtr uintptr) uintptr {
	defer recoverCb("cbBrowserOpenURL")
	u := goStr(urlPtr)
	safeInvokeAsync(func() {
		openExternalURL(u)
	})
	return 0
}

// cbAppQuit — повне завершення процесу (трей «Вийти» тощо).
func cbAppQuit() uintptr {
	defer recoverCb("cbAppQuit")
	safeInvokeAsync(func() {
		if app := application.Get(); app != nil {
			app.Quit()
		}
	})
	return 0
}

// cbFreeString — DLL звільняє рядок, виділений шеллом (allocCString).
func cbFreeString(p uintptr) uintptr {
	defer recoverCb("cbFreeString")
	freeCString(p)
	return 0
}

// cbPhaseComplete — updater.dll завершив роботу.
func cbPhaseComplete() uintptr {
	defer recoverCb("cbPhaseComplete")
	safeInvokeAsync(transitionToBackend)
	return 0
}

// cbRunUpdater — backend.dll просить перейти у фазу оновлення (кнопка «Оновити»/автооновлення).
func cbRunUpdater() uintptr {
	defer recoverCb("cbRunUpdater")
	safeInvokeAsync(transitionToUpdater)
	return 0
}
