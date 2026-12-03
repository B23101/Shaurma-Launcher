//go:build !windows

package main

import "syscall"

// hiddenProcAttr — nil на не-Windows (пара до procattr_windows.go).
func hiddenProcAttr() *syscall.SysProcAttr { return nil }
