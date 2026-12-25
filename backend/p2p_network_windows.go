//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	errElevationDeclined = errors.New("elevation declined")
	errElevationPending  = errors.New("elevation pending")
	errElevationFailed   = errors.New("elevation failed")
)

func elevateP2PFirewall() error {
	switch err := runElevatedSelf("--p2p-firewall-repair"); {
	case errors.Is(err, errElevationDeclined):
		return errors.New("p2p_repair_declined")
	case errors.Is(err, errElevationPending):
		return errors.New("p2p_repair_pending")
	case errors.Is(err, errElevationFailed):
		return errors.New("p2p_repair_failed")
	default:
		return err
	}
}

// elevateSandboxSetup просить у Windows разовий дозвіл для пісочниці.
func elevateSandboxSetup(dirs []string) error {
	err := runElevatedSelf(windows.ComposeCommandLine(append([]string{"--sandbox-setup"}, dirs...)))
	if errors.Is(err, errElevationDeclined) {
		return errSandboxDeclined
	}
	if err != nil {
		return fmt.Errorf("не вдалося налаштувати пісочницю: %w", err)
	}
	return nil
}

// runElevatedSelf запускає лаунчер від імені адміністратора з указаними аргументами й чекає на завершення.
// ShellExecuteEx retains a process handle so success means the helper finished.
func runElevatedSelf(params string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, _ := windows.UTF16PtrFromString(params)
	info := struct {
		Size       uint32
		Mask       uint32
		Window     windows.Handle
		Verb       *uint16
		File       *uint16
		Parameters *uint16
		Directory  *uint16
		Show       int32
		Instance   windows.Handle
		IDList     uintptr
		Class      *uint16
		ClassKey   windows.Handle
		HotKey     uint32
		Icon       windows.Handle
		Process    windows.Handle
	}{Mask: 0x40 | 0x100, Verb: verb, File: file, Parameters: args, Show: windows.SW_SHOWNORMAL}
	info.Size = uint32(unsafe.Sizeof(info))
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	ok, _, callErr := proc.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return errElevationDeclined
		}
		return errElevationFailed
	}
	if info.Process == 0 {
		return errElevationFailed
	}
	defer windows.CloseHandle(info.Process)
	result, err := windows.WaitForSingleObject(info.Process, 120000)
	if err != nil || result != windows.WAIT_OBJECT_0 {
		return errElevationPending
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.Process, &code); err != nil || code != 0 {
		return errElevationFailed
	}
	return nil
}

// openFirewallAllowedApps shows Control Panel's "Allow an app through Windows Firewall" page.
func openFirewallAllowedApps() error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString("control.exe")
	args, _ := windows.UTF16PtrFromString("/name Microsoft.WindowsFirewall /page pageConfigureApps")
	return windows.ShellExecute(0, verb, file, args, nil, windows.SW_SHOWNORMAL)
}
