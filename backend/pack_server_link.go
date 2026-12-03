package main

import (
	"log"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
)

// startLinkedServers запускає сервери.
func (a *App) startLinkedServers(packID string, icfg *model.InstanceConfig, joinFixed bool) {
	if a.srvAPI == nil {
		return
	}
	for _, l := range a.srvAPI.GetPackServerLinks(packID) {
		if !l.LaunchWithPack {
			continue
		}
		srv, ok := a.srvAPI.Store().GetNoErr(l.ServerID)
		if !ok {
			continue
		}
		if !a.srvAPI.Manager().IsRunning(l.ServerID) {
			if err := a.StartServer(l.ServerID); err != nil {
				log.Printf("[pack-link] сервер %s не запущено: %v", l.ServerID, err)
				a.emit("server:linked-error", map[string]any{
					"packId": packID, "serverId": l.ServerID, "serverName": srv.Name, "message": err.Error(),
				})
				continue
			}
		}
		if l.JoinOnLaunch && !joinFixed {
			icfg.AutoJoinEnabled = true
			icfg.AutoJoinType = "server"
			icfg.AutoJoinServer = servers.FormatServerAddress(srv)
			joinFixed = true
		}
	}
}

// stopLinkedServers зупиняє сервери з «зупиняти разом зі збіркою», коли закрилась остання сесія цієї збірки.
func (a *App) stopLinkedServers(packID string) {
	if a.srvAPI == nil || a.sessionsM.RunningOnBuild(packID) != nil {
		return
	}
	for _, l := range a.srvAPI.GetPackServerLinks(packID) {
		if l.StopWithPack && a.srvAPI.Manager().IsRunning(l.ServerID) {
			if err := a.srvAPI.StopServer(l.ServerID, true); err != nil {
				log.Printf("[pack-link] сервер %s не зупинено: %v", l.ServerID, err)
			}
		}
	}
}
