//go:build linux

package main

import "os"

// linuxFallbackBackgroundHex — колір фолбека, коли вікно просило "transparent" без явного BackgroundHex.
const linuxFallbackBackgroundHex = "#0f0f0f"

// resolveWindowBackground: безрамкові вікна завжди прозорі, інакше кути не заокруглити.
// SHAURMA_SOLID_WINDOWS=1 повертає непрозорі вікна, якщо на якомусь драйвері прозорість глючить.
func resolveWindowBackground(frameless bool, background, backgroundHex string) (string, string) {
	if frameless && os.Getenv("SHAURMA_SOLID_WINDOWS") != "1" {
		return "transparent", ""
	}
	if background == "solid" {
		return background, backgroundHex
	}
	if backgroundHex == "" {
		backgroundHex = linuxFallbackBackgroundHex
	}
	return "solid", backgroundHex
}

// pageRoundsCorners — на Linux системної рамки в безрамкових вікон немає, вимикати нічого.
func pageRoundsCorners() bool { return false }
