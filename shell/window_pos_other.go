//go:build !linux

package main

// window_pos_other.go — на Windows/macOS клієнт завжди може читати й задавати позицію власного вікна.
func windowPositioningSupported() bool { return true }
