//go:build !windows

package main

// bringWindowToFront — no-op на не-Windows (пара до focus_windows.go).
func bringWindowToFront() {}
