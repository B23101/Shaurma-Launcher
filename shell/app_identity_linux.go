//go:build linux

package main

// app_identity_linux.go — ім'я застосунку для application.New на Linux.
func appOptionsName() string {
	if currentChannel() == "base" {
		return linuxAppIDTokenBase
	}
	return linuxAppIDTokenShaurma
}
