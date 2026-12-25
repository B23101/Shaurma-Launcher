package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/installlog"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/sysinfo"
)

const installLogTail = 64 * 1024

func (a *App) installs() *installlog.Log {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.installLog == nil {
		a.installLog = installlog.Open(filepath.Join(a.cfg.Dir(), "install-journal.json"), func() { bridgeEmit("installs:changed", "null") })
	}
	return a.installLog
}

// observeInstall перекладає події прогресу в журнал встановлень. raw — уже серіалізований payload.
func (a *App) observeInstall(name string, raw []byte) {
	if a.cfg == nil {
		return
	}
	switch name {
	case "sync:progress":
		var p struct {
			PackID, PackName, Mode, Stage, CurrentFile, ErrorMsg string
			FilesTotal, FilesCompleted, OverallPercent           int
			BytesTotal, BytesDownloaded                          int64
			Done                                                 bool
		}
		if json.Unmarshal(raw, &p) != nil || p.PackID == "" {
			return
		}
		state := map[string]string{"running": installlog.Running, "paused": installlog.Paused, "error": installlog.Failed,
			"cancelled": installlog.Cancelled, "complete": installlog.Done}[p.Mode]
		if state == "" {
			return
		}
		a.installs().Observe(installlog.Event{Kind: installlog.KindPack, Target: p.PackID, Title: p.PackName, State: state,
			Stage: p.Stage, File: p.CurrentFile, Err: p.ErrorMsg, Percent: p.OverallPercent,
			Files: p.FilesCompleted, FilesTotal: p.FilesTotal, Bytes: p.BytesDownloaded, BytesTotal: p.BytesTotal})
	case "download:error":
		var p struct{ PackID, Message string }
		if json.Unmarshal(raw, &p) == nil && p.PackID != "" {
			a.installs().Observe(installlog.Event{Kind: installlog.KindPack, Target: p.PackID, State: installlog.Failed, Err: p.Message})
		}
	case "migrate:progress":
		var p struct {
			Launcher, PackID, PackName, Stage, Error string
			FilesDone, FilesTotal                    int
		}
		if json.Unmarshal(raw, &p) != nil || p.PackID == "" {
			return
		}
		ev := installlog.Event{Kind: installlog.KindMigrate, Target: p.Launcher + ":" + p.PackID, Title: p.PackName,
			State: installlog.Running, Stage: p.Stage, Percent: pctOf(p.FilesDone, p.FilesTotal), Files: p.FilesDone, FilesTotal: p.FilesTotal}
		switch p.Stage {
		case "done":
			ev.State, ev.Stage = installlog.Done, ""
		case "error":
			ev.State, ev.Stage, ev.Err = installlog.Failed, "", p.Error
		}
		a.installs().Observe(ev)
	case "server:install-progress":
		var p struct {
			ServerID, Message string
			Percent           int
		}
		if json.Unmarshal(raw, &p) == nil && p.ServerID != "" {
			a.installs().Observe(installlog.Event{Kind: installlog.KindServer, Target: p.ServerID, Title: a.activityServerName(p.ServerID),
				State: installlog.Running, Stage: "installing", File: p.Message, Percent: p.Percent})
		}
	case "server:status":
		var p struct{ ServerID, Status, LastError string }
		if json.Unmarshal(raw, &p) != nil || p.ServerID == "" || p.Status == "installing" {
			return
		}
		ev := installlog.Event{Kind: installlog.KindServer, Target: p.ServerID, State: installlog.Done}
		if p.Status == "error" {
			ev.State, ev.Err = installlog.Failed, firstNonEmpty(p.LastError, "error")
		}
		a.installs().Observe(ev)
	}
}

// noteGameInstall записує встановлення файлів гри. Запуск, якому нічого докачувати, у журнал не потрапляє.
func (a *App) noteGameInstall(build *launchBuild, p minecraft.InstallProgress) {
	switch p.Stage {
	case "client", "libraries", "assets":
		a.installs().Observe(installlog.Event{Kind: installlog.KindMinecraft, Target: build.ID, State: installlog.Running,
			Title: fmt.Sprintf("%s · Minecraft %s", build.Name, build.MCVersion), Stage: p.Stage, File: p.Message, Percent: p.Percent})
	}
}

