package main

import (
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/custompack"
	syncengine "shaurma-launcher-backend/internal/sync"
)

// Ресурспаки й шейдери ставляться у завантажену шаурма-збірку без білого списку, моди — лише дозволені.
func TestShaurmaPackAcceptsLooksButNotForeignMods(t *testing.T) {
	custompack.SetUserCurseForgeAPIKey("")
	a, _ := newTestApp(t, t.TempDir(), "own", "1.12.2")
	a.packs = fakePacks{entry: api.PackIndexEntry{ID: "zombie", Name: "ZombieCraft", MCVersion: "1.20.1", LoaderType: "forge"}}

	find := func(kind, dir string) (found bool) {
		for _, p := range a.GetBrowserCompatiblePacks("curseforge", "123456", kind, dir, "") {
			found = found || p.PackID == "zombie"
		}
		return found
	}
	if find("shader", "shaderpacks") {
		t.Error("збірку ще не завантажено, а шейдер у неї вже пропонують")
	}
	if _, err := a.InstallBrowserContentVersion("zombie", "curseforge", "123456", "", "shaderpacks", false); err == nil || !strings.Contains(err.Error(), "завантаж") {
		t.Errorf("незавантажена збірка: %v", err)
	}
	if err := a.syncStateStore().Save(&syncengine.InstallState{PackID: "zombie", Stage: syncengine.StageComplete}); err != nil {
		t.Fatal(err)
	}
	if !find("shader", "shaderpacks") || !find("resourcepack", "resourcepacks") {
		t.Error("завантаженої збірки немає серед цілей")
	}
	if _, err := a.InstallBrowserContentVersion("zombie", "curseforge", "123456", "", "mods", false); err == nil || !strings.Contains(err.Error(), "білим списком") {
		t.Errorf("чужий мод: %v", err)
	}
}
