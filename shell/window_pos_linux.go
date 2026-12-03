//go:build linux

package main

import (
	"os"
	"strings"
)

// window_pos_linux.go — чи можна на цьому дисплей-сервері читати/задавати абсолютну позицію власного вікна.
func windowPositioningSupported() bool {
	if strings.EqualFold(os.Getenv("GDK_BACKEND"), "x11") {
		return true
	}
	if strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") == ""
}
