//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dllModule — завантажена DLL-модуль з адресами чотирьох функцій контракту.
type dllModule struct {
	handle   syscall.Handle
	init     uintptr
	invoke   uintptr
	shutdown uintptr
	free     uintptr
}

// loadModule завантажує DLL і резолвить чотири обов'язкові символи.
func loadModule(path string) (*dllModule, error) {
	h, err := syscall.LoadLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("LoadLibrary(%s): %w", path, err)
	}
	m := &dllModule{handle: h}
	for name, dst := range map[string]*uintptr{
		"backend_init":     &m.init,
		"backend_invoke":   &m.invoke,
		"backend_shutdown": &m.shutdown,
		"backend_free":     &m.free,
	} {
		p, err := syscall.GetProcAddress(h, name)
		if err != nil {
			syscall.FreeLibrary(h)
			return nil, fmt.Errorf("GetProcAddress(%s): %w", name, err)
		}
		*dst = p
	}
	return m, nil
}

// initModule кличе backend_init(configJSON, &callbacks).
func (m *dllModule) initModule(configJSON string, cbs *bridgeCallbacksC) int {
	cfg, cfgKeep := cstrPtr(configJSON)
	defer runtime.KeepAlive(cfgKeep)
	r, _, _ := syscall.SyscallN(m.init, uintptr(cfg), uintptr(unsafe.Pointer(cbs)))
	return int(r)
}

// invokeModule кличе backend_invoke.
func (m *dllModule) invokeModule(method, argsJSON string) string {
	if m == nil || m.invoke == 0 {
		return `{"ok":false,"error":"модуль не завантажено"}`
	}
	mp, mKeep := cstrPtr(method)
	ap, aKeep := cstrPtr(argsJSON)
	r, _, _ := syscall.SyscallN(m.invoke, uintptr(mp), uintptr(ap))
	runtime.KeepAlive(mKeep)
	runtime.KeepAlive(aKeep)
	if r == 0 {
		return `{"ok":false,"error":"backend_invoke повернув NULL"}`
	}
	s := goStr(r)
	if m.free != 0 {
		syscall.SyscallN(m.free, r)
	}
	return s
}

// shutdownModule кличе backend_shutdown перед вивантаженням DLL.
func (m *dllModule) shutdownModule() {
	if m != nil && m.shutdown != 0 {
		syscall.SyscallN(m.shutdown)
	}
}

// allocCString виділяє пам'ять під NUL-завершений рядок (VirtualAlloc) для значень.
func allocCString(s string) uintptr {
	b := append([]byte(s), 0)
	mem, err := windows.VirtualAlloc(0, uintptr(len(b)), memCommit|memReserve, pageReadWrite)
	if err != nil {
		return 0
	}
	dst := unsafe.Slice((*byte)(foreignPtr(mem)), len(b))
	copy(dst, b)
	return mem
}

// freeCString звільняє пам'ять, виділену allocCString (VirtualFree).
func freeCString(p uintptr) {
	if p != 0 {
		_ = windows.VirtualFree(p, 0, memRelease)
	}
}

// Layout ідентичний C-структурі на amd64.
type bridgeCallbacksC struct {
	structVersion    uint32
	_pad             uint32
	emit             uintptr
	windowCreate     uintptr
	windowOp         uintptr
	windowSetSize    uintptr
	windowGetSize    uintptr
	windowIsVisible  uintptr
	traySet          uintptr
	trayDestroy      uintptr
	dialogOpenFile   uintptr
	browserOpenURL   uintptr
	appQuit          uintptr
	freeString       uintptr
	dialogOpenFiles  uintptr
	dialogSaveFile   uintptr
	windowSetMinSize uintptr
	phaseComplete    uintptr
	runUpdater       uintptr
}

var bridgeCB bridgeCallbacksC

// initCallbacks заповнює структуру колбеків (викликається один раз у main).
func initCallbacks() {
	bridgeCB = bridgeCallbacksC{
		structVersion:    2,
		emit:             syscall.NewCallback(cbEmit),
		windowCreate:     syscall.NewCallback(cbWindowCreate),
		windowOp:         syscall.NewCallback(cbWindowOp),
		windowSetSize:    syscall.NewCallback(cbWindowSetSize),
		windowGetSize:    syscall.NewCallback(cbWindowGetSize),
		windowIsVisible:  syscall.NewCallback(cbWindowIsVisible),
		traySet:          syscall.NewCallback(cbTraySet),
		trayDestroy:      syscall.NewCallback(cbTrayDestroy),
		dialogOpenFile:   syscall.NewCallback(cbDialogOpenFile),
		browserOpenURL:   syscall.NewCallback(cbBrowserOpenURL),
		appQuit:          syscall.NewCallback(cbAppQuit),
		freeString:       syscall.NewCallback(cbFreeString),
		dialogOpenFiles:  syscall.NewCallback(cbDialogOpenFiles),
		dialogSaveFile:   syscall.NewCallback(cbDialogSaveFile),
		windowSetMinSize: syscall.NewCallback(cbWindowSetMinSize),
		phaseComplete:    syscall.NewCallback(cbPhaseComplete),
		runUpdater:       syscall.NewCallback(cbRunUpdater),
	}
}

const (
	memCommit     = 0x1000
	memReserve    = 0x2000
	memRelease    = 0x8000
	pageReadWrite = 0x04
)
