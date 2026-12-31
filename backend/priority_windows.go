//go:build windows

package main

import (
	"os"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// webViewOriginal — пріоритети процесів WebView2, які були до першої зміни: у процесу графіки він від початку вищий.
// Змінюється лише під замком priorityState.
var webViewOriginal = map[uint32]uint32{}

// applyCPUPriority змінює пріоритет процесів інтерфейсу (WebView2), а для гри — ще й самого лаунчера.
func applyCPUPriority(level cpuPriority) {
	own := uint32(windows.NORMAL_PRIORITY_CLASS)
	if level == cpuLow {
		own = windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	_ = windows.SetPriorityClass(windows.CurrentProcess(), own)

	pids := webViewPIDs()
	for pid := range webViewOriginal {
		if !slices.Contains(pids, pid) {
			delete(webViewOriginal, pid)
		}
	}
	for _, pid := range pids {
		setWebViewPriority(pid, level)
	}
}

func setWebViewPriority(pid uint32, level cpuPriority) {
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	class, known := webViewOriginal[pid]
	if !known {
		if class, err = windows.GetPriorityClass(h); err != nil {
			return
		}
		webViewOriginal[pid] = class
	}
	switch level {
	case cpuInterface:
		class = windows.ABOVE_NORMAL_PRIORITY_CLASS
	case cpuLow:
		class = windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	_ = windows.SetPriorityClass(h, class)
}

// webViewPIDs — усі процеси WebView2, запущені цим лаунчером, разом із вкладеними.
func webViewPIDs() []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	children := map[uint32][]uint32{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "msedgewebview2.exe") {
			children[e.ParentProcessID] = append(children[e.ParentProcessID], e.ProcessID)
		}
	}
	var out []uint32
	queue := []uint32{uint32(os.Getpid())}
	for len(queue) > 0 {
		for _, pid := range children[queue[0]] {
			if !slices.Contains(out, pid) {
				out = append(out, pid)
				queue = append(queue, pid)
			}
		}
		queue = queue[1:]
	}
	return out
}
