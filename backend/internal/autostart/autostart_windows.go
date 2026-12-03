//go:build windows

// Package autostart — «Запускати при старті системи» (налаштування лаунчера).
package autostart

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "ShaurmLauncher"
)

// Set вмикає або вимикає автозапуск лаунчера з Windows.
func Set(enabled bool, exePath string, args ...string) error {
	if exePath == "" {
		return nil
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("autostart key: %w", err)
	}
	defer k.Close()

	if !enabled {
		_ = k.DeleteValue(valueName)
		return nil
	}
	if err := k.SetStringValue(valueName, quotedCommand(exePath, args)); err != nil {
		return fmt.Errorf("autostart value: %w", err)
	}
	return nil
}

// IsEnabled повертає поточний стан запису в реєстрі.
func IsEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(valueName)
	return err == nil
}
