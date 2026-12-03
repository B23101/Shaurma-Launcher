//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// TBPFLAG — стани прогрес-бара ITaskbarList3.
const (
	tbpNoProgress    = 0x0
	tbpIndeterminate = 0x1
	tbpNormal        = 0x2
	tbpError         = 0x4
	tbpPaused        = 0x8
)

var (
	ole32dll                  = syscall.NewLazyDLL("ole32.dll")
	procCoCreate              = ole32dll.NewProc("CoCreateInstance")
	procCoInitialize          = ole32dll.NewProc("CoInitializeEx")
	procTaskbarCoUninitialize = ole32dll.NewProc("CoUninitialize")
)

// CLSID_TaskbarList {56FDF344-FD6D-11D0-958A-006097C9A090}.
var (
	clsidTaskbarList = struct {
		Data1 uint32
		Data2 uint16
		Data3 uint16
		Data4 [8]byte
	}{0x56FDF344, 0xFD6D, 0x11D0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	iidTaskbarList3 = struct {
		Data1 uint32
		Data2 uint16
		Data3 uint16
		Data4 [8]byte
	}{0xEA1AFB91, 0x9E28, 0x4B86, [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF}}
)

// itaskbarList3 — мінімальний vtable-скелет ITaskbarList3 (лише методи, які використовуємо).
type itaskbarList3 struct {
	lpVtbl *taskbarVtbl
}

type taskbarVtbl struct {
	queryInterface        uintptr
	addRef                uintptr
	release               uintptr
	hrInit                uintptr
	addTab                uintptr
	deleteTab             uintptr
	activateTab           uintptr
	setActiveAlt          uintptr
	markFullscreenWindow  uintptr
	setProgressValue      uintptr
	setProgressState      uintptr
	registerTab           uintptr
	unregisterTab         uintptr
	setTabOrder           uintptr
	setTabActive          uintptr
	thumbBarAddButtons    uintptr
	thumbBarUpdateButtons uintptr
	thumbBarSetImageList  uintptr
	setOverlayIcon        uintptr
}

func (t *itaskbarList3) hrInit() error {
	r, _, _ := syscall.SyscallN(t.lpVtbl.hrInit, uintptr(unsafe.Pointer(t)))
	return hresultErr(uint32(r))
}

func (t *itaskbarList3) setProgressValue(hwnd uintptr, completed, total uint64) error {
	r, _, _ := syscall.SyscallN(t.lpVtbl.setProgressValue, uintptr(unsafe.Pointer(t)), hwnd,
		uintptr(completed), uintptr(total))
	return hresultErr(uint32(r))
}

func (t *itaskbarList3) setProgressState(hwnd uintptr, state uint32) error {
	r, _, _ := syscall.SyscallN(t.lpVtbl.setProgressState, uintptr(unsafe.Pointer(t)), hwnd, uintptr(state))
	return hresultErr(uint32(r))
}

// hresultErr перетворює HRESULT на error (успіх = >= 0).
func hresultErr(hr uint32) error {
	if hr >= 0x80000000 {
		return fmt.Errorf("HRESULT 0x%08X", hr)
	}
	return nil
}

// newTaskbarIface створює свіжий ITaskbarList3 (CoCreateInstance + HrInit) на поточному OS-потоці.
func newTaskbarIface() (iface *itaskbarList3, coOwned bool, err error) {
	hr, _, _ := procCoInitialize.Call(0, 2)
	coOwned = coInitializedByUs(uint32(hr))
	var ppv unsafe.Pointer
	r, _, _ := procCoCreate.Call(
		uintptr(unsafe.Pointer(&clsidTaskbarList)),
		0,
		1,
		uintptr(unsafe.Pointer(&iidTaskbarList3)),
		uintptr(unsafe.Pointer(&ppv)),
	)
	if err := hresultErr(uint32(r)); err != nil {
		return nil, coOwned, err
	}
	if ppv == nil {
		return nil, coOwned, fmt.Errorf("CoCreateInstance повернув nil")
	}
	iface = (*itaskbarList3)(ppv)
	if err := iface.hrInit(); err != nil {
		syscall.SyscallN(iface.lpVtbl.release, uintptr(ppv))
		return nil, coOwned, err
	}
	return iface, coOwned, nil
}

func coInitializedByUs(hr uint32) bool { return hr == 0 || hr == 1 }

// mainWindowTitle — заголовок головного вікна, яке створює shell (updater_phase.go).
const mainWindowTitle = "Shaurma Launcher"

// mainWindowHwnd повертає HWND головного вікна лаунчера — того, що має кнопку в панелі завдань.
var (
	mainHwndMu sync.Mutex
	mainHwnd   uintptr
)

func mainWindowHwnd() uintptr {
	mainHwndMu.Lock()
	defer mainHwndMu.Unlock()
	user32 := syscall.NewLazyDLL("user32.dll")
	isWindow := user32.NewProc("IsWindow")
	if mainHwnd != 0 {
		if ok, _, _ := isWindow.Call(mainHwnd); ok != 0 {
			return mainHwnd
		}
		mainHwnd = 0
	}
	const (
		gwOwner       = 4
		gwlExStyle    = ^uintptr(19)
		wsExToolWnd   = 0x00000080
		titleBufChars = 256
	)
	pid := uint32(syscall.Getpid())
	getPid := user32.NewProc("GetWindowThreadProcessId")
	getWindow := user32.NewProc("GetWindow")
	getLong := user32.NewProc("GetWindowLongPtrW")
	getText := user32.NewProc("GetWindowTextW")
	getRect := user32.NewProc("GetWindowRect")
	var exact, biggest uintptr
	var biggestArea int32
	enumProc := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var wndPid uint32
		getPid.Call(hwnd, uintptr(unsafe.Pointer(&wndPid)))
		if wndPid != pid {
			return 1
		}
		if owner, _, _ := getWindow.Call(hwnd, gwOwner); owner != 0 {
			return 1
		}
		if ex, _, _ := getLong.Call(hwnd, gwlExStyle); ex&wsExToolWnd != 0 {
			return 1
		}
		var buf [titleBufChars]uint16
		n, _, _ := getText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), titleBufChars)
		if n > 0 && syscall.UTF16ToString(buf[:n]) == mainWindowTitle {
			exact = hwnd
			return 0
		}
		var rc struct{ left, top, right, bottom int32 }
		if r, _, _ := getRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r != 0 {
			if area := (rc.right - rc.left) * (rc.bottom - rc.top); area > biggestArea {
				biggestArea, biggest = area, hwnd
			}
		}
		return 1
	})
	user32.NewProc("EnumWindows").Call(enumProc, 0)
	if exact != 0 {
		mainHwnd = exact
		return exact
	}
	return biggest
}

