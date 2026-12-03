// autobackup.go — періодичні (автоматичні) бекапи світів запущеного сервера.
package servers

import (
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

// autoBackupState — маленький реєстр фонових циклів.
var autoBackupState = struct {
	mu     sync.Mutex
	last   map[string]time.Time
	active map[string]bool
}{last: map[string]time.Time{}, active: map[string]bool{}}

// scheduleAutoBackup запускає фоновий цикл авто-бекапів для сервера.
func (a *API) scheduleAutoBackup(serverID string) {
	autoBackupState.mu.Lock()
	if autoBackupState.active[serverID] {
		autoBackupState.mu.Unlock()
		return
	}
	autoBackupState.active[serverID] = true
	autoBackupState.last[serverID] = time.Now()
	autoBackupState.mu.Unlock()

	{
		_f, _a0 := a.autoBackupLoop, serverID
		go func() {
			defer crashguard.Recover("a.autoBackupLoop")
			_f(_a0)
		}()
	}
}

// autoBackupLoop — фоновий цикл одного сервера.
func (a *API) autoBackupLoop(serverID string) {
	defer func() {
		autoBackupState.mu.Lock()
		delete(autoBackupState.active, serverID)
		delete(autoBackupState.last, serverID)
		autoBackupState.mu.Unlock()
	}()

	const tick = 20 * time.Second
	for {
		time.Sleep(tick)
		if !a.manager.IsRunning(serverID) {
			return
		}
		srv, ok := a.store.GetNoErr(serverID)
		if !ok {
			return
		}
		cfg := srv.AutoBackup
		if !cfg.Enabled || cfg.IntervalMin <= 0 {
			continue
		}
		interval := time.Duration(cfg.IntervalMin) * time.Minute

		autoBackupState.mu.Lock()
		last := autoBackupState.last[serverID]
		autoBackupState.mu.Unlock()
		if !last.IsZero() && time.Since(last) < interval {
			continue
		}

		autoBackupState.mu.Lock()
		autoBackupState.last[serverID] = time.Now()
		autoBackupState.mu.Unlock()

		a.runAutoBackups(srv, cfg)
	}
}

// runAutoBackups — власне «зробити бекапи + прибрати зайве».
func (a *API) runAutoBackups(srv *Server, cfg BackupConfig) {
	worlds := autoBackupWorlds(srv, cfg)
	if len(worlds) == 0 {
		return
	}
	mu := a.backupLock(srv.ID)
	mu.Lock()
	defer mu.Unlock()
	backupsDir := filepath.Join(srv.Dir, ".shaurma", "backups")

	for _, world := range worlds {
		if cfg.MaxPerDay > 0 && backupsCreatedToday(backupsDir, world) >= cfg.MaxPerDay {
			log.Printf("[servers] авто-бекап «%s» пропущено: ліміт %d на добу вичерпано", world, cfg.MaxPerDay)
			continue
		}
		path, err := CreateBackupWithProgress(srv.Dir, world, backupsDir, true, func(p BackupProgress) {
			a.notifyBackupProgress(srv.ID, p)
		})
		if err != nil {
			log.Printf("[servers] авто-бекап «%s» не вдався: %v", world, err)
			continue
		}
		log.Printf("[servers] авто-бекап «%s» створено: %s", world, filepath.Base(path))
		pruneBackups(backupsDir, world, cfg)
	}
}

// autoBackupWorlds — які світи копіювати.
func autoBackupWorlds(srv *Server, cfg BackupConfig) []string {
	if w := filepath.Clean(cfg.WorldDir); w != "" && w != "." {
		if _, err := os.Stat(filepath.Join(srv.Dir, w)); err == nil {
			return []string{filepath.Base(w)}
		}
	}
	var out []string
	for _, w := range ListWorlds(srv.Dir) {
		out = append(out, w.Name)
	}
	return out
}

// backupsCreatedToday — скільки бекапів світу вже створено сьогодні (за локальною датою файлу).
func backupsCreatedToday(backupsDir, world string) int {
	dayStart := startOfToday()
	n := 0
	for _, b := range ListBackups(backupsDir, world, backupsDir) {
		if !b.Created.Before(dayStart) {
			n++
		}
	}
	return n
}

func startOfToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

// pruneBackups — автоочищення після створення копії.
func pruneBackups(backupsDir, world string, cfg BackupConfig) {
	if cfg.KeepCount <= 0 && cfg.KeepDays <= 0 {
		return
	}
	all := ListBackups(backupsDir, world, backupsDir)
	if len(all) == 0 {
		return
	}
	cutoff := time.Time{}
	if cfg.KeepDays > 0 {
		cutoff = time.Now().AddDate(0, 0, -cfg.KeepDays)
	}
	for i, b := range all {
		drop := false
		if cfg.KeepCount > 0 && i >= cfg.KeepCount {
			drop = true
		}
		if !cutoff.IsZero() && b.Created.Before(cutoff) {
			drop = true
		}
		if drop {
			if err := DeleteBackup(backupsDir, b.ID); err == nil {
				log.Printf("[servers] авто-очищення бекапів «%s»: видалено %s", world, b.Name)
			}
		}
	}
}
