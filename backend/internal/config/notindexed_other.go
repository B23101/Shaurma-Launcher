//go:build !windows

package config

// MarkNotIndexed — no-op на Linux/macOS.
func MarkNotIndexed(dir string) {}
