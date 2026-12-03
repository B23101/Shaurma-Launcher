//go:build windows

package servers

import (
	"syscall"
	"time"
	"unsafe"
)

// getProcessRAM повертає RSS пам'яті процесу в МБ.
func getProcessRAM(pid int) int64 {
	return getProcessRAMWindows(pid)
}

// getProcessCPU повертає сукупний CPU time процесу.
func getProcessCPU(pid int) time.Duration {
	return getProcessCPUWindows(pid)
}

type processMemoryCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// getProcessRAMWindows повертає RSS (working set) процесу в МБ через прямий виклик WinAPI GetProcessMemoryInfo.
func getProcessRAMWindows(pid int) int64 {
	const processQueryLimitedInformation = 0x1000
	const processVMRead = 0x0010

	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	psapi := syscall.NewLazyDLL("psapi.dll")
	procOpenProcess := kernel32.NewProc("OpenProcess")
	procCloseHandle := kernel32.NewProc("CloseHandle")
	procGetProcessMemoryInfo := psapi.NewProc("GetProcessMemoryInfo")

	h, _, _ := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation|processVMRead),
		0,
		uintptr(pid),
	)
	if h == 0 {
		return 0
	}
	defer procCloseHandle.Call(h)

	var counters processMemoryCounters
	counters.cb = uint32(unsafe.Sizeof(counters))
	ret, _, _ := procGetProcessMemoryInfo.Call(
		h,
		uintptr(unsafe.Pointer(&counters)),
		uintptr(counters.cb),
	)
	if ret == 0 {
		return 0
	}

	return int64(counters.WorkingSetSize) / 1024 / 1024
}

// getProcessCPUWindows повертає сукупний CPU time процесу через прямий виклик WinAPI GetProcessTimes.
func getProcessCPUWindows(pid int) time.Duration {
	const processQueryLimitedInformation = 0x1000

	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess := kernel32.NewProc("OpenProcess")
	procGetProcessTimes := kernel32.NewProc("GetProcessTimes")
	procCloseHandle := kernel32.NewProc("CloseHandle")

	h, _, _ := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation),
		0,
		uintptr(pid),
	)
	if h == 0 {
		return 0
	}
	defer procCloseHandle.Call(h)

	var creation, exit, kernelT, userT syscall.Filetime
	ret, _, _ := procGetProcessTimes.Call(
		h,
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernelT)),
		uintptr(unsafe.Pointer(&userT)),
	)
	if ret == 0 {
		return 0
	}

	kernelTicks := int64(kernelT.HighDateTime)<<32 | int64(kernelT.LowDateTime)
	userTicks := int64(userT.HighDateTime)<<32 | int64(userT.LowDateTime)
	totalTicks := kernelTicks + userTicks

	return time.Duration(totalTicks * 100)
}
