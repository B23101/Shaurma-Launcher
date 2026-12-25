//go:build flatpake2e

package core

// Ручна перевірка оновлення Flatpak у справжній пісочниці (WSL або Linux), без сервера оновлень:
//
//	CGO_ENABLED=0 GOOS=linux go test -tags flatpake2e -c -o core-e2e.test ./internal/core
//	cp core-e2e.test ShaurmaLauncher-new.flatpak ~/.var/app/com.shaurma.Launcher/
//	flatpak run --command=$HOME/.var/app/com.shaurma.Launcher/core-e2e.test com.shaurma.Launcher \
//	    -test.run TestFlatpakE2E -test.v   # SHAURMA_E2E_BUNDLE і SHAURMA_E2E_VERSION — через --env=
//
// Тест ставить пакет так само, як оновлювач (flatpak-spawn --host), перевіряє версію нового
// розгортання і перезапускає лаунчер. Нова копія на старті підтверджує маркер (update.log).

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"shrm-updater-backend/internal/download"
	"shrm-updater-backend/internal/manifest"
)

func TestFlatpakE2E(t *testing.T) {
	bundle, want := os.Getenv("SHAURMA_E2E_BUNDLE"), os.Getenv("SHAURMA_E2E_VERSION")
	if bundle == "" || want == "" || !runningInFlatpak() {
		t.Skip("лише всередині Flatpak з SHAURMA_E2E_BUNDLE і SHAURMA_E2E_VERSION")
	}
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "ShaurmLauncher")
	running := runningFlatpakVersion()
	t.Logf("працює %s, ставимо %s", running, want)
	if os.Getenv("SHAURMA_E2E_NO_RELAUNCH") != "" {
		info, got, err := installFlatpakBundle(context.Background(), dir, bundle, want)
		t.Logf("scope=%s встановлено=%q err=%v", info.scope(), got, err)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	dl := []download.DownloadedComponent{{Component: manifest.Component{Path: "ShaurmaLauncher.flatpak"}, TempPath: bundle}}
	msg := applyFlatpakUpdate(context.Background(), dir, dl, want, running, Callbacks{Lang: "en"}, nil)
	t.Fatalf("оновлення не відбулося: %s", msg)
}
