//go:build !windows

package main

// setTaskbarOverlay — no-op поза Windows; true = «нічого повторювати».
func setTaskbarOverlay(n int) bool { return true }
