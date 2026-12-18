// servers_api.go — методи App для серверного менеджера (викликаються з фронтенду).
package main

import (
	"context"
	"strings"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
)

func (a *App) ListServers() ([]servers.ServerView, error) {
	return a.srvAPI.ListServers()
}

func (a *App) GetServer(id string) (servers.ServerView, error) {
	return a.srvAPI.GetServer(id)
}

func (a *App) DetectServerCore(dir string) (servers.CoreDetectResult, error) {
	return a.srvAPI.DetectCore(dir)
}

func (a *App) GetServerMCVersions() ([]custompack.MCVersionEntry, error) {
	return a.srvAPI.GetServerMCVersions()
}

func (a *App) GetServerDefaultMCVersion() (string, error) {
	return a.srvAPI.GetServerDefaultMCVersion()
}

func (a *App) GetServerCoreVersions(core, mcVersion string) ([]servers.ServerCoreVersionEntry, error) {
	return a.srvAPI.GetServerCoreVersions(core, mcVersion)
}

func (a *App) GetServerAvailableCores(mcVersion string) []string {
	return a.srvAPI.GetServerAvailableCores(mcVersion)
}

func (a *App) AddServerFromFolder(dir, name string, ramMB int, acceptEULA bool) (servers.ServerView, error) {
	return a.srvAPI.AddServerFromFolder(dir, name, ramMB, acceptEULA)
}

func (a *App) CreateServer(req servers.NewServerRequest) (servers.ServerView, error) {
	return a.srvAPI.CreateServer(req)
}

// CheckServerFolder — вільний/коректний ID сервера (ім'я теки) до створення.
func (a *App) CheckServerFolder(name string) servers.ServerFolderCheck {
	return a.srvAPI.CheckServerFolder(name)
}

// RenameServerFolder — змінити ID сервера (ім'я теки).
func (a *App) RenameServerFolder(id, newFolder string) (servers.ServerView, error) {
	v, err := a.srvAPI.RenameServerFolder(id, newFolder)
	if err == nil && v.ID != id {
		a.remoteOnServerRenamed(id, v.ID)
	}
	return v, err
}

func (a *App) DeleteServer(id string) error {
	if err := a.srvAPI.DeleteServer(id); err != nil {
		return err
	}
	a.remoteOnServerDeleted(id)
	return nil
}

func (a *App) DeleteServerWithFiles(id string) error {
	if err := a.srvAPI.DeleteServerWithFiles(id); err != nil {
		return err
	}
	a.remoteOnServerDeleted(id)
	return nil
}

func (a *App) SaveServerConfig(id string, patch servers.ServerConfigPatch) (servers.ServerView, error) {
	return a.srvAPI.SaveServerConfig(id, patch)
}

func (a *App) ChangeServerCore(id string, req servers.ChangeCoreRequest) (servers.ServerView, error) {
	return a.srvAPI.ChangeServerCore(id, req)
}

func (a *App) StartServer(id string) error {
	if err := a.shareLockErr("server", id); err != nil {
		return err
	}
	return a.srvAPI.StartServer(id)
}

func (a *App) StopServer(id string, graceful bool) error {
	return a.srvAPI.StopServer(id, graceful)
}

func (a *App) SendServerCommand(id, cmd string) error {
	if err := a.srvAPI.SendCommand(id, cmd); err != nil {
		return err
	}
	// op/deop/ban/pardon з консолі змінюють склад гравців — панель «Гравці» і підказки перечитають його.
	switch strings.ToLower(strings.TrimPrefix(strings.Fields(cmd + " x")[0], "/")) {
	case "op", "deop", "ban", "pardon", "whitelist":
		a.emit("server:roster", map[string]any{"serverId": id})
	}
	return nil
}

func (a *App) GetServerStatus(id string) servers.ServerStatus {
	return a.srvAPI.ServerStatus(id)
}

func (a *App) CheckServerPort(port int) servers.CheckPortResult {
	return a.srvAPI.CheckPortFreeAPI(port)
}

