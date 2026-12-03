//go:build !windows

package main

// guardGamePriority — no-op на не-Windows.
func guardGamePriority() {}

// restoreGamePriority — no-op на не-Windows.
func restoreGamePriority() {}
