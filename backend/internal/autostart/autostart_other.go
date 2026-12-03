//go:build !windows && !linux

// autostart_other.go.
package autostart

func Set(enabled bool, exePath string, args ...string) error { return nil }
func IsEnabled() bool                                        { return false }