// CheckServerPortForServer перевіряє порт.
func (a *App) CheckServerPortForServer(serverID string, port int) servers.CheckPortResult {
	return a.srvAPI.CheckPortFreeForServer(serverID, port)
}

func (a *App) ScanServerFreePort(preferred int) int {
	return a.srvAPI.ScanFreePortAPI(preferred)
}

func (a *App) CheckServerRAM(ramMB int) servers.CheckRAMResult {
	return a.srvAPI.CheckRAMAPI(ramMB)
}

func (a *App) GetServerProperties(id string) (servers.PropertiesDoc, error) {
	return a.srvAPI.GetServerProperties(id)
}

func (a *App) SaveServerProperties(id string, updates []servers.PropUpdate) error {
	return a.srvAPI.SaveServerProperties(id, updates)
}

func (a *App) SetServerIcon(id, imageDataBase64 string) (string, error) {
	return a.srvAPI.SetServerIconAPI(id, imageDataBase64)
}

func (a *App) GetServerIconData(id string) (string, error) {
	return a.srvAPI.GetServerIconAPI(id)
}

func (a *App) ResetServerIcon(id string) error {
	return a.srvAPI.ResetServerIconAPI(id)
}

// SetLauncherIcon — іконка сервера в UI лаунчера (картка/списки) з локального файлу.
func (a *App) SetLauncherIcon(id, srcPath string) (servers.ServerView, error) {
	return a.srvAPI.SetLauncherIconAPI(id, srcPath)
}

// GetLauncherIconData — іконка лаунчера як data URL.
func (a *App) GetLauncherIconData(id string) (string, error) {
	return a.srvAPI.GetLauncherIconAPI(id)
}

// ResetLauncherIcon — прибрати іконку лаунчера (лишається пресет ядра).
func (a *App) ResetLauncherIcon(id string) (servers.ServerView, error) {
	return a.srvAPI.ResetLauncherIconAPI(id)
}

func (a *App) GetServerStats(id string) servers.LiveStats {
	return a.srvAPI.GetServerStats(id)
}

func (a *App) HasRunningServers() bool {
	return a.srvAPI.HasRunningServers()
}

func (a *App) StopAllServers() {
	a.srvAPI.StopAllServers()
}

// GetServerPlayers — хто зараз онлайн (нік + час входу).
func (a *App) GetServerPlayers(serverID string) []servers.PlayerPresence {
	return a.srvAPI.OnlinePlayers(serverID)
}

// GetServerRoster — онлайн, оператори, бани й відомі гравці сервера.
func (a *App) GetServerRoster(serverID string) (servers.Roster, error) {
	return a.srvAPI.ServerRoster(serverID)
}

// ServerPlayerAction — op | deop | ban | pardon | kick для гравця сервера.
func (a *App) ServerPlayerAction(serverID, action, name, reason string) error {
	if err := a.srvAPI.ServerPlayerAction(serverID, action, name, reason); err != nil {
		return err
	}
	a.emit("server:roster", map[string]any{"serverId": serverID})
	return nil
}

// GetServerPlayerPlaytimes — скільки кожен гравець награв на сервері за весь час.
func (a *App) GetServerPlayerPlaytimes(serverID string) ([]servers.PlayerPlaytime, error) {
	return a.srvAPI.PlayerPlaytimes(serverID)
}

func (a *App) ListWorlds(serverID string) ([]servers.WorldInfo, error) {
	return a.srvAPI.ListWorlds(serverID)
}
func (a *App) CreateWorldBackup(serverID, worldName string) (string, error) {
	return a.srvAPI.CreateWorldBackup(serverID, worldName)
}
func (a *App) ListWorldBackups(serverID, worldName string) ([]servers.BackupInfo, error) {
	list, err := a.srvAPI.ListWorldBackups(serverID, worldName)
	for i := range list {
		list[i].CreatedBy = a.aiProvenanceOf("server-backup", serverID+"|"+list[i].ID)
	}
	return list, err
}
func (a *App) RestoreWorldBackup(serverID, worldName, backupID string) error {
	return a.srvAPI.RestoreWorldBackup(serverID, worldName, backupID)
}
func (a *App) DeleteWorldBackup(serverID, worldName, backupID string) error {
	return a.srvAPI.DeleteWorldBackup(serverID, worldName, backupID)
}

