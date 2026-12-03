//go:build windows

package main

import (
	"log"
	"reflect"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	vtblQueryInterface              = 0
	vtblRelease                     = 2
	vtblPutMemoryUsageTargetLevel   = 120
	memoryUsageTargetLevelNormal    = 0
	memoryUsageTargetLevelLow       = 1
	wv2MemoryUnsupportedLogOnceText = "webview2: MemoryUsageTargetLevel недоступний (стара версія WebView2 Runtime або змінена структура Wails) — пропускаємо"
)

// IID ICoreWebView2_19 = {6921F954-79B0-437F-A997-C85811897C68}.
var iidICoreWebView2_19 = comGUID{
	Data1: 0x6921f954,
	Data2: 0x79b0,
	Data3: 0x437f,
	Data4: [8]byte{0xa9, 0x97, 0xc8, 0x58, 0x11, 0x89, 0x7c, 0x68},
}

// comGUID — розкладка GUID для COM (як windows.GUID, без зайвої залежності).
type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	wv2MemMu          sync.Mutex
	wv2MemLow         bool
	wv2MemUnsupported bool
)

// setWebviewMemoryLevel виставляє рівень пам'яті WebView2 головного вікна.
func setWebviewMemoryLevel(win *application.WebviewWindow, low bool) {
	if win == nil {
		return
	}
	wv2MemMu.Lock()
	skip := wv2MemUnsupported || wv2MemLow == low
	wv2MemMu.Unlock()
	if skip {
		return
	}
	application.InvokeAsync(func() {
		defer func() { _ = recover() }()
		applyWebviewMemoryLevel(win, low)
	})
}

// applyWebviewMemoryLevel — UI-потік.
func applyWebviewMemoryLevel(win *application.WebviewWindow, low bool) {
	wv := coreWebView2Of(win)
	if wv == nil {
		return
	}
	var out unsafe.Pointer
	hr := comCall(wv, vtblQueryInterface,
		uintptr(unsafe.Pointer(&iidICoreWebView2_19)), uintptr(unsafe.Pointer(&out)))
	if hr != 0 || out == nil {
		markWebviewMemoryUnsupported()
		return
	}
	level := uintptr(memoryUsageTargetLevelNormal)
	if low {
		level = memoryUsageTargetLevelLow
	}
	hr = comCall(out, vtblPutMemoryUsageTargetLevel, level)
	comCall(out, vtblRelease)
	if hr != 0 {
		return
	}
	wv2MemMu.Lock()
	wv2MemLow = low
	wv2MemMu.Unlock()
}

func markWebviewMemoryUnsupported() {
	wv2MemMu.Lock()
	first := !wv2MemUnsupported
	wv2MemUnsupported = true
	wv2MemMu.Unlock()
	if first {
		log.Print(wv2MemoryUnsupportedLogOnceText)
	}
}

// comCall викликає метод COM-об'єкта за номером слота vtable.
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	runtime.KeepAlive(obj)
	return r
}

// coreWebView2Of дістає вказівник на ICoreWebView2 із WebviewWindow.impl.(*windowsWebviewWindow).chromium.webview.
func coreWebView2Of(win *application.WebviewWindow) (p unsafe.Pointer) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()
	impl := reflect.ValueOf(win).Elem().FieldByName("impl")
	if !impl.IsValid() || impl.Kind() != reflect.Interface || impl.IsNil() {
		return nil
	}
	w := impl.Elem()
	if w.Kind() != reflect.Ptr || w.IsNil() {
		return nil
	}
	chromium := w.Elem().FieldByName("chromium")
	if !chromium.IsValid() || chromium.Kind() != reflect.Ptr || chromium.IsNil() {
		return nil
	}
	wv := chromium.Elem().FieldByName("webview")
	if !wv.IsValid() || wv.Kind() != reflect.Ptr || wv.IsNil() {
		return nil
	}
	return wv.UnsafePointer()
}
