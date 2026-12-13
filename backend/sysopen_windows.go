//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// openFileDefault opens a file through the native association without cmd.exe.
func openFileDefault(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// openDirInExplorer opens a folder in Explorer through ShellExecute, so the path is not re-parsed as a command line
// (explorer.exe falls back to "Documents" when it cannot parse its argument).
func openDirInExplorer(dir string) error {
	return openFileDefault(filepath.Clean(dir))
}

// revealInExplorer opens Explorer with the file selected. Go would quote the whole "/select,<path>" argument when the
// path has spaces, and explorer.exe then opens "Documents", so the command line is passed as explorer expects it.
func revealInExplorer(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + filepath.Clean(path) + `"`}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