// PickWorldZip — діалог вибору zip-архіву зі світом ("" = скасовано).
func (a *App) PickWorldZip() (string, error) {
	return bridgeDialogOpenFile("Оберіть zip зі світом", false, map[string][]string{
		"Архів світу (*.zip)": {"zip"},
	}), nil
}

// PickWorldFolder — діалог вибору теки зі світом ("" = скасовано).
func (a *App) PickWorldFolder() (string, error) {
	return bridgeDialogOpenFile("Оберіть теку зі світом", true, nil), nil
}

// PreviewWorldImport — що знайдено в zip/теці (level.dat, розмір, назва).
func (a *App) PreviewWorldImport(serverID, srcPath string) (servers.WorldImportPreview, error) {
	return a.srvAPI.PreviewWorldImport(serverID, srcPath)
}

// ImportWorld імпортує світ під назвою name; прогрес — "server:world-import-progress".
func (a *App) ImportWorld(serverID, srcPath, name string) (servers.WorldInfo, error) {
	return a.srvAPI.ImportWorld(serverID, srcPath, name)
}

// SetActiveWorld — level-name у server.properties; діє після перезапуску сервера.
func (a *App) SetActiveWorld(serverID, worldName string) error {
	return a.srvAPI.SetActiveWorld(serverID, worldName)
}

func (a *App) ListServerMods(serverID string) ([]model.ModEntry, error) {
	return a.srvAPI.ListServerMods(serverID)
}

// UI "Мережа" на Velocity-сервері.
func (a *App) NetworkGetView(proxyServerID string) (servers.NetworkView, error) {
	return a.srvAPI.NetworkGetView(proxyServerID)
}

func (a *App) NetworkSave(proxyServerID string, members []servers.NetworkMemberView) error {
	if err := a.srvAPI.NetworkSave(proxyServerID, members); err != nil {
		return err
	}
	a.remoteOnNetworkChanged()
	return nil
}

func (a *App) NetworkStart(proxyServerID string) error {
	return a.srvAPI.NetworkStart(proxyServerID)
}

func (a *App) NetworkStop(proxyServerID string) error {
	return a.srvAPI.NetworkStop(proxyServerID)
}

func (a *App) NetworkSaveSettings(proxyServerID string, s servers.NetworkSettings) error {
	return a.srvAPI.NetworkSaveSettings(proxyServerID, s)
}

func (a *App) NetworkDiagnose(proxyServerID string) ([]servers.NetworkIssue, error) {
	return a.srvAPI.NetworkDiagnose(proxyServerID)
}

func (a *App) NetworkRepair(proxyServerID string) error {
	if err := a.srvAPI.NetworkRepair(proxyServerID); err != nil {
		return err
	}
	a.remoteOnNetworkChanged()
	return nil
}

func (a *App) NetworkConfigText(proxyServerID string) (string, error) {
	return a.srvAPI.NetworkConfigText(proxyServerID)
}

func (a *App) NetworkSaveExternal(proxyServerID string, list []servers.ExternalServer) error {
	if err := a.srvAPI.NetworkSaveExternal(proxyServerID, list); err != nil {
		return err
	}
	a.remoteOnNetworkChanged()
	return nil
}

// DetectNetworkFolder / ImportNetworkFolder.
func (a *App) DetectNetworkFolder(dir string) (servers.NetworkFolderInfo, error) {
	return a.srvAPI.DetectNetworkFolder(dir)
}

func (a *App) ImportNetworkFolder(dir string) (servers.NetworkImportResult, error) {
	res, err := a.srvAPI.ImportNetworkFolder(dir)
	a.remoteOnNetworkChanged()
	return res, err
}

func (a *App) ListServerPlugins(serverID string) ([]servers.ServerPluginInfo, error) {
	return a.srvAPI.ListServerPlugins(serverID)
}

