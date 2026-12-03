//go:build windows

package servers

import (
	"strings"
	"syscall"
	"unsafe"
)

// processSnapshot — ідентичність процесу на момент знімка.
type processSnapshot struct {
	Alive    bool
	CreateNs int64
	Image    string
}

const processQueryLimitedInformation = 0x1000

// snapshotProcess читає ідентичність процесу через WinAPI.
func snapshotProcess(pid int) processSnapshot {
	if pid <= 0 {
		return processSnapshot{}
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess := kernel32.NewProc("OpenProcess")
	procCloseHandle := kernel32.NewProc("CloseHandle")
	procGetProcessTimes := kernel32.NewProc("GetProcessTimes")
	procQueryImage := kernel32.NewProc("QueryFullProcessImageNameW")

	h, _, _ := procOpenProcess.Call(uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if h == 0 {
		return processSnapshot{}
	}
	defer procCloseHandle.Call(h)

	const stillActive = 259
	procGetExitCode := kernel32.NewProc("GetExitCodeProcess")
	var exitCode uint32
	if r, _, _ := procGetExitCode.Call(h, uintptr(unsafe.Pointer(&exitCode))); r == 0 || exitCode != stillActive {
		return processSnapshot{}
	}

	var creation, exit, kernelT, userT syscall.Filetime
	ret, _, _ := procGetProcessTimes.Call(
		h,
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernelT)),
		uintptr(unsafe.Pointer(&userT)),
	)
	if ret == 0 {
		return processSnapshot{}
	}

	image := ""
	buf := make([]uint16, syscall.MAX_PATH)
	size := uint32(len(buf))
	if r, _, _ := procQueryImage.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r != 0 && size > 0 {
		image = syscall.UTF16ToString(buf[:size])
	}

	return processSnapshot{Alive: true, CreateNs: filetimeToUnixNs(creation), Image: image}
}

// filetimeToUnixNs конвертує FILETIME (100-нс інтервали від 1601-01-01) у unix-наносекунди.
func filetimeToUnixNs(ft syscall.Filetime) int64 {
	ticks := int64(ft.HighDateTime)<<32 | int64(ft.LowDateTime)
	const filetimeEpochOffsetSec int64 = 11644473600
	sec := ticks/10000000 - filetimeEpochOffsetSec
	ns := (ticks % 10000000) * 100
	return sec*1000000000 + ns
}

// isJavaImage — чи виконуваний файл процесу — java (java.exe/javaw.exe).
func isJavaImage(image string) bool {
	if image == "" {
		return false
	}
	base := strings.ToLower(image)
	if i := strings.LastIndexAny(base, `\/`); i >= 0 {
		base = base[i+1:]
	}
	return base == "java.exe" || base == "javaw.exe" || base == "java"
}
