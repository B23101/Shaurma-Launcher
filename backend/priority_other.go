//go:build !windows

package main

// applyCPUPriority діє лише у Windows.
func applyCPUPriority(cpuPriority) {}