func (a *App) endGameInstall(build *launchBuild, err error) {
	ev := installlog.Event{Kind: installlog.KindMinecraft, Target: build.ID, State: installlog.Done}
	switch {
	case isLaunchCancelled(err):
		ev.State = installlog.Cancelled
	case err != nil:
		// Збій міг статися ще до першого файлу — запис усе одно потрібен.
		a.installs().Begin(installlog.Event{Kind: installlog.KindMinecraft, Target: build.ID, Title: fmt.Sprintf("%s · Minecraft %s", build.Name, build.MCVersion)})
		ev.State, ev.Err = installlog.Failed, err.Error()
	}
	a.installs().Observe(ev)
}

// InstallJobView — запис журналу для інтерфейсу.
type InstallJobView struct {
	installlog.Job
	CanRetry bool `json:"canRetry"`
}

func (a *App) canRetryInstall(j installlog.Job) bool {
	switch j.State {
	case installlog.Failed, installlog.Interrupted, installlog.Cancelled:
	default:
		return false
	}
	_, exists := a.customPacks.Get(j.Target)
	switch j.Kind {
	case installlog.KindUpdate:
		return exists && j.Retry.VersionID != ""
	case installlog.KindPack:
		if exists {
			return true
		}
		if j.Retry.Archive != "" {
			_, err := os.Stat(j.Retry.Archive)
			return err == nil
		}
		_, err := a.packByID(j.Target)
		return err == nil
	}
	return false
}

// ListInstalls — журнал встановлень від найновішого.
func (a *App) ListInstalls() []InstallJobView {
	jobs := a.installs().List()
	out := make([]InstallJobView, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, InstallJobView{Job: j, CanRetry: a.canRetryInstall(j)})
	}
	return out
}

// RetryInstall повторює невдале встановлення.
func (a *App) RetryInstall(id string) error {
	j, ok := a.installs().Get(id)
	if !ok || !a.canRetryInstall(j) {
		return errors.New("це встановлення не можна повторити")
	}
	if j.Kind == installlog.KindUpdate {
		_, err := a.UpdatePackFromSource(j.Target, j.Retry.VersionID)
		return err
	}
	if _, exists := a.customPacks.Get(j.Target); !exists && j.Retry.Archive != "" {
		detected, err := custompack.DetectArchive(j.Retry.Archive)
		if err != nil {
			return err
		}
		_, err = a.ImportModpackArchive(j.Retry.Archive, detected, j.Retry.Name, j.Retry.Color, "", j.Retry.Icon)
		return err
	}
	a.DownloadPack(j.Target)
	return nil
}

// ClearInstalls очищає журнал встановлень.
func (a *App) ClearInstalls() { a.installs().Clear() }

// GetInstallReport — звіт для підтримки без приватних даних.
func (a *App) GetInstallReport(id string) (string, error) {
	j, ok := a.installs().Get(id)
	if !ok {
		return "", errors.New("запис журналу не знайдено")
	}
	s := sysinfo.Collect(a.cfg.Dir())
	env := []string{"Launcher: " + a.GetVersion()}
	if data, err := json.Marshal(s); err == nil {
		env = append(env, "System: "+string(data))
	}
	return ai.ForSharing(j.Report(env, a.launcherLogTail()), a.aiPrivateValues()), nil
}

// launcherLogTail — кінець найновішого журналу лаунчера.
func (a *App) launcherLogTail() string {
	files, _ := filepath.Glob(filepath.Join(a.cfg.LogsDir(), "*.log"))
	newest, at := "", int64(0)
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.ModTime().UnixNano() > at {
			newest, at = f, fi.ModTime().UnixNano()
		}
	}
	if newest == "" {
		return ""
	}
	txt, _ := tailFile(newest, installLogTail)
	return txt
}
