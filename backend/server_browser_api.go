package main

import (
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"strings"
)

type ServerBrowserContextView struct {
	ServerID         string   `json:"serverId"`
	MCVersion        string   `json:"mcVersion"`
	Core             string   `json:"core"`
	ModLoader        string   `json:"modLoader"`
	PluginLoader     string   `json:"pluginLoader"`
	DefaultKind      string   `json:"defaultKind"`
	InstalledMods    []string `json:"installedMods"`
	InstalledPlugins []string `json:"installedPlugins"`
}

// serverBrowserTarget відображає (ядро сервера, тип контенту) → параметри пошуку й теку встановлення.
func serverBrowserTarget(core, kind string) (projectType, loader, contentDir string, err error) {
	switch kind {
	case "mods":
		c := strings.ToLower(core)
		switch c {
		case "fabric", "forge", "neoforge", "quilt":
			return "mod", c, "mods", nil
		}
		if isPluginCore(c) {
			return "", "", "", fmt.Errorf("ядро «%s» працює з плагінами, а не з модами — шукайте на вкладці «Плагіни»", core)
		}
		return "", "", "", fmt.Errorf("ядро «%s» не підтримує моди — потрібне Fabric, Forge, NeoForge або Quilt", core)
	case "plugins":
		switch strings.ToLower(core) {
		case "paper":
			return "plugin", "paper", "plugins", nil
		case "purpur":
			return "plugin", "purpur", "plugins", nil
		case "velocity":
			return "plugin", "velocity", "plugins", nil
		}
		switch strings.ToLower(core) {
		case "fabric", "forge", "neoforge", "quilt":
			return "", "", "", fmt.Errorf("ядро «%s» працює з модами, а не з плагінами — шукайте на вкладці «Моди»", core)
		}
		return "", "", "", fmt.Errorf("ядро «%s» не підтримує плагіни — потрібне Paper, Purpur або Velocity", core)
	}
	return "", "", "", fmt.Errorf("невідомий тип контенту сервера: %s", kind)
}

// normalizeServerKind повертає kind, який ядро реально підтримує.
func normalizeServerKind(core, kind string) string {
	c := strings.ToLower(core)
	switch kind {
	case "mods":
		if isPluginCore(c) {
			return "plugins"
		}
	case "plugins":
		switch c {
		case "fabric", "forge", "neoforge", "quilt":
			return "mods"
		}
	}
	return kind
}

// isPluginCore — чи ядро тримає плагіни (а не моди).
func isPluginCore(core string) bool {
	switch strings.ToLower(core) {
	case "paper", "purpur", "velocity":
		return true
	}
	return false
}

// ServerBrowserContext — контекст сервера для вкладки «Знайти онлайн».
func (a *App) ServerBrowserContext(serverID string) (ServerBrowserContextView, error) {
	srv, err := a.srvAPI.GetServer(serverID)
	if err != nil {
		return ServerBrowserContextView{}, err
	}
	out := ServerBrowserContextView{
		ServerID:  srv.ID,
		MCVersion: srv.MCVersion,
		Core:      srv.Core,
	}
	if _, loader, _, err := serverBrowserTarget(srv.Core, "mods"); err == nil {
		out.ModLoader = loader
		out.DefaultKind = "mods"
	}
	if _, loader, _, err := serverBrowserTarget(srv.Core, "plugins"); err == nil {
		out.PluginLoader = loader
		out.DefaultKind = "plugins"
	}
	if mods, err := a.srvAPI.ListServerMods(serverID); err == nil {
		for _, m := range mods {
			out.InstalledMods = append(out.InstalledMods, m.FileName)
		}
	}
	if plugins, err := a.srvAPI.ListServerPlugins(serverID); err == nil {
		for _, p := range plugins {
			out.InstalledPlugins = append(out.InstalledPlugins, p.FileName)
		}
	}
	return out, nil
}

