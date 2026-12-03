//go:build linux

package main

// linuxFallbackBackgroundHex — колір фолбека, коли вікно просило "transparent" без явного BackgroundHex.
const linuxFallbackBackgroundHex = "#0f0f0f"

func resolveWindowBackground(background, backgroundHex string) (string, string) {
	if background == "solid" {
		return background, backgroundHex
	}
	if backgroundHex == "" {
		backgroundHex = linuxFallbackBackgroundHex
	}
	return "solid", backgroundHex
}
