package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/packsync"
)

func (a *App) packSync() *packsync.Store {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.sharedPacks == nil {
		a.sharedPacks = packsync.New(filepath.Join(a.cfg.Dir(), "pack-sync"))
	}
	return a.sharedPacks
}

// syncPackOf описує збірку для синхронізації. Варіанти мультизбірки беруть усе від головної, тому окремо не синхронізуються.
func (a *App) syncPackOf(id string) (packsync.Pack, bool) {
	info, ok := a.findPack(id)
	if !ok {
		return packsync.Pack{}, false
	}
	if p, custom := a.customPacks.Get(id); custom && p.Multi != nil && !p.Multi.Root {
		return packsync.Pack{}, false
	}
	return packsync.Pack{ID: id, Name: info.Name, GameDir: a.gameDir(id), MC: info.MCVersion, SettingsOnly: info.Shaurma != nil}, true
}

// syncPackBeforeLaunch приводить збірку до спільного стану групи. Збій не зупиняє запуск.
func (a *App) syncPackBeforeLaunch(id string, buf *console.Buffer) {
	if a.sessionsM.RunningOnBuild(id) != nil {
		return // збірка вже відкрита іншим акаунтом: її файли зайняті
	}
	p, ok := a.syncPackOf(id)
	if !ok {
		return
	}
	res, err := a.packSync().Sync(p)
	if err != nil {
		launchlog.Warn("PackSync", "[%s] %v", id, err)
		buf.AppendLevel(console.LevelWarn, "Синхронізація збірок: "+err.Error())
		return
	}
	if res.Applied > 0 {
		buf.AppendLevel(console.LevelSystem, "Застосовано спільні налаштування збірок: "+res.Group)
	}
}

func (a *App) syncPackAfterExit(id string) {
	p, ok := a.syncPackOf(id)
	if !ok {
		return
	}
	go func() {
		defer crashguard.Recover("syncPackAfterExit")
		res, err := a.packSync().Capture(p)
		if err != nil {
			launchlog.Warn("PackSync", "[%s] %v", id, err)
		}
		if len(res.Shared) > 0 {
			a.emit("packsync:changed", nil)
		}
	}()
}

// startPackSyncCleanup раз на старт прибирає файли, на які вже не посилається жодна група.
func (a *App) startPackSyncCleanup() {
	go func() {
		defer crashguard.Recover("startPackSyncCleanup")
		time.Sleep(2 * time.Minute)
		a.packSync().Collect()
	}()
}

// GetSyncGroups — групи збірок зі спільними налаштуваннями.
func (a *App) GetSyncGroups() []packsync.Group { return a.packSync().Groups() }

// SaveSyncGroups зберігає групи. sourcePack — збірка, чий вміст стає спільним у новій групі ("" — не потрібно).
func (a *App) SaveSyncGroups(groups []packsync.Group, sourcePack string) ([]packsync.Group, error) {
	for _, g := range groups {
		for _, id := range g.Packs {
			if _, ok := a.syncPackOf(id); !ok {
				return nil, fmt.Errorf("збірку «%s» не можна синхронізувати", a.packDisplayName(id))
			}
		}
	}
	if sourcePack != "" && a.sessionsM.RunningOnBuild(sourcePack) != nil {
		return nil, errors.New("закрийте гру збірки, з якої беруться налаштування")
	}
	out, err := a.packSync().SaveGroups(groups)
	if err != nil {
		return nil, err
	}
	if p, ok := a.syncPackOf(sourcePack); ok {
		if _, err := a.packSync().Sync(p); err != nil {
			return out, err
		}
	}
	a.emit("packsync:changed", nil)
	return out, nil
}

// GetSyncHistory — історія змін групи.
func (a *App) GetSyncHistory(groupID string) []packsync.Entry { return a.packSync().History(groupID) }

// UndoSync повертає спільний стан групи до моменту перед вказаною зміною.
func (a *App) UndoSync(groupID string, rev int) error {
	err := a.packSync().Undo(groupID, rev)
	if err == nil {
		a.emit("packsync:changed", nil)
	}
	return err
}

// GetSyncConfigCandidates — файли налаштувань модів, спільні щонайменше для двох указаних збірок.
func (a *App) GetSyncConfigCandidates(packIDs []string) []string {
	var dirs []string
	for _, id := range packIDs {
		if p, ok := a.syncPackOf(id); ok && !p.SettingsOnly {
			dirs = append(dirs, p.GameDir)
		}
	}
	return packsync.ConfigCandidates(dirs)
}
