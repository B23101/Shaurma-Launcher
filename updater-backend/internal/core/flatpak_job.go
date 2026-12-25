package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Встановлення пакета йде окремим процесом на хості, а не дочірнім процесом лаунчера: якщо вікно закриється
// чи впаде, flatpak спокійно закінчить роботу. Стан процес пише у файли теки update-job, які бачать обидва боки.

const flatpakJobDir = "update-job"

const (
	flatpakJobPoll  = 250 * time.Millisecond
	flatpakJobLimit = 30 * time.Minute
)

// jobScript: $1 — тека стану, далі команда. Записує pid, журнал і код завершення.
const jobScript = `d="$1"; shift
( trap "" HUP PIPE
  LC_ALL=C "$@" >"$d/log" 2>&1 </dev/null &
  p=$!; echo "$p" >"$d/pid"; wait "$p"; echo "$?" >"$d/result.tmp"; mv "$d/result.tmp" "$d/result"
) >/dev/null 2>&1 </dev/null &`

// hostInstall запускає команду flatpak на хості й чекає її завершення. Змінна — щоб тести могли підмінити хост.
var hostInstall = func(ctx context.Context, dir string, args []string) error {
	job := filepath.Join(dir, flatpakJobDir)
	if err := os.RemoveAll(job); err != nil {
		return err
	}
	if err := os.MkdirAll(job, 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "flatpak-spawn", append([]string{"--host", "sh", "-c", jobScript, "sh", job}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("flatpak-spawn: %v: %s", err, tail(strings.TrimSpace(string(out)), 400))
	}
	return waitFlatpakJob(ctx, job)
}

// waitFlatpakJob чекає код завершення. Процес, який зник без результату, вважається невдалим.
func waitFlatpakJob(ctx context.Context, job string) error {
	started, lastAlive := time.Now(), time.Now()
	for {
		if raw, err := os.ReadFile(filepath.Join(job, "result")); err == nil {
			if code := strings.TrimSpace(string(raw)); code != "0" {
				return fmt.Errorf("flatpak: exit status %s: %s", code, flatpakJobError(job))
			}
			return nil
		}
		if time.Since(lastAlive) > 5*time.Second {
			if !flatpakJobAlive(ctx, job) {
				if _, err := os.Stat(filepath.Join(job, "result")); err != nil {
					return errors.New("встановлення перервано: " + flatpakJobError(job))
				}
				continue
			}
			lastAlive = time.Now()
		}
		if time.Since(started) > flatpakJobLimit {
			return errors.New("встановлення триває надто довго")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(flatpakJobPoll):
		}
	}
}

// flatpakJobAlive — чи працює ще процес встановлення на хості.
func flatpakJobAlive(ctx context.Context, job string) bool {
	raw, err := os.ReadFile(filepath.Join(job, "pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		return false
	}
	_, err = hostCommand(ctx, "kill", "-0", strconv.Itoa(pid))
	return err == nil
}

// flatpakJobError — рядки помилок із журналу, а якщо їх немає — кінець журналу.
func flatpakJobError(job string) string {
	raw, _ := os.ReadFile(filepath.Join(job, "log"))
	var errs []string
	for _, l := range strings.Split(string(raw), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(strings.ToLower(l), "error:") {
			errs = append(errs, l)
		}
	}
	if len(errs) > 0 {
		return tail(strings.Join(errs, "; "), 400)
	}
	return tail(strings.TrimSpace(string(raw)), 400)
}

// resumeFlatpakJob підхоплює встановлення, яке почав попередній запуск. true — нову версію вже розгорнуто
// і лаунчер треба перезапустити.
func resumeFlatpakJob(ctx context.Context, dir string, cb Callbacks) (info flatpakInfo, version string, ok bool) {
	p, pending := loadFlatpakPending(dir)
	job := filepath.Join(dir, flatpakJobDir)
	if !pending || p.Failed || !flatpakJobAlive(ctx, job) {
		return info, "", false
	}
	updateLog(dir, "flatpak: продовжуємо чекати встановлення %s", p.Target)
	notify(cb, StatusInstalling, cb.tr("Завершуємо встановлення %s…", "Finishing the installation of %s…", p.Target))
	if err := waitFlatpakJob(ctx, job); err != nil {
		updateLog(dir, "flatpak: %v", err)
		return info, "", false
	}
	info, err := readFlatpakInfo()
	if err != nil {
		return info, "", false
	}
	for _, system := range []bool{false, true} {
		info.System = system
		if got, _, err := installedFlatpakVersion(ctx, info); err == nil && compareTarget(got, p.Target) {
			return info, got, true
		}
	}
	return info, "", false
}
