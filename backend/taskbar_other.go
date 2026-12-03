//go:build !windows

package main

// updateTaskbarProgress — no-op на не-Windows платформах.
func updateTaskbarProgress(percent int, state taskbarState) {}
