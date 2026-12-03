package main

import (
	"syscall"
	"time"
	"unsafe"
)

// bringWindowToFront піднімає вікно лаунчера у фокус після старту.
func bringWindowToFront() {
	time.Sleep(800 * time.Millisecond)

	pid := uint32(syscall.Getpid())

	var ourHwnd uintptr
	user32 := syscall.NewLazyDLL("user32.dll")
	enumWindows := user32.NewProc("EnumWindows")
	enumProc := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var wndPid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&wndPid)))
		if wndPid == pid {
			ourHwnd = hwnd
			return 0
		}
		return 1
	})
	enumWindows.Call(enumProc, 0)
	if ourHwnd == 0 {
		return
	}

	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getThread := kernel32.NewProc("GetCurrentThreadId")
	attach := user32.NewProc("AttachThreadInput")
	detach := user32.NewProc("AttachThreadInput")
	getWindowThread := user32.NewProc("GetWindowThreadProcessId")
	setForeground := user32.NewProc("SetForegroundWindow")
	bringToTop := user32.NewProc("BringWindowToTop")

	activeHwnd, _, _ := user32.NewProc("GetForegroundWindow").Call()
	ourThread, _, _ := getThread.Call()
	var activeThread uintptr
	if activeHwnd != 0 {
		activeThread, _, _ = getWindowThread.Call(activeHwnd, 0)
	}

	if activeThread != 0 && ourThread != activeThread {
		attach.Call(ourThread, activeThread, 1)
	}
	setForeground.Call(ourHwnd)
	bringToTop.Call(ourHwnd)
	if activeThread != 0 && ourThread != activeThread {
		detach.Call(ourThread, activeThread, 0)
	}
}
