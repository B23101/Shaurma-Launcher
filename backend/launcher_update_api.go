package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/access"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/selfupdate"
	"shaurma-launcher-backend/internal/update"
)

// Стани оновлення лаунчера для інтерфейсу.
const (
	updNone        = ""
	updAvailable   = "available"
	updDownloading = "downloading"
	updReady       = "ready"
	updFailed      = "failed"
)

// LauncherUpdateView — що показати про оновлення лаунчера.
type LauncherUpdateView struct {
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Current string `json:"current"`
	Size    int64  `json:"size,omitempty"`
	Percent int    `json:"percent"`
	Error   string `json:"error,omitempty"`
	// UpdatedFrom — попередня версія, якщо лаунчер щойно оновився.
	UpdatedFrom string `json:"updatedFrom,omitempty"`
}

const (
	launcherUpdateFirst = 25 * time.Second
	launcherUpdateEvery = 30 * time.Minute

	updateNoticeFile = "update-notice.json" // пише оновлювач, якщо не зміг поставити версію
	updateSeenFile   = "update-seen.json"   // версія, з якою лаунчер запускався востаннє
)

var launcherUpd struct {
	mu      sync.Mutex
	view    LauncherUpdateView
	found   *selfupdate.Update
	loading bool
}

func (a *App) launcherUpdateClient() *selfupdate.Client {
	dir := a.cfg.InstallDir()
	_, err := os.Stat("/.flatpak-info")
	return &selfupdate.Client{
		Dir: dir, Current: readLauncherVersion(dir), Platform: runtime.GOOS + "-" + runtime.GOARCH,
		Flatpak: runtime.GOOS == "linux" && err == nil, Keyset: a.accessManager().Keyset,
	}
}

// startLauncherUpdates перевіряє нові версії, поки лаунчер відкритий.
func (a *App) startLauncherUpdates() {
	dir := a.cfg.InstallDir()
	if dir == "" || !access.Enabled() || isLocalOnlyBuild() {
		return
	}
	cur := readLauncherVersion(dir)
	launcherUpd.mu.Lock()
	launcherUpd.view = LauncherUpdateView{Current: cur, UpdatedFrom: noteSeenVersion(dir, cur)}
	if v, reason := readUpdateNotice(dir); v != "" && v != cur {
		launcherUpd.view.State, launcherUpd.view.Version, launcherUpd.view.Error = updFailed, v, reason
	}
	launcherUpd.mu.Unlock()
	go func() {
		defer crashguard.Recover("startLauncherUpdates")
		for wait := launcherUpdateFirst; ; wait = launcherUpdateEvery {
			time.Sleep(wait)
			if err := a.checkLauncherUpdate(); err != nil {
				log.Printf("launcher update: %v", err)
			}
		}
	}()
}

// checkLauncherUpdate шукає нову версію і, якщо автооновлення увімкнено, завантажує її у фоні.
func (a *App) checkLauncherUpdate() error {
	launcherUpd.mu.Lock()
	busy := launcherUpd.loading || launcherUpd.view.State == updReady
	launcherUpd.mu.Unlock()
	if busy {
		return nil
	}
	c := a.launcherUpdateClient()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s := a.cfg.GetSettings()
	u, err := c.Check(ctx, s.UpdateChannel)
	if err != nil || u == nil {
		return err
	}
	a.setLauncherUpdate(func(v *LauncherUpdateView) {
		launcherUpd.found = u
		if v.State == updFailed && v.Version == u.Version {
			return // причина невдачі важливіша за нагадування про ту саму версію
		}
		v.State, v.Version, v.Size, v.Error = updAvailable, u.Version, u.Size, ""
	})
	// Під час гри мережу не займаємо: завантажимо на наступній перевірці.
	if !s.AutoUpdate || a.sessionsM.AnyRunning() {
		return nil
	}
	return a.DownloadLauncherUpdate()
}

// setLauncherUpdate змінює стан і повідомляє інтерфейс.
func (a *App) setLauncherUpdate(fn func(*LauncherUpdateView)) {
	launcherUpd.mu.Lock()
	fn(&launcherUpd.view)
	v := launcherUpd.view
	launcherUpd.mu.Unlock()
	a.emit("launcher:update", v)
}

// GetLauncherUpdate — поточний стан оновлення лаунчера.
func (a *App) GetLauncherUpdate() LauncherUpdateView {
	launcherUpd.mu.Lock()
	defer launcherUpd.mu.Unlock()
	return launcherUpd.view
}

// DownloadLauncherUpdate завантажує знайдену версію; хід видно в події launcher:update.
func (a *App) DownloadLauncherUpdate() error {
	launcherUpd.mu.Lock()
	u := launcherUpd.found
	if u == nil || launcherUpd.loading {
		launcherUpd.mu.Unlock()
		if u == nil {
			return errors.New("немає оновлення для завантаження")
		}
		return nil
	}
	launcherUpd.loading = true
	launcherUpd.mu.Unlock()

	a.setLauncherUpdate(func(v *LauncherUpdateView) {
		v.State, v.Version, v.Size, v.Percent, v.Error = updDownloading, u.Version, u.Size, 0, ""
	})
	go func() {
		defer crashguard.Recover("DownloadLauncherUpdate")
		last := 0
		err := a.launcherUpdateClient().Download(context.Background(), u, func(done, total int64) {
			if pct := int(done * 100 / max(total, 1)); pct > last {
				last = pct
				a.setLauncherUpdate(func(v *LauncherUpdateView) { v.Percent = pct })
			}
		})
		a.setLauncherUpdate(func(v *LauncherUpdateView) {
			launcherUpd.loading = false
			if err != nil {
				v.State, v.Error = updFailed, err.Error()
				return
			}
			v.State, v.Percent = updReady, 100
		})
	}()
	return nil
}

// GetLauncherNotes — опис версії лаунчера (Markdown з релізу GitHub).
func (a *App) GetLauncherNotes(version string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.launcherUpdateClient().Notes(ctx, "v"+version)
}

// readUpdateNotice — версія, яку не вдалося поставити, і причина.
func readUpdateNotice(dir string) (version, reason string) {
	var n struct {
		Version string `json:"version"`
		Error   string `json:"error"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, updateNoticeFile))
	if err != nil || json.Unmarshal(raw, &n) != nil {
		return "", ""
	}
	return n.Version, n.Error
}

// noteSeenVersion запам'ятовує версію запуску й повертає попередню, якщо лаунчер відтоді оновився.
func noteSeenVersion(dir, current string) string {
	path := filepath.Join(dir, updateSeenFile)
	var seen struct {
		Version string `json:"version"`
	}
	raw, err := os.ReadFile(path)
	known := err == nil && json.Unmarshal(raw, &seen) == nil && seen.Version != ""
	if known && seen.Version == current {
		return ""
	}
	seen2, _ := json.Marshal(map[string]string{"version": current})
	_ = os.WriteFile(path, seen2, 0o644)
	if !known || update.Compare(current, seen.Version) <= 0 {
		return ""
	}
	return seen.Version
}
