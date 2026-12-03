//go:build windows

package main

import "syscall"

// hiddenProcAttr — SysProcAttr для запуску дочірніх консольних процесів.
func hiddenProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}