func (a *App) AnalyzeServerCrash(serverID string) (servers.CrashAnalysis, error) {
	res, err := a.srvAPI.AnalyzeServerCrash(serverID)
	if err != nil || !res.HasCrash || res.LogText == "" {
		return res, err
	}
	// ШІ-пояснення поверх локального аналізу (якщо ШІ увімкнено в налаштуваннях консолі).
	if s := a.cfg.GetSettings(); s.ConsoleAI {
		core, mc, lv, mods := a.srvAPI.ServerAIContext(serverID)
		cc := ai.CrashContext{
			LogWindow:        res.LogText,
			MCVersion:        mc,
			Loader:           core,
			LoaderVersion:    lv,
			Mods:             mods,
			AvailableActions: []string{"none"},
			HasCrashReport:   strings.HasPrefix(res.FileName, "crash-"),
			HasErrorLines:    true,
			Private:          a.aiPrivateValues(),
		}
		if r, aiModel, aerr := a.analyzeCrashFirst(context.Background(), s.Language, cc); aerr == nil {
			txt := strings.TrimSpace(r.Cause)
			if r.Explanation != "" {
				txt = strings.TrimSpace(txt + "\n" + r.Explanation)
			}
			for _, f := range r.Facts {
				txt += "\n– " + f
			}
			if txt != "" {
				res.Analysis = strings.TrimSpace(res.Analysis + "\n\nШІ (" + aiModel + "):\n" + txt)
			}
		} else if !res.Found {
			res.Analysis += "\n\nШІ недоступний: " + aerr.Error()
		}
	}
	return res, nil
}
func (a *App) HasCrashReport(serverID string) bool { return a.srvAPI.HasCrashReport(serverID) }

// GetServerConsoleSnapshot повертає знімок буфера консолі сервера.
func (a *App) GetServerConsoleSnapshot(serverID string) []model.ConsoleLine {
	return a.srvAPI.Manager().GetServerConsoleSnapshot(serverID)
}

func (a *App) GetPackServerLinks(packID string) []servers.PackServerLink {
	return a.srvAPI.GetPackServerLinks(packID)
}
func (a *App) GetServerPackLinks(serverID string) []servers.PackServerLink {
	return a.srvAPI.GetServerPackLinks(serverID)
}
func (a *App) SavePackServerLink(link servers.PackServerLink) error {
	return a.srvAPI.SavePackServerLink(link)
}
func (a *App) RemovePackServerLink(packID, serverID string) error {
	return a.srvAPI.RemovePackServerLink(packID, serverID)
}

// GetServerLaunchWarnings виконує перевірки перед стартом.
func (a *App) GetServerLaunchWarnings(serverID string) (servers.PreflightResult, error) {
	res, err := a.srvAPI.Preflight(serverID)
	if err != nil {
		return res, err
	}
	s := a.cfg.GetSettings()

	ignored := map[string]bool{}
	if !s.ShowServerWarnings {
		for _, k := range []string{
			servers.WarnKindRAM, servers.WarnKindJava, servers.WarnKindEULA,
			servers.WarnKindDisk, servers.WarnKindCore, servers.WarnKindCrash,
		} {
			ignored[k] = true
		}
	} else {
		ignored[servers.WarnKindRAM] = s.ServerWarnIgnoreRAM
		ignored[servers.WarnKindJava] = s.ServerWarnIgnoreJava
		ignored[servers.WarnKindDisk] = s.ServerWarnIgnoreDisk
		ignored[servers.WarnKindCrash] = s.ServerWarnIgnoreCrash
	}

	visible := make([]servers.ServerWarning, 0, len(res.Warnings))
	for _, w := range res.Warnings {
		if w.Kind != servers.WarnKindPort && ignored[w.Kind] {
			continue
		}
		visible = append(visible, w)
	}

	res.Warnings = visible
	res.CanStart = true
	for _, w := range visible {
		if w.Fatal {
			res.CanStart = false
			break
		}
	}
	return res, nil
}

func (a *App) GetServerConsolePage(id string, offset, limit int, level, query string, after uint64) console.Page {
	return a.srvAPI.Manager().EnsureBuffer(id).Page(offset, limit, level, query, after)
}
