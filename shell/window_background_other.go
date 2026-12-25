//go:build !linux && !windows

package main

func resolveWindowBackground(_ bool, background, backgroundHex string) (string, string) {
	return background, backgroundHex
}

func pageRoundsCorners() bool { return false }
