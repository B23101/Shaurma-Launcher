package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	launcherDisplayNameShaurma = "Shaurma Launcher"

	linuxAppIDTokenShaurma = "Shaurma Launcher"
	linuxAppIDTokenBase    = "Shaurma Launcher Alt"
)

// launcherDisplayName — людяна назва застосунку, яку бачить користувач (заголовок вікна, трей, підписи).
func launcherDisplayName() string {
	return launcherDisplayNameShaurma
}

// linuxAppID — GTK application-id цього застосунку.
func linuxAppID() string {
	token := linuxAppIDTokenShaurma
	if currentChannel() == "base" {
		token = linuxAppIDTokenBase
	}
	return "org.wails." + wailsSanitizeAppName(token)
}

func wailsSanitizeAppName(name string) string {
	name = wailsInvalidAppNameChars.ReplaceAllString(name, "_")
	name = wailsLeadingDigits.ReplaceAllString(name, "_$0")
	for strings.Contains(name, "__") {
		name = strings.ReplaceAll(name, "__", "_")
	}
	name = strings.Trim(name, "_")
	if name == "" {
		name = "wailsapp"
	}
	return strings.ToLower(name)
}

var (
	wailsInvalidAppNameChars = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	wailsLeadingDigits       = regexp.MustCompile(`^[0-9]+`)
)

// exeBaseName — ім'я самого бінарника (ShaurmLauncher / ShaurmLauncherBase / shaurma-shell).
func exeBaseName() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	base := filepath.Base(exe)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return ""
	}
	return base
}
