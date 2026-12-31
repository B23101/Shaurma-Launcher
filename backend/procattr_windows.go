//go:build windows

package main

import "syscall"

// hiddenProcAttr — запуск консольних програм без зайвого чорного вікна.
func hiddenProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}
