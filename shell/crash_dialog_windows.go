//go:build windows

package main

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func showStartupCrashDialog(stack string) {
	msg, _ := windows.UTF16PtrFromString(fmt.Sprintf(
		"Shaurm Launcher crashed during startup:\n\n%v\n\nCheck logs: %%APPDATA%%\\.shaurm\\logs", stack))
	title, _ := windows.UTF16PtrFromString("Shaurm Launcher — error")
	windows.MessageBox(0, msg, title, windows.MB_OK|windows.MB_ICONERROR)
}
