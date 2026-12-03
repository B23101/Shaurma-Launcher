//go:build !linux

package main

// app_identity_other.go — ім'я застосунку для application.New на Windows/macOS.
func appOptionsName() string {
	return launcherDisplayNameShaurma
}
