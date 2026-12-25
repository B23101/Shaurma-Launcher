//go:build integration

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/mods"
)

// Живі Modrinth і CurseForge: встановлення у збірки, залежності, заміна версій і впізнавання модів.

func livePack(t *testing.T, mc, loader string) (*App, string) {
	t.Helper()
	a, _ := newTestApp(t, t.TempDir(), "pack", mc, struct{ Loader, Version string }{loader, "1"})
	a.modrinth, a.modMgr = api.NewModrinthClient(), mods.NewManager()
	return a, a.gameDir("pack")
}

func packFiles(base, dir string) []string {
	var out []string
	entries, _ := os.ReadDir(filepath.Join(base, dir))
	for _, e := range entries {
		out = append(out, strings.ToLower(e.Name()))
	}
	return out
}

func TestLivePackFabric(t *testing.T) {
	a, base := livePack(t, "1.21.1", "fabric")
	const fabricAPI, iris, modmenu = "P7dR8mSH", "YL57xq9U", "mOgUt4GM"
	versions, err := a.GetBrowserPackVersions("pack", "modrinth", fabricAPI, "mod", "1.21.1", "fabric")
	if err != nil || len(versions) < 2 {
		t.Fatal(err)
	}
	if _, err := a.InstallBrowserContentVersion("pack", "modrinth", fabricAPI, versions[len(versions)-1].ID, "mods", false); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{modmenu, iris} {
		r, err := a.InstallBrowserContentVersion("pack", "modrinth", id, "", "mods", false)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(r.Message)
	}
	list := packFiles(base, "mods")
	if count(list, "fabric-api") != 1 || count(list, "sodium") != 1 || count(list, "iris") != 1 {
		t.Errorf("після встановлення: %v", list)
	}
	if _, err := a.InstallBrowserContentVersion("pack", "modrinth", fabricAPI, versions[0].ID, "mods", true); err != nil {
		t.Fatal(err)
	}
	if list = packFiles(base, "mods"); count(list, "fabric-api") != 1 {
		t.Errorf("після оновлення Fabric API: %v", list)
	}
}

// Ресурспаку потрібні моди: беремо збірку саме для лоадера, а у ванільну збірку модів не додаємо.
func TestLivePackResourcepackDeps(t *testing.T) {
	const freshAnimations = "50dA9Sha"
	a, base := livePack(t, "1.21.1", "neoforge")
	r, err := a.InstallBrowserContentVersion("pack", "modrinth", freshAnimations, "", "resourcepacks", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.Message, packFiles(base, "mods"))
	for _, f := range packFiles(base, "mods") {
		if strings.Contains(f, "fabric") && !strings.Contains(f, "neoforge") {
			t.Errorf("у збірку NeoForge потрапив мод Fabric: %s", f)
		}
	}
	// Доповнення до ресурспаку тягне сам ресурспак, і не в теку модів.
	if r, err := a.InstallBrowserContentVersion("pack", "modrinth", "fresh-animations-extensions", "", "resourcepacks", false); err != nil {
		t.Error(err)
	} else {
		t.Log(r.Message, packFiles(base, "resourcepacks"), packFiles(base, "mods"))
	}
	v, vbase := livePack(t, "1.21.1", "vanilla")
	if _, err := v.InstallBrowserContentVersion("pack", "modrinth", freshAnimations, "", "resourcepacks", false); err != nil {
		t.Fatal(err)
	}
	if list := packFiles(vbase, "mods"); len(list) != 0 {
		t.Errorf("моди у ванільній збірці: %v", list)
	}
	if _, err := v.InstallBrowserContentVersion("pack", "modrinth", "AANobbMI", "", "mods", false); err == nil {
		t.Error("мод поставився у ванільну збірку")
	}
}

func TestLivePackQuilt(t *testing.T) {
	a, base := livePack(t, "1.20.1", "quilt")
	if _, err := a.InstallBrowserContentVersion("pack", "modrinth", "mOgUt4GM", "", "mods", false); err != nil {
		t.Fatal(err)
	}
	if list := packFiles(base, "mods"); count(list, "modmenu") != 1 {
		t.Errorf("Mod Menu (Fabric) на Quilt: %v", list)
	}
}

// Мод, якого немає на Modrinth: впізнається за відбитком CurseForge, має оновлення й сторінку.
func TestLivePackCurseForge(t *testing.T) {
	a, base := livePack(t, "1.20.1", "forge")
	const jei = "238222"
	versions, err := a.GetBrowserPackVersions("pack", "curseforge", jei, "mod", "1.20.1", "forge")
	if err != nil || len(versions) < 2 {
		t.Skipf("CurseForge недоступний: %v", err)
	}
	for i, id := range []string{versions[len(versions)-1].ID, versions[0].ID} {
		if _, err := a.InstallBrowserContentVersion("pack", "curseforge", jei, id, "mods", i > 0); err != nil {
			t.Fatal(err)
		}
	}
	list := packFiles(base, "mods")
	if count(list, "jei") != 1 {
		t.Fatalf("після оновлення: %v", list)
	}
}

// SHAURMA_LIVE_MODS — тека з теками mods справжніх збірок (копіями): звіт, що впізнається.
func TestLiveIdentify(t *testing.T) {
	root := os.Getenv("SHAURMA_LIVE_MODS")
	if root == "" {
		t.Skip("SHAURMA_LIVE_MODS не задано")
	}
	mc, loader := os.Getenv("SHAURMA_LIVE_MC"), os.Getenv("SHAURMA_LIVE_LOADER")
	a, base := livePack(t, mc, loader)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(base, "mods"), 0755)
	for _, e := range entries {
		if err := os.Link(filepath.Join(root, e.Name()), filepath.Join(base, "mods", e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	bySource, updates := map[string]int{}, 0
	for _, m := range a.CheckModUpdates("pack", mc, loader) {
		bySource[m.Source]++
		if m.HasUpdate {
			updates++
		}
		if m.ProjectID == "" {
			ref, err := a.GetModProjectRef("pack", m.FileName, mc, loader)
			t.Logf("не впізнано: %s (%s) %v %v", m.FileName, m.ID, ref, err)
		}
	}
	t.Logf("усього %d, за джерелом %v, оновлень %d", len(entries), bySource, updates)
}

// Sinytra Connector: мод лише для Fabric видно, пропонується й ставиться у збірку NeoForge без звичайного Fabric API.
func TestLivePackConnector(t *testing.T) {
	a, base := livePack(t, "1.21.1", "neoforge")
	const connector, modmenu = "u58R1TMW", "mOgUt4GM"
	if _, err := a.InstallBrowserContentVersion("pack", "modrinth", modmenu, "", "mods", false); err == nil {
		t.Error("без Connector мод Fabric не має ставитись")
	}
	r, err := a.InstallBrowserContentVersion("pack", "modrinth", connector, "", "mods", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.Message)
	if packs := a.GetBrowserCompatiblePacks("modrinth", modmenu, "mod", "mods", ""); len(packs) != 1 || packs[0].Unconfirmed {
		t.Errorf("збірку з Connector не запропоновано: %+v", packs)
	}
	if r, err = a.InstallBrowserContentVersion("pack", "modrinth", modmenu, "", "mods", false); err != nil {
		t.Fatal(err)
	}
	t.Log(r.Message)
	list := packFiles(base, "mods")
	if count(list, "modmenu") != 1 || count(list, "fabric-api") != 0 {
		t.Errorf("моди: %v", list)
	}
	t.Log(list)
}
