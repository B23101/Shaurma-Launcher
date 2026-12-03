//go:build windows

package main

import (
	"log"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procEmptyWorkingSet = syscall.NewLazyDLL("psapi.dll").NewProc("EmptyWorkingSet")

// trimTreeLimit — скільки нащадків максимум чіпаємо.
const trimTreeLimit = 32

// trimChildAllowed — які дочірні процеси чіпаємо.
var trimChildAllowed = func(exe string) bool {
	return strings.EqualFold(exe, "msedgewebview2.exe")
}

// trimProcessWorkingSets віддає ОС робочі набори нашого процесу і його WebView2-нащадків.
func trimProcessWorkingSets() (trimmed int) {
	if r, _, _ := procEmptyWorkingSet.Call(uintptr(windows.CurrentProcess())); r != 0 {
		trimmed++
	}
	pids := descendantPIDs(windows.GetCurrentProcessId(), trimTreeLimit, trimChildAllowed)
	for _, pid := range pids {
		h, err := windows.OpenProcess(
			windows.PROCESS_SET_QUOTA|windows.PROCESS_QUERY_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		if r, _, _ := procEmptyWorkingSet.Call(uintptr(h)); r != 0 {
			trimmed++
		}
		windows.CloseHandle(h)
	}
	return trimmed
}

// descendantPIDs повертає PID нащадків root (рекурсивно), для яких keep(exe) істинне, не більше limit штук.
func descendantPIDs(root uint32, limit int, keep func(exe string) bool) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	parentOf := make(map[uint32]uint32, 512)
	exeOf := make(map[uint32]string, 512)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return nil
	}
	for {
		parentOf[e.ProcessID] = e.ParentProcessID
		exeOf[e.ProcessID] = windows.UTF16ToString(e.ExeFile[:])
		if err := windows.Process32Next(snap, &e); err != nil {
			break
		}
	}

	seen := map[uint32]bool{root: true}
	out := make([]uint32, 0, 16)
	for grow := true; grow && len(out) < limit; {
		grow = false
		for pid, ppid := range parentOf {
			if seen[pid] || !seen[ppid] {
				continue
			}
			seen[pid] = true
			grow = true
			if !keep(exeOf[pid]) {
				continue
			}
			out = append(out, pid)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// logWorkingSetTrim — один рядок у лог на приховування (не частіше, ніж приховують вікно).
func logWorkingSetTrim(trimmed int, heapInUse uint64) {
	if trimmed <= 0 {
		return
	}
	log.Printf("memory: робочі набори віддано ОС (%d процесів: лаунчер + WebView2), Go-купа в роботі: %.1f МБ",
		trimmed, float64(heapInUse)/(1<<20))
}
