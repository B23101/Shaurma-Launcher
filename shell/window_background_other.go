//go:build !linux

package main

// resolveWindowBackground — на не-Linux платформах (Windows) поведінка не змінюється.
func resolveWindowBackground(background, backgroundHex string) (string, string) {
	return background, backgroundHex
}
