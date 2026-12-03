package core

import (
	"os"
	"path/filepath"
	"strings"

	"shrm-updater-backend/internal/manifest"
)

// flatpakInfoPath — маркер, який створює сам flatpak у контейнері (не застосунок).
const flatpakInfoPath = "/.flatpak-info"

// runningInFlatpak — чи процес виконується всередині Flatpak-пісочниці.
func runningInFlatpak() bool {
	_, err := os.Stat(flatpakInfoPath)
	return err == nil
}

// dropFlatpakShellComponent прибирає зі списку компонентів сам shell, якщо апдейтер працює у Flatpak.
func dropFlatpakShellComponent(list []manifest.Component, ch Channel) []manifest.Component {
	if !runningInFlatpak() {
		return list
	}
	return dropComponentByBaseName(list, launcherExeName(ch))
}

func dropComponentByBaseName(list []manifest.Component, base string) []manifest.Component {
	if len(list) == 0 || base == "" {
		return list
	}
	want := strings.ToLower(base)
	out := make([]manifest.Component, 0, len(list))
	for _, c := range list {
		if strings.ToLower(filepath.Base(filepath.FromSlash(c.Path))) == want {
			continue
		}
		out = append(out, c)
	}
	return out
}
