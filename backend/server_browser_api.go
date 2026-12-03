package main

import (
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/catalog"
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
			return BrowserInstallResult{}, fmt.Errorf("версія %s несумісна з Minecraft %s / %s сервера «%s»",
				versionID, srv.MCVersion, loader, srv.Name)
		}
	} else if len(versions) > 0 {
		v = catalog.PickBest(versions)
	}
	if v == nil {
		return BrowserInstallResult{}, fmt.Errorf("немає версій під Minecraft %s / %s для сервера «%s»",
			srv.MCVersion, loader, srv.Name)
	}
	fileURLs := a.versionDownloadURLs(source, projectID, v)
	if len(fileURLs) == 0 {
		return BrowserInstallResult{}, fmt.Errorf("версія %s не має посилання на завантаження", v.VersionNumber)
	}

	destDir := filepath.Join(srv.Dir, contentDir)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return BrowserInstallResult{}, err
	}
	destFile := filepath.Join(destDir, mods.SafeFileNameOr(v.FileName, v.VersionNumber+".jar"))
	if !replace {
		if _, err := os.Stat(destFile); err == nil {
			return BrowserInstallResult{}, fmt.Errorf("файл %s уже лежить у теці %s — оберіть «Замінити»", v.FileName, contentDir)
		}
	}
	if v.SHA1 != "" {
		if mods, err := a.srvAPI.ListServerMods(serverID); err == nil {
			for _, m := range mods {
				if m.FileName == filepath.Base(destFile) {
					continue
				}
				if strings.EqualFold(m.Sha1, v.SHA1) {
					_ = os.Remove(filepath.Join(destDir, m.FileName))
				}
			}
		}
	}
	if err := a.downloadContentFileAny(fileURLs, destFile, v.SHA1, projectID, "server:"+serverID, v.FileName); err != nil {
		return BrowserInstallResult{}, fmt.Errorf("не вдалося завантажити: %w", err)
	}
	if source == "curseforge" {
		_, depsErr := a.installCurseForgeBrowserDependencies("server:"+serverID, destDir, projectID, v.ID, projectType, srv.MCVersion, loader)
		if depsErr != nil {
			a.logBrowserDepsErr("server:"+serverID, projectID, v.VersionNumber, depsErr)
		}
	}
	a.InvalidateBrowserInstalledCache("srv-" + serverID)
	a.emit("server:mods-changed", serverID)
	return BrowserInstallResult{
		PackID:      serverID,
		FileName:    v.FileName,
		InstalledTo: contentDir + "/" + v.FileName,
		Message:     fmt.Sprintf("Встановлено у %s сервера «%s»", labelForKind(kind), srv.Name),
	}, nil
}

func labelForKind(kind string) string {
	if kind == "plugins" {
		return "плагіни"
	}
	return "моди"
}
