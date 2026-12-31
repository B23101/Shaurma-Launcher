package main

import (
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modsource"
)

// modSourcesMu не дає двом операціям із джерелами й відкладеними діями одночасно змінювати теку модів.
var modSourcesMu sync.Mutex

// modTargetRunning — чи тримає моди відкритими запущена гра (будь-який акаунт) або сервер.
func (a *App) modTargetRunning(packID string) bool {
	if t, ok := a.serverForModTarget(packID); ok {
		return a.srvAPI.Manager().IsRunning(t.srv.ID)
	}
	return a.sessionsM != nil && a.sessionsM.RunningOnBuild(packID) != nil
}

// applyPendingMods виконує дії, відкладені до зупинки гри. Повертає true, якщо тека модів змінилась.
// Викликати під modSourcesMu.
func (a *App) applyPendingMods(packID string) bool {
	if a.modTargetRunning(packID) {
		return false
	}
	n, err := a.packSourceStore(packID).ApplyPending(a.instanceModsDir(packID))
	if err != nil {
		launchlog.Warn("Mods", "[%s] відкладені зміни модів: %v", packID, err)
	}
	if n > 0 {
		a.invalidateModUpdateCache(packID)
	}
	return n > 0
}

// flushPendingMods виконує відкладені дії, якщо теку модів зараз не змінює інша операція.
func (a *App) flushPendingMods(packID string) {
	if packID == "" || !modSourcesMu.TryLock() {
		return
	}
	defer modSourcesMu.Unlock()
	a.applyPendingMods(packID)
}

// finishModsAfterExit після зупинки гри прибирає й оновлює файли, які вона тримала відкритими.
func (a *App) finishModsAfterExit(packID string) {
	go func() {
		defer crashguard.Recover("finishModsAfterExit")
		// Система звільняє файли процесу із затримкою після його завершення.
		time.Sleep(500 * time.Millisecond)
		modSourcesMu.Lock()
		changed := a.applyPendingMods(packID)
		if !a.modTargetRunning(packID) && a.syncPackSources(packID, nil).Changed() {
			a.invalidateModUpdateCache(packID)
			changed = true
		}
		modSourcesMu.Unlock()
		if changed {
			a.emit("mods:changed", packID)
		}
	}()
}

// CancelPendingMod скасовує видалення або вимкнення мода, яке чекає зупинки гри.
func (a *App) CancelPendingMod(packID, fileName string) error {
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	_, err := a.packSourceStore(packID).CancelPending(fileName)
	return err
}

// annotatePendingMods позначає моди, зміна яких чекає зупинки гри.
func (a *App) annotatePendingMods(packID string, mods []model.ModEntry) {
	pending := a.packSourceStore(packID).Pending()
	if len(pending) == 0 {
		return
	}
	for i := range mods {
		mods[i].PendingAction = modsource.PendingAction(pending, mods[i].FileName)
		if mods[i].PendingAction == modsource.PendingDisable {
			mods[i].Enabled = false
		}
	}
}
