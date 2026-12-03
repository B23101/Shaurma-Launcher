package main

import "runtime"

// backendLibraryName — ім'я файлу backend-модуля для поточної ОС.
func backendLibraryName() string {
	if runtime.GOOS == "windows" {
		return "backend.dll"
	}
	return "backend.so"
}

// updaterLibraryName — ім'я файлу updater-модуля для поточної ОС.
func updaterLibraryName() string {
	if runtime.GOOS == "windows" {
		return "updater.dll"
	}
	return "updater.so"
}

// installerName — ім'я встановлювача лаунчера для поточної ОС.
func installerName() string {
	if runtime.GOOS == "windows" {
		return "setup.exe"
	}
	return "встановлювач лаунчера для Linux"
}

// platformSegment — сегмент шляху URL для запитів до CDN, що залежить від ОС.
func platformSegment() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	return runtime.GOOS + "/"
}

// logsDirHint — текстова підказка шляху до логів лаунчера для повідомлень про фатальну помилку (showFatalError).
func logsDirHint() string {
	if runtime.GOOS == "windows" {
		return `%APPDATA%\.shaurm\logs`
	}
	return "~/.shaurm/logs"
}
