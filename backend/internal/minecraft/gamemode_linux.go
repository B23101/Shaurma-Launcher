//go:build linux

package minecraft

import (
	"errors"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

// inFlatpak — чи лаунчер працює в пісочниці Flatpak (тоді GameMode доступний лише через портал).
func inFlatpak() bool {
	if os.Getenv("FLATPAK_ID") != "" {
		return true
	}
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

// gameModeCall викликає RegisterGame/UnregisterGame у Feral GameMode (напряму або через портал Flatpak).
func gameModeCall(method string, pid int) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("сесійна шина D-Bus недоступна: %w", err)
	}
	defer conn.Close()

	dest, path, iface := "com.feralinteractive.GameMode", dbus.ObjectPath("/com/feralinteractive/GameMode"), "com.feralinteractive.GameMode"
	if inFlatpak() {
		dest, path, iface = "org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop", "org.freedesktop.portal.GameMode"
	}
	var res int32
	if err := conn.Object(dest, path).Call(iface+"."+method, 0, int32(pid)).Store(&res); err != nil {
		return fmt.Errorf("GameMode недоступний (встановіть gamemode): %w", err)
	}
	if res != 0 {
		return errors.New("GameMode відхилив запит")
	}
	return nil
}

func registerGameMode(pid int) error   { return gameModeCall("RegisterGame", pid) }
func unregisterGameMode(pid int) error { return gameModeCall("UnregisterGame", pid) }
