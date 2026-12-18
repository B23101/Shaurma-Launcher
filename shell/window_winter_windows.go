//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

var procCreateIconFromResourceEx = syscall.NewLazyDLL("user32.dll").NewProc("CreateIconFromResourceEx")

var iconHandles = map[uintptr]uintptr{}

// iconFromPNG робить HICON з PNG потрібного розміру (Windows приймає PNG як ресурс іконки).
func iconFromPNG(png []byte, side uintptr) uintptr {
	if h := iconHandles[side]; h != 0 {
		return h
	}
	if len(png) == 0 {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, side, side, 0)
	iconHandles[side] = h
	return h
}

// setLauncherWindowIconPNG ставить на вікно (заголовок і панель завдань) іконку з PNG.
// Кешується за розміром, тож викликати лише з однією картинкою — зимовою.
func setLauncherWindowIconPNG(win *application.WebviewWindow, png []byte) {
	if win == nil {
		return
	}
	hwnd := w32.HWND(win.NativeWindow())
	if hwnd == 0 {
		return
	}
	if small := iconFromPNG(png, 32); small != 0 {
		w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, small)
	}
	if big := iconFromPNG(png, 256); big != 0 {
		w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, big)
	}
}
