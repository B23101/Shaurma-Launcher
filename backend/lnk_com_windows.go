//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidShellLink  = comGUID{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = comGUID{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = comGUID{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	rpcEChangedMode         = 0x80010106
)

// Індекси методів у vtable (IUnknown: 0..2).
const (
	vtRelease            = 2
	vtQueryInterface     = 0
	vtShellGetPath       = 3
	vtShellGetArgs       = 10
	vtPersistFileLoad    = 5
	vtShellSetDesc       = 7
	vtShellSetWorkDir    = 9
	vtShellSetArgs       = 11
	vtShellSetIconLoc    = 17
	vtShellSetPath       = 20
	vtPersistFileSave    = 6
	ptrSize              = unsafe.Sizeof(uintptr(0))
	hresultFailureSignal = 0x80000000
)

// readWord читає машинне слово за адресою з памʼяті COM (поза купою Go).
func readWord(addr uintptr) uintptr { return **(**uintptr)(unsafe.Pointer(&addr)) }

// comCall викликає метод idx COM-об'єкта obj (перший аргумент — this).
func comCall(obj uintptr, idx uintptr, args ...uintptr) uintptr {
	vtbl := readWord(obj)
	fn := readWord(vtbl + idx*ptrSize)
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func hrFailed(hr uintptr) bool { return uint32(hr)&hresultFailureSignal != 0 }

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, vtRelease)
	}
}

// splitIconLocation розбирає "path,index" (формат WScript IconLocation).
func splitIconLocation(loc string) (string, int) {
	if i := strings.LastIndex(loc, ","); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(loc[i+1:])); err == nil {
			return loc[:i], n
		}
	}
	return loc, 0
}

// createShellLink створює .lnk (UTF-16 шляхи, WinAPI).
func createShellLink(lnkPath, exePath, args, workingDir, iconLocation, description string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	switch {
	case uint32(hr) == rpcEChangedMode:
	case hrFailed(hr):
		return fmt.Errorf("CoInitializeEx: 0x%08X", uint32(hr))
	default:
		defer procCoUninitialize.Call()
	}

	var psl uintptr
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&psl)))
	if hrFailed(hr) || psl == 0 {
		return fmt.Errorf("CoCreateInstance(ShellLink): 0x%08X", uint32(hr))
	}
	defer comRelease(psl)

	var strs [5]*uint16
	for n, v := range []string{exePath, args, workingDir, description, lnkPath} {
		p, err := syscall.UTF16PtrFromString(v)
		if err != nil {
			return fmt.Errorf("createShellLink: %w", err)
		}
		strs[n] = p
	}
	iconPath, iconIdx := splitIconLocation(iconLocation)
	var iconPtr *uint16
	if iconPath != "" {
		p, err := syscall.UTF16PtrFromString(iconPath)
		if err != nil {
			return fmt.Errorf("createShellLink: %w", err)
		}
		iconPtr = p
	}
	defer runtime.KeepAlive(strs)
	defer runtime.KeepAlive(iconPtr)

	check := func(what string, hr uintptr) error {
		if hrFailed(hr) {
			return fmt.Errorf("%s: 0x%08X", what, uint32(hr))
		}
		return nil
	}
	if err := check("SetPath", comCall(psl, vtShellSetPath, uintptr(unsafe.Pointer(strs[0])))); err != nil {
		return err
	}
	if err := check("SetArguments", comCall(psl, vtShellSetArgs, uintptr(unsafe.Pointer(strs[1])))); err != nil {
		return err
	}
	if err := check("SetWorkingDirectory", comCall(psl, vtShellSetWorkDir, uintptr(unsafe.Pointer(strs[2])))); err != nil {
		return err
	}
	if err := check("SetDescription", comCall(psl, vtShellSetDesc, uintptr(unsafe.Pointer(strs[3])))); err != nil {
		return err
	}
	if iconPtr != nil {
		if err := check("SetIconLocation", comCall(psl, vtShellSetIconLoc, uintptr(unsafe.Pointer(iconPtr)), uintptr(iconIdx))); err != nil {
			return err
		}
	}

	var ppf uintptr
	if err := check("QueryInterface(IPersistFile)",
		comCall(psl, vtQueryInterface, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&ppf)))); err != nil {
		return err
	}
	defer comRelease(ppf)
	return check("IPersistFile.Save", comCall(ppf, vtPersistFileSave, uintptr(unsafe.Pointer(strs[4])), 1))
}

// readShellLink читає .lnk: повертає цільовий exe і аргументи.
func readShellLink(lnkPath string) (target, args string, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	switch {
	case uint32(hr) == rpcEChangedMode:
	case hrFailed(hr):
		return "", "", fmt.Errorf("CoInitializeEx: 0x%08X", uint32(hr))
	default:
		defer procCoUninitialize.Call()
	}

	var psl uintptr
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&psl)))
	if hrFailed(hr) || psl == 0 {
		return "", "", fmt.Errorf("CoCreateInstance(ShellLink): 0x%08X", uint32(hr))
	}
	defer comRelease(psl)

	var ppf uintptr
	if hr := comCall(psl, vtQueryInterface, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&ppf))); hrFailed(hr) {
		return "", "", fmt.Errorf("QueryInterface(IPersistFile): 0x%08X", uint32(hr))
	}
	defer comRelease(ppf)

	pp, perr := syscall.UTF16PtrFromString(lnkPath)
	if perr != nil {
		return "", "", perr
	}
	if hr := comCall(ppf, vtPersistFileLoad, uintptr(unsafe.Pointer(pp)), 0); hrFailed(hr) {
		return "", "", fmt.Errorf("IPersistFile.Load: 0x%08X", uint32(hr))
	}
	runtime.KeepAlive(pp)

	const bufLen = 32768
	pathBuf := make([]uint16, bufLen)
	if hr := comCall(psl, vtShellGetPath, uintptr(unsafe.Pointer(&pathBuf[0])), bufLen, 0, 0); hrFailed(hr) {
		return "", "", fmt.Errorf("GetPath: 0x%08X", uint32(hr))
	}
	argBuf := make([]uint16, bufLen)
	if hr := comCall(psl, vtShellGetArgs, uintptr(unsafe.Pointer(&argBuf[0])), bufLen); hrFailed(hr) {
		return "", "", fmt.Errorf("GetArguments: 0x%08X", uint32(hr))
	}
	return syscall.UTF16ToString(pathBuf), syscall.UTF16ToString(argBuf), nil
}
