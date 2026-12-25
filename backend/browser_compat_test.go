package main

import (
	"shaurma-launcher-backend/internal/catalog"
	"testing"

	"shaurma-launcher-backend/internal/custompack"
)

// TestGetBrowserCompatiblePacksUnconfirmedOnCurseForgeError: якщо CurseForge не відповів, сумісність позначається непідтвердженою.
func TestGetBrowserCompatiblePacksUnconfirmedOnCurseForgeError(t *testing.T) {
	custompack.SetUserCurseForgeAPIKey("")
	t.Cleanup(func() { custompack.SetUserCurseForgeAPIKey("") })

	dir := t.TempDir()
	a, _ := newTestApp(t, dir, "fabric-pack", "1.20.1", struct{ Loader, Version string }{"fabric", "0.15.11"})

	packs := a.GetBrowserCompatiblePacks("curseforge", "123456", "mod", "mods", "")
	if len(packs) != 1 {
		t.Fatalf("GetBrowserCompatiblePacks() повернув %d збірок, хотіли 1 (непідтверджену), список: %+v", len(packs), packs)
	}
	if !packs[0].Unconfirmed {
		t.Fatalf("packs[0].Unconfirmed = false, хотіли true (перевірку не вдалось виконати — немає API-ключа)")
	}
	if packs[0].PackID != "fabric-pack" {
		t.Fatalf("packs[0].PackID = %q, хотіли fabric-pack", packs[0].PackID)
	}
}

// TestGetBrowserCompatiblePacksSkipsVanillaForMods: для модів ванільні збірки пропускаються.
func TestGetBrowserCompatiblePacksSkipsVanillaForMods(t *testing.T) {
	custompack.SetUserCurseForgeAPIKey("")
	t.Cleanup(func() { custompack.SetUserCurseForgeAPIKey("") })

	dir := t.TempDir()
	a, _ := newTestApp(t, dir, "vanilla-pack", "1.20.1")

	packs := a.GetBrowserCompatiblePacks("curseforge", "123456", "mod", "mods", "")
	if len(packs) != 0 {
		t.Fatalf("GetBrowserCompatiblePacks() для ванільної збірки+мода = %+v, хотіли порожній список", packs)
	}
}

func TestBrowserCatalogInstallChannel(t *testing.T) {
	versions := []catalog.Version{
		{ID: "alpha", VersionType: "alpha", DatePublished: "2026-11-24T12:00:00Z"},
		{ID: "stable", VersionType: "release", DatePublished: "2026-11-24T10:00:00Z"},
		{ID: "beta", VersionType: "beta", DatePublished: "2026-11-24T11:00:00Z"},
	}
	for channel, want := range map[string]string{"": "stable", "release": "stable", "beta": "beta", "alpha": "alpha"} {
		version := catalog.PickInstallVersion(versions, channel)
		if version == nil || version.ID != want {
			t.Errorf("channel %q: got %+v, want %q", channel, version, want)
		}
	}
	if version := catalog.PickInstallVersion(versions[:1], "beta"); version != nil {
		t.Errorf("beta channel selected an alpha version: %+v", version)
	}
}
