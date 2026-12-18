package main

import (
	"shaurma-launcher-backend/internal/model"
	"strings"
	"sync"
	"time"
)

// controlifyProject — slug проєкту Controlify (Controller support) на Modrinth.
const controlifyProject = "controlify"

// controlifyLookup — результат запиту «чи є Controlify під Minecraft + лоадер»; кешується, щоб запуск не чекав мережі щоразу.
type controlifyLookup struct {
	projectID string
	ok        bool
	until     time.Time
}

var (
	controlifyCacheMu sync.Mutex
	controlifyCache   = map[string]controlifyLookup{}
)

// controlifyFor повертає ID проєкту Controlify, якщо для цієї версії гри й лоадера на Modrinth є збірка.
func (a *App) controlifyFor(mcVersion, loader string) (string, bool) {
	key := mcVersion + "|" + loader
	controlifyCacheMu.Lock()
	c, hit := controlifyCache[key]
	controlifyCacheMu.Unlock()
	if hit && time.Now().Before(c.until) {
		return c.projectID, c.ok
	}
	versions, err := a.modrinth.GetProjectVersionSummaries(controlifyProject, mcVersion, loader)
	res := controlifyLookup{until: time.Now().Add(6 * time.Hour)}
	switch {
	case err != nil:
		res.until = time.Now().Add(5 * time.Minute)
	case len(versions) > 0:
		res.ok = true
		res.projectID = versions[0].ProjectID
		if res.projectID == "" {
			res.projectID = controlifyProject
		}
	}
	controlifyCacheMu.Lock()
	controlifyCache[key] = res
	controlifyCacheMu.Unlock()
	return res.projectID, res.ok
}

// isControlifyMod — чи цей файл у теці mods є Controlify (увімкнений або вимкнений).
func isControlifyMod(m model.ModEntry) bool {
	if strings.EqualFold(m.ID, controlifyProject) || strings.EqualFold(m.ProjectSlug, controlifyProject) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(m.FileName), controlifyProject)
}

// GetControllerOffer вирішує, чи питати гравця про Controlify перед запуском: збірка не ванільна,
// Controlify ще не стоїть, гравець не відмовився, і для Minecraft/лоадера збірки є версія Controlify.
// Для Шаурма-збірок додатково потрібен запис у білому списку — інакше мод не можна встановити.
func (a *App) GetControllerOffer(packID string) model.ControllerOffer {
	var off model.ControllerOffer
	build, err := a.resolveLaunchBuild(packID)
	if err != nil || build == nil {
		return off
	}
	loader := strings.ToLower(strings.TrimSpace(build.Loader))
	if loader == "" || loader == "vanilla" {
		return off
	}
	if a.cfg.GetInstanceConfig(packID).ControllerPromptDismissed {
		return off
	}
	mods, _ := a.modMgr.ListMods(a.instanceModsDir(packID))
	for _, m := range mods {
		if isControlifyMod(m) {
			return off
		}
	}
	projectID, ok := a.controlifyFor(build.MCVersion, loader)
	if !ok {
		return off
	}
	if build.IsShaurma {
		entries, err := a.packs.GetPackWhitelist(packID)
		if err != nil {
			return off
		}
		allowed := false
		for i := range entries {
			if entries[i].Platform == "modrinth" && entries[i].ProjectID == projectID {
				allowed = true
				break
			}
		}
		if !allowed {
			return off
		}
	}
	off.Offer = true
	off.ProjectID = projectID
	return off
}
