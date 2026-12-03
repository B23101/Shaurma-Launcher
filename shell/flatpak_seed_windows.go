//go:build windows

package main

// flatpak_seed_windows.go — Flatpak існує лише на Linux, тому на Windows це просто no-op.
func seedFromFlatpakIfNeeded() {}
