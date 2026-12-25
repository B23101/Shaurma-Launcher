//go:build integration

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/servers"
)

// Живі Modrinth і CurseForge: пошук, встановлення, залежності, заміна старої версії й оновлення для серверів і проксі.

func liveServer(t *testing.T, core, mc string) (*App, *servers.Server) {
	t.Helper()
	dir := t.TempDir()
	a, _ := newTestApp(t, dir, "pack", "1.21.1", struct{ Loader, Version string }{"fabric", "0.16.0"})
	a.modrinth, a.modMgr = api.NewModrinthClient(), mods.NewManager()
	if a.srvAPI == nil {
		a.srvAPI = servers.NewAPI(dir, nil, nil)
	}
	s := &servers.Server{ID: "s1", Name: "S", Dir: filepath.Join(dir, "srv"), Core: core, MCVersion: mc, Port: 25999}
	if err := a.srvAPI.Store().Save(s); err != nil {
		t.Fatal(err)
	}
	return a, s
}

func jars(s *servers.Server, dir string) []string {
	var out []string
	entries, _ := os.ReadDir(filepath.Join(s.Dir, dir))
	for _, e := range entries {
		out = append(out, strings.ToLower(e.Name()))
	}
	return out
}

func count(list []string, prefix string) (n int) {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

func hasProject(list []model.BrowserEntry, slug string) bool {
	return slices.ContainsFunc(list, func(e model.BrowserEntry) bool { return e.ID == slug })
}

func TestLiveSearchForServers(t *testing.T) {
	a, s := liveServer(t, "neoforge", "1.21.1")
	server := api.BrowserAdvancedFilters{ServerTarget: true}
	res := a.BrowserSearchModrinthFiltered("create", "mod", "1.21.1", "neoforge", "", false, false, false, 10, 0, s.ID, server)
	if res.ModrinthError != "" || !hasProject(res.Modrinth, "create") {
		t.Errorf("Create не знайдено для сервера NeoForge: %s %d", res.ModrinthError, len(res.Modrinth))
	}
	res = a.BrowserSearchModrinthFiltered("sodium", "mod", "1.21.1", "neoforge", "", false, false, false, 10, 0, s.ID, server)
	if hasProject(res.Modrinth, "sodium") {
		t.Error("Sodium (лише клієнт) показано для сервера")
	}
	dep := server
	dep.Dependencies = []api.BrowserDependencyFilter{{ID: "LNytGWDc"}}
	if res = a.BrowserSearchModrinthFiltered("", "mod", "1.21.1", "neoforge", "", false, false, false, 10, 0, s.ID, dep); res.ModrinthError != "" || len(res.Modrinth) == 0 {
		t.Errorf("фільтр залежностей для сервера: %s, %d", res.ModrinthError, len(res.Modrinth))
	}
	total := func(loader, pack string) int {
		return a.BrowserSearchModrinthFiltered("", "plugin", "1.21.1", loader, "", false, false, false, 5, 0, pack, api.BrowserAdvancedFilters{}).TotalHits
	}
	exact, purpur, velocity := total("purpur", ""), total("purpur", s.ID), total("velocity", s.ID)
	t.Logf("purpur точно %d, для сервера %d, velocity %d", exact, purpur, velocity)
	if purpur <= exact || velocity == 0 {
		t.Error("сімейство лоадерів не розширює пошук")
	}
}

func TestLivePurpurInstall(t *testing.T) {
	a, s := liveServer(t, "purpur", "1.21.1")
	const luckperms = "Vebnzrzj"
	versions, err := a.GetBrowserVersionSummaries("modrinth", luckperms, "plugin", "1.21.1", "purpur")
	if err != nil || len(versions) < 2 {
		t.Fatalf("версії LuckPerms: %d, %v", len(versions), err)
	}
	old, latest := versions[len(versions)-1], versions[0]
	for _, v := range []string{old.ID, latest.ID} {
		if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", luckperms, v, "plugins", v == latest.ID); err != nil {
			t.Fatal(err)
		}
		if got := a.GetServerBrowserInstalledMap(s.ID)[luckperms].VersionID; got != v {
			t.Errorf("мапа встановленого: %q, очікували %q", got, v)
		}
	}
	if list := jars(s, "plugins"); count(list, "luckperms") != 1 {
		t.Errorf("після оновлення: %v", list)
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", luckperms, latest.ID, "plugins", false); err == nil {
		t.Error("повторне встановлення має сказати, що плагін уже є")
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", luckperms, "nope", "plugins", false); err == nil {
		t.Error("чужа версія має бути відхилена")
	}
	// Проєкт і для модів, і для плагінів: вид підбирається за ядром.
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "9eGKb6K1", "", "mods", false); err != nil || count(jars(s, "plugins"), "voicechat") != 1 {
		t.Errorf("Simple Voice Chat на Purpur: %v %v", err, jars(s, "plugins"))
	}
	// Один із плагінів без позначки purpur.
	res := a.BrowserSearchModrinthFiltered("", "plugin", "1.21.1", "bukkit", "", false, false, false, 60, 0, "", api.BrowserAdvancedFilters{ExcludedLoaders: []string{"purpur", "paper"}})
	if len(res.Modrinth) == 0 {
		t.Fatal("немає прикладу плагіна лише для Bukkit/Spigot")
	}
	e := res.Modrinth[0]
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", e.ProjectID, "", "plugins", false); err != nil {
		t.Errorf("%s (лише Bukkit/Spigot) на Purpur: %v", e.Name, err)
	}
}