// InstallServerBrowserVersion встановлює конкретну версію контенту у сервер (versionID="" = найкраща сумісна).
// Стара версія того самого проєкту замінюється, потрібні бібліотеки ставляться разом.
func (a *App) InstallServerBrowserVersion(serverID, source, projectID, versionID, kind string, replace bool) (BrowserInstallResult, error) {
	srv, err := a.srvAPI.GetServer(serverID)
	if err != nil {
		return BrowserInstallResult{}, fmt.Errorf("сервер не знайдено: %w", err)
	}
	kind = normalizeServerKind(srv.Core, kind)
	projectType, loader, contentDir, err := serverBrowserTarget(srv.Core, kind)
	if err != nil {
		return BrowserInstallResult{}, err
	}
	if err := a.srvAPI.ServerContentLocked(serverID, kind); err != nil {
		return BrowserInstallResult{}, err
	}
	target := strings.TrimSpace(srv.MCVersion + " " + loader)

	versions, err := a.GetBrowserProjectVersions(source, projectID, projectType, srv.MCVersion, loader)
	if err != nil {
		return BrowserInstallResult{}, err
	}
	var v *catalog.Version
	if versionID != "" {
		for i := range versions {
			if versions[i].ID == versionID {
				v = &versions[i]
				break
			}
		}
		if v == nil {
			return BrowserInstallResult{}, fmt.Errorf("ця версія не підходить серверу «%s» (%s)", srv.Name, target)
		}
	} else if v = catalog.PickBest(versions); v == nil {
		return BrowserInstallResult{}, fmt.Errorf("немає версії для сервера «%s» (%s)", srv.Name, target)
	}
	if projectType == "mod" && a.clientOnlyMod(source, projectID, srv.MCVersion, loader) {
		return BrowserInstallResult{}, fmt.Errorf("це мод лише для гри: сервер «%s» із ним не запуститься", srv.Name)
	}
	fileURLs := a.versionDownloadURLs(source, projectID, v)
	if len(fileURLs) == 0 {
		return BrowserInstallResult{}, fmt.Errorf("версія %s не має посилання на завантаження", v.VersionNumber)
	}

	destDir := filepath.Join(srv.Dir, contentDir)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return BrowserInstallResult{}, err
	}
	fileName := mods.SafeFileNameOr(v.FileName, v.ID+".jar")
	destFile := filepath.Join(destDir, fileName)
	_, statErr := os.Stat(destFile)
	exists := statErr == nil
	if exists && !replace {
		return BrowserInstallResult{}, fmt.Errorf("«%s» уже встановлено на сервері", fileName)
	}
	old := a.oldProjectFiles(destDir, source, projectID, fileName)
	running := a.srvAPI.Manager().IsRunning(serverID)
	if running && (exists || len(old) > 0) {
		// Працюючий сервер тримає jar відкритим: лишилося б дві версії поруч.
		return BrowserInstallResult{}, fmt.Errorf("зупиніть сервер «%s», щоб замінити встановлену версію", srv.Name)
	}

	targetID := "server:" + serverID
	if err := a.downloadContentFileAny(fileURLs, destFile, v.SHA1, projectID, targetID, fileName); err != nil {
		return BrowserInstallResult{}, fmt.Errorf("не вдалося завантажити: %w", err)
	}
	a.removeReplaced(destDir, fileName, old)
	var deps []string
	var depsErr error
	if source == "curseforge" {
		deps, depsErr = a.installCurseForgeBrowserDependencies(targetID, destDir, projectID, v.ID, projectType, srv.MCVersion, loader)
	} else {
		deps, depsErr = a.installModrinthDeps(depTarget{
			id: targetID, base: srv.Dir, mcVersion: srv.MCVersion, loader: loader, jarDir: contentDir, pluginOrServer: true,
		}, projectID, v.ID)
	}
	if depsErr != nil {
		a.logBrowserDepsErr(targetID, projectID, v.VersionNumber, depsErr)
	}
	a.InvalidateBrowserInstalledCache("srv-" + serverID)
	a.invalidateModUpdateCache(modTargetServerMods + serverID)
	a.invalidateModUpdateCache(modTargetServerPlugins + serverID)
	a.emit("server:mods-changed", serverID)

	msg := fmt.Sprintf("Встановлено у %s сервера «%s»", labelForKind(kind), srv.Name)
	if len(deps) > 0 {
		msg += " разом із " + strings.Join(deps, ", ")
	}
	if depsErr != nil {
		msg += ". Не все потрібне встановилось: перевірте залежності"
	} else if running {
		msg += ". Запрацює після перезапуску"
	}
	return BrowserInstallResult{PackID: serverID, FileName: fileName, InstalledTo: contentDir + "/" + fileName, Message: msg}, nil
}

// clientOnlyMod — чи мод працює лише у грі. Якщо каталог не відповів, встановленню не заважаємо.
func (a *App) clientOnlyMod(source, projectID, mcVersion, loader string) bool {
	if source == "curseforge" {
		return a.cfEntryIsClientOnly(model.BrowserEntry{Source: source, ProjectID: projectID}, mcVersion, loader)
	}
	p, err := a.modrinth.GetProject(projectID)
	return err == nil && p.ServerSide == "unsupported"
}

func labelForKind(kind string) string {
	if kind == "plugins" {
		return "плагіни"
	}
	return "моди"
}
