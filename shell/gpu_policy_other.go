//go:build !linux

package main

// noWorkingGpu — поза Linux завжди false.
func noWorkingGpu() bool { return false }
