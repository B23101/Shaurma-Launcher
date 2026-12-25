package sandbox

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Процесу в AppContainer Windows не дає керувати курсором, і під час гри миша виходила б за межі вікна.
// Тому межі тримає сам лаунчер: лише поки вікно гри активне і гра сховала курсор.

const (
	cursorPoll   = 60 * time.Millisecond
	cursorHidden = 0
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	procForeground = user32.NewProc("GetForegroundWindow")
	procWindowPID  = user32.NewProc("GetWindowThreadProcessId")
	procClientRect = user32.NewProc("GetClientRect")
	procToScreen   = user32.NewProc("ClientToScreen")
	procCursorInfo = user32.NewProc("GetCursorInfo")
	procClip       = user32.NewProc("ClipCursor")
)

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

type cursorInfo struct {
	size   uint32
	flags  uint32
	cursor uintptr
	pos    point
}

// holdCursor утримує мишу у вікні процесу pid, доки процес працює.
func holdCursor(process windows.Handle, pid uint32) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer windows.CloseHandle(process)
	held := false
	release := func() {
		if held {
			_, _, _ = procClip.Call(0)
			held = false
		}
	}
	defer release()
	for {
		if ev, err := windows.WaitForSingleObject(process, uint32(cursorPoll/time.Millisecond)); err != nil || ev != uint32(windows.WAIT_TIMEOUT) {
			return
		}
		r, ok := capturedArea(pid)
		if !ok {
			release()
			continue
		}
		_, _, _ = procClip.Call(uintptr(unsafe.Pointer(&r)))
		held = true
	}
}

// capturedArea — межі активного вікна гри на екрані; false, якщо активна інша програма або курсор видно.
func capturedArea(pid uint32) (r rect, ok bool) {
	hwnd, _, _ := procForeground.Call()
	if hwnd == 0 {
		return r, false
	}
	var owner uint32
	_, _, _ = procWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&owner)))
	if owner != pid {
		return r, false
	}
	ci := cursorInfo{size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if done, _, _ := procCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); done == 0 || ci.flags != cursorHidden {
		return r, false
	}
	var origin point
	if done, _, _ := procClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); done == 0 {
		return r, false
	}
	if done, _, _ := procToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); done == 0 || r.right <= 0 || r.bottom <= 0 {
		return r, false
	}
	return rect{origin.x, origin.y, origin.x + r.right, origin.y + r.bottom}, true
}
