package main

import (
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// twinWindowControl — чи вміє система ховати й повертати вікна твінків.
const twinWindowControl = true

var (
	twinUser32           = windows.NewLazySystemDLL("user32.dll")
	twinIsWindowVisible  = twinUser32.NewProc("IsWindowVisible")
	twinShowWindow       = twinUser32.NewProc("ShowWindowAsync")
	twinSetForeground    = twinUser32.NewProc("SetForegroundWindow")
	twinWindowsMu        sync.Mutex
	twinHidden           = map[int][]windows.HWND{} // PID → сховані лаунчером вікна
	twinEnumPID          uint32
	twinEnumFound        []windows.HWND
	twinEnumProcCallback = syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err == nil && pid == twinEnumPID {
			if vis, _, _ := twinIsWindowVisible.Call(uintptr(hwnd)); vis != 0 {
				twinEnumFound = append(twinEnumFound, hwnd)
			}
		}
		return 1
	})
)

// setTwinWindow ховає видимі вікна процесу або повертає ті, які сховав лаунчер.
func setTwinWindow(pid int, visible bool) {
	if pid <= 0 {
		return
	}
	twinWindowsMu.Lock()
	defer twinWindowsMu.Unlock()
	const swHide, swShow = 0, 5
	if visible {
		for _, h := range twinHidden[pid] {
			var owner uint32
			if _, err := windows.GetWindowThreadProcessId(h, &owner); err != nil || owner != uint32(pid) {
				continue
			}
			twinShowWindow.Call(uintptr(h), swShow)
			twinSetForeground.Call(uintptr(h))
		}
		delete(twinHidden, pid)
		return
	}
	twinEnumPID, twinEnumFound = uint32(pid), nil
	_ = windows.EnumWindows(twinEnumProcCallback, nil)
	for _, h := range twinEnumFound {
		twinShowWindow.Call(uintptr(h), swHide)
		known := false
		for _, x := range twinHidden[pid] {
			known = known || x == h
		}
		if !known {
			twinHidden[pid] = append(twinHidden[pid], h)
		}
	}
}

// forgetTwinWindow забуває вікна завершеного процесу.
func forgetTwinWindow(pid int) {
	twinWindowsMu.Lock()
	delete(twinHidden, pid)
	twinWindowsMu.Unlock()
}

// processStamp — час створення процесу; 0, якщо процесу немає.
func processStamp(pid int) int64 {
	if pid <= 0 {
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return created.Nanoseconds()
}