func TestLiveVelocityInstallAndUpdate(t *testing.T) {
	a, s := liveServer(t, "velocity", "")
	r, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "NpvuJQoq", "", "plugins", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.Message)
	list := jars(s, "plugins")
	if count(list, "viabackwards") != 1 || count(list, "viaversion") != 1 {
		t.Errorf("ViaBackwards має прийти з ViaVersion: %v", list)
	}
	versions, _ := a.GetBrowserVersionSummaries("modrinth", "Vebnzrzj", "plugin", "", "velocity")
	for _, v := range versions {
		if !slices.Contains(v.Loaders, "velocity") {
			t.Fatalf("на проксі пропонується збірка для %v", v.Loaders)
		}
	}
	old := versions[len(versions)-1]
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "Vebnzrzj", old.ID, "plugins", false); err != nil {
		t.Fatal(err)
	}
	target := modTargetServerPlugins + s.ID
	mc, loader := a.modTargetEnv(target)
	found := false
	for _, m := range a.CheckModUpdates(target, mc, loader) {
		if strings.HasPrefix(strings.ToLower(m.FileName), "luckperms") {
			found = m.HasUpdate && m.LatestURL != ""
		}
	}
	if !found {
		t.Error("оновлення плагіна на проксі не знайдено")
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "P7dR8mSH", "", "plugins", false); err == nil {
		t.Error("мод Fabric API не має ставитись на проксі")
	}
}

func TestLiveFabricInstall(t *testing.T) {
	a, s := liveServer(t, "fabric", "1.21.1")
	const fabricAPI, sodium, lithium = "P7dR8mSH", "AANobbMI", "gvQqBUqZ"
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", sodium, "", "mods", false); err == nil {
		t.Error("клієнтський мод поставився на сервер")
	}
	versions, err := a.GetBrowserVersionSummaries("modrinth", fabricAPI, "mod", "1.21.1", "fabric")
	if err != nil || len(versions) < 2 {
		t.Fatal(err)
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", fabricAPI, versions[len(versions)-1].ID, "mods", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", lithium, "", "mods", false); err != nil {
		t.Fatal(err)
	}
	// Farmer's Delight Refabricated потребує Fabric API: друга копія не потрібна.
	if r, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "7vxePowz", "", "mods", false); err != nil {
		t.Error(err)
	} else {
		t.Log(r.Message)
	}
	if list := jars(s, "mods"); count(list, "fabric-api") != 1 || len(list) < 3 {
		t.Errorf("моди: %v", list)
	}
}

func TestLiveCurseForgePlugin(t *testing.T) {
	a, s := liveServer(t, "paper", "1.21.1")
	res := a.BrowserSearchCurseForge("worldedit", "plugin", "1.21.1", "paper", "", "", 10, 0, s.ID)
	if res.CFDisabled || res.CFError != "" || len(res.CurseForge) == 0 {
		t.Skipf("CurseForge недоступний: %+v", res.CFError)
	}
	e := res.CurseForge[0]
	versions, err := a.GetBrowserVersionSummaries("curseforge", e.ProjectID, "plugin", "1.21.1", "paper")
	if err != nil || len(versions) == 0 {
		t.Fatalf("%s: %v", e.Name, err)
	}
	t.Logf("%s: %d файлів", e.Name, len(versions))
	for _, v := range []string{versions[len(versions)-1].ID, versions[0].ID} {
		if _, err := a.InstallServerBrowserVersion(s.ID, "curseforge", e.ProjectID, v, "plugins", true); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.GetServerBrowserInstalledMap(s.ID)[e.ProjectID]; got.Source != "curseforge" || got.VersionID != versions[0].ID {
		t.Errorf("встановлений плагін CurseForge не впізнано: %+v", got)
	}
	if list := jars(s, "plugins"); len(list) != 1 {
		t.Errorf("після оновлення: %v", list)
	}
}

// Працюючий сервер: новий плагін можна додати, а замінити встановлений — ні, і файли лишаються як були.
func TestLiveRunningServer(t *testing.T) {
	a, s := liveServer(t, "velocity", "")
	s.JavaMajor, s.RAMMB, s.JvmArgs = 25, 512, "-Xmx512M"
	if err := a.srvAPI.Store().Save(s); err != nil {
		t.Fatal(err)
	}
	versions, err := a.GetBrowserVersionSummaries("modrinth", "Vebnzrzj", "plugin", "", "velocity")
	if err != nil || len(versions) < 2 {
		t.Fatal(err)
	}
	if _, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "Vebnzrzj", versions[1].ID, "plugins", false); err != nil {
		t.Fatal(err)
	}
	if err := a.srvAPI.StartServer(s.ID); err != nil {
		t.Skipf("Velocity не стартував: %v", err)
	}
	defer a.srvAPI.StopServer(s.ID, true)
	for i := 0; i < 120 && a.srvAPI.ServerStatus(s.ID).Status != "running"; i++ {
		time.Sleep(250 * time.Millisecond)
	}
	was := count(jars(s, "plugins"), "luckperms-")
	_, err = a.InstallServerBrowserVersion(s.ID, "modrinth", "Vebnzrzj", versions[0].ID, "plugins", true)
	if err == nil || was != 1 || count(jars(s, "plugins"), "luckperms-") != 1 {
		t.Errorf("заміна на працюючому сервері: %v, %v", err, jars(s, "plugins"))
	}
	t.Log(err)
	target := modTargetServerPlugins + s.ID
	if res := a.UpdateAllMods(target, "", "velocity", false); len(res.Failed) != 1 || len(res.Updated) != 0 {
		t.Errorf("«Оновити всі» на працюючому сервері: %+v", res)
	}
	r, err := a.InstallServerBrowserVersion(s.ID, "modrinth", "P1OZGk5p", "", "plugins", false)
	if err != nil {
		t.Errorf("новий плагін на працюючий сервер: %v", err)
	}
	t.Log(r.Message)
}