// updateTaskbarProgress малює прогрес у панелі завдань.
func updateTaskbarProgress(percent int, state taskbarState) {
	if safeModeActive() {
		return
	}
	hwnd := mainWindowHwnd()
	if hwnd == 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	taskbarIface, coOwned, err := newTaskbarIface()
	if err != nil {
		uninitializeComIfOwned(coOwned)
		return
	}
	defer func() {
		syscall.SyscallN(taskbarIface.lpVtbl.release, uintptr(unsafe.Pointer(taskbarIface)))
		uninitializeComIfOwned(coOwned)
	}()
	switch state {
	case taskbarNone:
		_ = taskbarIface.setProgressState(hwnd, tbpNoProgress)
	case taskbarPaused:
		_ = taskbarIface.setProgressState(hwnd, tbpPaused)
		_ = taskbarIface.setProgressValue(hwnd, uint64(clampPercent(percent)), 100)
	case taskbarError:
		_ = taskbarIface.setProgressState(hwnd, tbpError)
	case taskbarIndeterminate:
		_ = taskbarIface.setProgressState(hwnd, tbpIndeterminate)
	default:
		_ = taskbarIface.setProgressState(hwnd, tbpNormal)
		_ = taskbarIface.setProgressValue(hwnd, uint64(clampPercent(percent)), 100)
	}
}

func uninitializeComIfOwned(owned bool) {
	if owned {
		procTaskbarCoUninitialize.Call()
	}
}

func clampPercent(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}
