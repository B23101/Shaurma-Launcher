//go:build windows

package main

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// WebView2 opens its own bare popup window for window.open / target=_blank, including clicks inside
// cross-origin iframes (the YouTube player's title and logo) that the page cannot intercept. Wails does
// not handle NewWindowRequested, so the shell does: every such request is marked handled and http(s)
// addresses go to the user's default browser.
const (
	vtblAddNewWindowRequested = 44 // ICoreWebView2::add_NewWindowRequested
	vtblNewWindowArgsGetURI   = 3  // ICoreWebView2NewWindowRequestedEventArgs::get_Uri
	vtblNewWindowArgsHandled  = 6  // ICoreWebView2NewWindowRequestedEventArgs::put_Handled
)

// newWindowHandler is a static COM object: its vtable never changes and it is never freed.
type newWindowHandler struct {
	vtbl *[4]uintptr
}

var (
	newWindowVtbl = [4]uintptr{
		syscall.NewCallback(func(this, _ /*riid*/ uintptr, out unsafe.Pointer) uintptr {
			if out != nil {
				*(*uintptr)(out) = this
			}
			return 0
		}),
		syscall.NewCallback(func(uintptr) uintptr { return 1 }),
		syscall.NewCallback(func(uintptr) uintptr { return 1 }),
		syscall.NewCallback(onNewWindowRequested),
	}
	newWindowHandlerObj = &newWindowHandler{vtbl: &newWindowVtbl}

	newWindowMu    sync.Mutex
	newWindowHooks = map[*application.WebviewWindow]bool{}
)

func onNewWindowRequested(_ /*this*/, _ /*sender*/ uintptr, obj unsafe.Pointer) uintptr {
	defer func() { _ = recover() }()
	if obj == nil {
		return 0
	}
	var uriPtr *uint16
	target := ""
	if comCall(obj, vtblNewWindowArgsGetURI, uintptr(unsafe.Pointer(&uriPtr))) == 0 && uriPtr != nil {
		target = windows.UTF16PtrToString(uriPtr)
		windows.CoTaskMemFree(unsafe.Pointer(uriPtr))
	}
	comCall(obj, vtblNewWindowArgsHandled, 1)
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		go safeInvokeAsync(func() { openExternalURL(target) })
	}
	return 0
}

// routeNewWindowsToBrowser registers the handler once per webview; call it when the window's runtime is ready.
func routeNewWindowsToBrowser(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	application.InvokeAsync(func() {
		defer func() { _ = recover() }()
		wv := coreWebView2Of(win)
		if wv == nil {
			return
		}
		newWindowMu.Lock()
		done := newWindowHooks[win]
		newWindowHooks[win] = true
		newWindowMu.Unlock()
		if done {
			return
		}
		var token int64
		if comCall(wv, vtblAddNewWindowRequested,
			uintptr(unsafe.Pointer(newWindowHandlerObj)), uintptr(unsafe.Pointer(&token))) != 0 {
			newWindowMu.Lock()
			delete(newWindowHooks, win)
			newWindowMu.Unlock()
		}
	})
}
