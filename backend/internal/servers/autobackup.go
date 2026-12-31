// autobackup.go — копії світів сервера: налаштування на кожен світ, розклад і «заморожування» світу.
package servers

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/worldbackup"
)

// autoBackupState — маленький реєстр фонових циклів.
var autoBackupState = struct {
	mu     sync.Mutex
	active map[string]bool
}{active: map[string]bool{}}

// BackupDefaults — типова тека копій і назва пристрою з налаштувань лаунчера.
type BackupDefaults func() (dir, device string)

// SetBackupDefaults задає типову теку копій; без неї копії лежать у теці сервера.
func (a *API) SetBackupDefaults(fn BackupDefaults) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	a.backupDefaults = fn
}

// AfterWorldCopy викликається після кожної вдалої копії світу (для хмари).
func (a *API) AfterWorldCopy(fn func(serverID, world string)) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	a.afterCopy = fn
}

// WorldTarget — світи сервера для пакета копій.
func (a *API) WorldTarget(serverID string) (worldbackup.Target, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return worldbackup.Target{}, err
	}
	return a.worldTarget(srv), nil
}

func (a *API) worldTarget(srv *Server) worldbackup.Target {
	a.backupMu.RLock()
	defaults := a.backupDefaults
	a.backupMu.RUnlock()
	t := worldbackup.Target{
		Root:     srv.Dir,
		Settings: srv.Dir,
		Owner:    srv.ID,
		Legacy:   filepath.Join(srv.Dir, ".shaurma", "backups"),
	}
	if defaults != nil {
		t.Base, t.Device = defaults()
	}
	// Спільні налаштування сервера стають початковими для кожного світу.
	old := srv.AutoBackup
	t.Fallback = func(world string) worldbackup.Config {
		c := worldbackup.Default()
		if !old.Enabled {
			return c
		}
		if only := strings.TrimSpace(old.WorldDir); only != "" {
			if _, err := os.Stat(filepath.Join(srv.Dir, filepath.Base(only))); err == nil && filepath.Base(only) != world {
				return c
			}
		}
		c.Enabled = true
		c.OnExit, c.OnStart, c.IntervalMin = old.BackupOnStop, old.BackupOnStart, old.IntervalMin
		c.KeepCount, c.KeepDays, c.MaxPerDay = old.KeepCount, old.KeepDays, old.MaxPerDay
		return c
	}
	return t
}

// scheduleAutoBackup запускає фоновий цикл авто-бекапів для сервера.
func (a *API) scheduleAutoBackup(serverID string) {
	autoBackupState.mu.Lock()
	defer autoBackupState.mu.Unlock()
	if autoBackupState.active[serverID] {
		return
	}
	autoBackupState.active[serverID] = true
	go func() {
		defer crashguard.Recover("a.autoBackupLoop")
		a.autoBackupLoop(serverID)
	}()
}

// autoBackupLoop — фоновий цикл одного сервера.
func (a *API) autoBackupLoop(serverID string) {
	defer func() {
		autoBackupState.mu.Lock()
		delete(autoBackupState.active, serverID)
		autoBackupState.mu.Unlock()
	}()

	const tick = 20 * time.Second
	started := time.Now()
	last := map[string]time.Time{}
	for {
		time.Sleep(tick)
		if !a.manager.IsRunning(serverID) {
			return
		}
		srv, ok := a.store.GetNoErr(serverID)
		if !ok {
			return
		}
		t := a.worldTarget(srv)
		var due []string
		for _, w := range ListWorlds(srv.Dir) {
			every := time.Duration(t.Config(w.Name).IntervalMin) * time.Minute
			if every <= 0 {
				continue
			}
			// Відлік іде від останньої автокопії, тож довгий інтервал не обнуляється з перезапуском.
			since := t.LastAuto(w.Name)
			if tried := last[w.Name]; tried.After(since) {
				since = tried
			}
			if since.IsZero() {
				since = started
			}
			if time.Since(since) >= every && t.Wants(w.Name, worldbackup.TriggerInterval) {
				due = append(due, w.Name)
				last[w.Name] = time.Now()
			}
		}
		a.copyWorlds(srv, due)
	}
}

// runTrigger копіює всі світи, яким потрібна копія за цією подією.
func (a *API) runTrigger(srv *Server, trigger worldbackup.Trigger) {
	t := a.worldTarget(srv)
	var due []string
	for _, w := range ListWorlds(srv.Dir) {
		if t.Wants(w.Name, trigger) {
			due = append(due, w.Name)
		}
	}
	a.copyWorlds(srv, due)
}

func (a *API) copyWorlds(srv *Server, worlds []string) {
	if len(worlds) == 0 {
		return
	}
	release := a.quiesce(srv.ID)
	defer release()
	for _, world := range worlds {
		info, err := a.copyWorld(srv, world, worldbackup.KindAuto)
		if err != nil {
			log.Printf("[servers] авто-бекап «%s» не вдався: %v", world, err)
			continue
		}
		log.Printf("[servers] авто-бекап «%s» створено: %s", world, info.Name)
	}
}

// copyWorld — одна копія з прогресом для UI.
func (a *API) copyWorld(srv *Server, world, kind string) (worldbackup.Info, error) {
	auto := kind == worldbackup.KindAuto
	notify := func(p BackupProgress) { a.notifyBackupProgress(srv.ID, p) }
	info, err := a.worldTarget(srv).Backup(world, kind, progressReporter(world, auto, notify))
	if err != nil {
		notify(BackupProgress{World: world, Stage: "error", Percent: -1, Error: err.Error(), Auto: auto})
		return info, err
	}
	notify(BackupProgress{World: world, Stage: "done", Files: info.Files, Done: info.Files, Percent: 100,
		Message: "Бекап створено", Path: info.Path, Auto: auto})
	a.backupMu.RLock()
	after := a.afterCopy
	a.backupMu.RUnlock()
	if after != nil {
		after(srv.ID, world)
	}
	return info, nil
}

// quiesce просить запущений сервер записати світ і не чіпати його, поки триває копія.
func (a *API) quiesce(serverID string) (release func()) {
	none := func() {}
	if !a.manager.IsRunning(serverID) {
		return none
	}
	var after uint64
	if lines := a.manager.GetServerConsoleSnapshot(serverID); len(lines) > 0 {
		after = lines[len(lines)-1].ID
	}
	if a.manager.SendCommand(serverID, "save-off") != nil {
		return none
	}
	release = func() { _ = a.manager.SendCommand(serverID, "save-on") }
	if a.manager.SendCommand(serverID, "save-all flush") != nil {
		return release
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && a.manager.IsRunning(serverID) {
		time.Sleep(250 * time.Millisecond)
		for _, l := range a.manager.GetServerConsoleSnapshot(serverID) {
			if l.ID > after && (strings.Contains(l.Text, "Saved the game") || strings.Contains(l.Text, "Saved the world")) {
				return release
			}
		}
	}
	return release
}
