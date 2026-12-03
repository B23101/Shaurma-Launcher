package main

import (
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/servers"
)

// Усі методи менеджера модів.
const (
	modTargetServerMods    = "srv:"
	modTargetServerPlugins = "srvp:"
	modTargetNewServer     = modTargetServerMods
)

// serverModTarget — сервер, на який вказує ID таргету (ok=false — це збірка).
type serverModTarget struct {
	srv        servers.Server
	contentDir string
}

func (a *App) serverForModTarget(id string) (serverModTarget, bool) {
	var serverID, dir string
	switch {
	case strings.HasPrefix(id, modTargetServerPlugins):
		serverID, dir = strings.TrimPrefix(id, modTargetServerPlugins), modsource.NamePlugins
	case strings.HasPrefix(id, modTargetServerMods):
		serverID, dir = strings.TrimPrefix(id, modTargetServerMods), modsource.NameMods
	default:
		return serverModTarget{}, false
	}
	if a.srvAPI == nil || serverID == "" {
		return serverModTarget{}, false
	}
	srv, ok := a.srvAPI.Store().GetNoErr(serverID)
	if !ok || srv.Dir == "" {
		return serverModTarget{}, false
	}
	return serverModTarget{srv: *srv, contentDir: dir}, true
}

// isServerModTarget — чи ID таргету вказує на сервер (без звернення до диска).
func isServerModTarget(id string) bool {
	return strings.HasPrefix(id, modTargetServerMods) || strings.HasPrefix(id, modTargetServerPlugins)
}

// loader — лоадер.
func (t serverModTarget) loader() string {
	kind := "mods"
	if t.contentDir == modsource.NamePlugins {
		kind = "plugins"
	}
	_, loader, _, err := serverBrowserTarget(t.srv.Core, kind)
	if err != nil {
		return ""
	}
	return loader
}

// modsDir — тека контенту сервера для таргету.
func (t serverModTarget) modsDir() string {
	return filepath.Join(t.srv.Dir, t.contentDir)
}

// modTargetEnv — версія гри й лоадер таргету (збірки чи сервера).
func (a *App) modTargetEnv(id string) (mcVersion, loader string) {
	if t, ok := a.serverForModTarget(id); ok {
		return t.srv.MCVersion, t.loader()
	}
	info, _ := a.findPack(id)
	return info.MCVersion, info.Loader
}
