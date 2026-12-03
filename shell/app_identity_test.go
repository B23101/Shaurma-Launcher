package main

import (
	"runtime"
	"testing"
)

func TestWailsSanitizeAppName(t *testing.T) {
	cases := map[string]string{
		"Shaurma Launcher":     "shaurma_launcher",
		"Shaurma Launcher Alt": "shaurma_launcher_alt",
		"  Shaurma  ":          "shaurma",
		"2 Fast":               "2_fast",
		"":                     "wailsapp",
		"---":                  "---",
		"a.b/c":                "a_b_c",
	}
	for in, want := range cases {
		if got := wailsSanitizeAppName(in); got != want {
			t.Errorf("wailsSanitizeAppName(%q) = %q, очікували %q", in, got, want)
		}
	}
}

func TestLinuxAppIDMatchesPackaging(t *testing.T) {
	prev := editionChannel
	defer func() { editionChannel = prev }()

	cases := map[string]string{
		"shaurma": "org.wails.shaurma_launcher",
		"base":    "org.wails.shaurma_launcher_alt",
	}
	for edition, want := range cases {
		editionChannel = edition
		if got := linuxAppID(); got != want {
			t.Errorf("linuxAppID() для редакції %q = %q, очікували %q", edition, got, want)
		}
		if runtime.GOOS == "linux" {
			wantToken := linuxAppIDTokenShaurma
			if edition == "base" {
				wantToken = linuxAppIDTokenBase
			}
			if appOptionsName() != wantToken {
				t.Errorf("appOptionsName() = %q, очікували технічний токен %q", appOptionsName(), wantToken)
			}
		}
		if launcherDisplayName() != launcherDisplayNameShaurma {
			t.Errorf("launcherDisplayName() = %q, має бути однаковим для всіх редакцій: %q", launcherDisplayName(), launcherDisplayNameShaurma)
		}
	}
}
