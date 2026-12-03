package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/discordrpc"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/sessions"
	"time"
)

type runningGameEntry struct {
	BuildID     string `json:"buildId"`
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	PID         int    `json:"pid"`
	SavedAt     int64  `json:"savedAt"`
}

// runningGamesPath — шлях до файлу стану всіх запущених ігор.
func (a *App) runningGamesPath() string {
	return filepath.Join(a.cfg.Dir(), "running-games.json")
}

func (a *App) legacyRunningGamePath() string {
	return filepath.Join(a.cfg.Dir(), "running-game.json")
}

// readRunningGamesLocked читає список запущених гри з диска.
func (a *App) readRunningGamesLocked() []runningGameEntry {
	data, err := os.ReadFile(a.runningGamesPath())
	if err == nil {
		var list []runningGameEntry
		if json.Unmarshal(data, &list) == nil {
			return list
		}
	}
	legacy, err := os.ReadFile(a.legacyRunningGamePath())
	if err != nil {
		return nil
	}
	var st runningGameEntry
	if json.Unmarshal(legacy, &st) != nil || st.BuildID == "" {
		os.Remove(a.legacyRunningGamePath())
		return nil
	}
	os.Remove(a.legacyRunningGamePath())
	return []runningGameEntry{st}
}

// writeRunningGamesLocked атомарно перезаписує файл стану.
func (a *App) writeRunningGamesLocked(list []runningGameEntry) {
	if len(list) == 0 {
		os.Remove(a.runningGamesPath())
		return
	}
	data, _ := json.Marshal(list)
	os.WriteFile(a.runningGamesPath(), data, 0644)
}

// saveRunningGame додає (або оновлює) запис для пари (buildID, accountID) у список.
func (a *App) saveRunningGame(buildID, accountID string, pid int) {
	a.runningGamesMu.Lock()
	defer a.runningGamesMu.Unlock()
	list := a.readRunningGamesLocked()
	out := make([]runningGameEntry, 0, len(list)+1)
	for _, e := range list {
		if e.BuildID != buildID || e.AccountID != accountID {
			out = append(out, e)
		}
	}
	accName := ""
	if acc, ok := a.cfg.GetAccountByID(accountID); ok {
		accName = acc.Username
	}
	out = append(out, runningGameEntry{BuildID: buildID, AccountID: accountID, AccountName: accName, PID: pid, SavedAt: time.Now().Unix()})
	a.writeRunningGamesLocked(out)
}

// clearRunningGame прибирає лише запис конкретної пари (buildID, accountID).
func (a *App) clearRunningGame(buildID, accountID string) {
	a.runningGamesMu.Lock()
	defer a.runningGamesMu.Unlock()
	list := a.readRunningGamesLocked()
	out := make([]runningGameEntry, 0, len(list))
	for _, e := range list {
		if e.BuildID != buildID || e.AccountID != accountID {
			out = append(out, e)
		}
	}
	a.writeRunningGamesLocked(out)
}

// restoreRunningGame намагається відновити стан «гра запущена» для кожної сесії зі списку після перезапуску лаунчера.
func (a *App) restoreRunningGame() {
	a.runningGamesMu.Lock()
	list := a.readRunningGamesLocked()
	a.runningGamesMu.Unlock()

	firstAccountSet := false
	for _, st := range list {
		if !isProcessAlive(st.PID) {
			a.clearRunningGame(st.BuildID, st.AccountID)
			continue
		}
		a.restoreOneRunningGame(st, &firstAccountSet)
	}
}

// restoredLaunchBuild повертає опис збірки для відновленої сесії.
func (a *App) restoredLaunchBuild(st runningGameEntry) *launchBuild {
	if b, err := a.resolveLaunchBuild(st.BuildID); err == nil && b != nil {
		return b
	}
	return &launchBuild{ID: st.BuildID, Name: st.BuildID}
}

// restoredAccount повертає акаунт відновленої сесії.
func (a *App) restoredAccount(st runningGameEntry) model.Account {
	if acc, ok := a.cfg.GetAccountByID(st.AccountID); ok {
		return acc
	}
	return model.Account{ID: st.AccountID, Username: st.AccountName}
}

// restoreOneRunningGame відновлює одну сесію зі списку.
func (a *App) restoreOneRunningGame(st runningGameEntry, firstAccountSet *bool) {
	accountKnown := true
	if _, exists := a.cfg.GetAccountByID(st.AccountID); st.AccountID == "" || !exists {
		accountKnown = false
	}
	launcher := minecraft.NewLauncher()
	buf := a.consoleBufFor(st.AccountID, st.BuildID)
	buf.Clear()
	buf.AppendLevel(console.LevelSystem, "Зв'язок з грою відновлено після перезапуску лаунчера.")
	restoredBuild := a.restoredLaunchBuild(st)
	a.wireSessionLauncher(launcher, a.restoredAccount(st), restoredBuild, buf, &st)
	startedAt := time.Unix(st.SavedAt, 0)
	if st.SavedAt == 0 {
		startedAt = time.Now()
	}
	sessErr := a.sessionsM.Start(&sessions.Session{
		AccountID:   st.AccountID,
		BuildID:     st.BuildID,
		AccountName: st.AccountName,
		BuildName:   restoredBuild.Name,
		Launcher:    launcher,
		StartedAt:   startedAt,
	})
	if !launcher.AdoptProcess(st.PID, a.gameDir(st.BuildID), isProcessAlive) {
		if sessErr == nil {
			a.sessionsM.Remove(st.AccountID, st.BuildID)
		}
		a.clearRunningGame(st.BuildID, st.AccountID)
		return
	}
	a.startGameMetrics(st.BuildID, st.PID)
	if sessErr == nil {
		a.lastInstanceID = st.BuildID
		a.activeInstanceID = st.BuildID
		if accountKnown && !*firstAccountSet {
			*firstAccountSet = true
			_ = a.cfg.SetActiveAccountID(st.AccountID)
		}
		if !accountKnown {
			if a.rpc != nil {
				a.rpc.AddBuild(discordrpc.BuildInfo{ID: st.BuildID, StartTS: time.Now().Unix()})
			}
			a.socialGameStarted(st.BuildID, st.BuildID, a.cfg.GetInstanceConfig(st.BuildID).Color)
			a.emit("game:started", st.BuildID)
			a.emit("build:started", model.BuildStartEvent{
				BuildID:     st.BuildID,
				AccountID:   st.AccountID,
				AccountName: "",
				StartedAt:   st.SavedAt * 1000,
			})
		}
	}
	if a.rpc != nil {
		if b, err := a.resolveLaunchBuild(st.BuildID); err == nil {
			a.socialGameStarted(b.ID, b.Name, a.cfg.GetInstanceConfig(b.ID).Color)
			a.rpc.AddBuild(discordrpc.BuildInfo{ID: b.ID, Name: b.Name, Loader: b.Loader, MCVersion: b.MCVersion, StartTS: time.Now().Unix()})
		} else {
			a.rpc.AddBuild(discordrpc.BuildInfo{ID: st.BuildID, StartTS: time.Now().Unix()})
		}
	}
	a.emit("game:started", st.BuildID)
	name := ""
	if acc, ok := a.cfg.GetAccountByID(st.AccountID); ok {
		name = acc.Username
	}
	a.emit("build:started", model.BuildStartEvent{
		BuildID:     st.BuildID,
		AccountID:   st.AccountID,
		AccountName: name,
		StartedAt:   st.SavedAt * 1000,
	})
}
