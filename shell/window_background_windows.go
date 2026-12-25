//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/w32"

const windows11Build = 22000

// pageRoundsCorners — Windows 10 не заокруглює вікон, тож кути вікна обрізає сторінка
// (frontend/src/lib/ui/windowCorners.ts). Системна рамка для цього вимикається, інакше в кутах видно її квадрат.
func pageRoundsCorners() bool { return !w32.IsWindowsVersionAtLeast(10, 0, windows11Build) }

func resolveWindowBackground(_ bool, background, backgroundHex string) (string, string) {
	return background, backgroundHex
}
