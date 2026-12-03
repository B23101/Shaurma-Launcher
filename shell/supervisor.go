package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	supEnv        = "SHAURMA_SUPERVISED"
	supOffEnv     = "SHAURMA_NO_SUPERVISOR"
	supRestartEnv = "SHAURMA_RESTARTED"
	supSafeEnv    = "SHAURMA_SAFE_MODE"
	supHiddenFile = "window_hidden.flag"

	supHealthyRun = 60 * time.Second

	supSafeAfter = 2

	supBackoffMin = 2 * time.Second
	supBackoffMax = 30 * time.Second
)

// supState — політика перезапусків.
type supState struct {
	consecutive int
	backoff     time.Duration
	safeMode    bool
}

func newSupState() supState { return supState{backoff: supBackoffMin} }

// afterCrash опрацьовує один аварійний вихід і повертає паузу перед наступним стартом та чи було щойно ввімкнено безпечний режим.
func (s *supState) afterCrash(uptime time.Duration) (delay time.Duration, enteredSafeMode bool) {
	if uptime >= supHealthyRun {
		s.consecutive, s.backoff, s.safeMode = 0, supBackoffMin, false
	} else {
		s.consecutive++
	}
	if s.consecutive >= supSafeAfter && !s.safeMode {
		s.safeMode = true
		s.backoff = supBackoffMin
		enteredSafeMode = true
	}
	delay = s.backoff
	if s.backoff < supBackoffMax {
		s.backoff *= 2
		if s.backoff > supBackoffMax {
			s.backoff = supBackoffMax
		}
	}
	return delay, enteredSafeMode
}

// superviseIfParent — викликати у main() одразу після initCrashLog.
func superviseIfParent() {
	if os.Getenv(supEnv) != "" || os.Getenv(supOffEnv) != "" || waitPIDFromArgs(os.Args) != 0 {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	args := os.Args[1:]
	st := newSupState()
	restarted := false
	setWindowHiddenMarker(false)
	for {
		cmd := exec.Command(exe, args...)
		cmd.Dir = exeDir()
		env := append(os.Environ(), supEnv+"=1")
		if restarted {
			env = append(env, supRestartEnv+"=1")
		}
		if st.safeMode {
			env = append(env, supSafeEnv+"=1")
		}
		cmd.Env = env
		cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, os.Stdout, os.Stderr
		started := time.Now()
		if err := cmd.Start(); err != nil {
			bootstrapLog(exeDir(), "supervisor: старт дочірнього: %v — працюю без нагляду", err)
			return
		}
		err := cmd.Wait()
		if err == nil {
			os.Exit(0)
		}
		bootstrapLog(exeDir(), "supervisor: дочірній процес завершився аварійно: %v%s", err, nativeCrashHint(exeDir()))
		delay, enteredSafeMode := st.afterCrash(time.Since(started))
		if enteredSafeMode {
			bootstrapLog(exeDir(), "supervisor: %d збоїв підряд — перезапуск у БЕЗПЕЧНОМУ РЕЖИМІ "+
				"(SHAURMA_SAFE_MODE=1: без GPU, без опитування буфера обміну, без Discord RPC/таскбара)", st.consecutive)
		}
		bootstrapLog(exeDir(), "supervisor: перезапуск через %s (безпечний режим: %v)", delay, st.safeMode)
		time.Sleep(delay)
		args = restartArgs(args, windowHiddenMarkerSet())
		restarted = true
	}
}

// restartArgs — аргументи перезапуску після збою.
func restartArgs(args []string, windowHidden bool) []string {
	out := make([]string, 0, len(args)+1)
	for _, a := range args {
		if a != "--background" {
			out = append(out, a)
		}
	}
	if windowHidden {
		out = append(out, "--background")
	}
	return out
}

// Маркер «головне вікно сховане»: його ставить shell (windowOp hide / фоновий старт) і знімає при show.
func windowHiddenMarkerPath() string { return filepath.Join(exeDir(), supHiddenFile) }

func windowHiddenMarkerSet() bool {
	_, err := os.Stat(windowHiddenMarkerPath())
	return err == nil
}

func setWindowHiddenMarker(hidden bool) {
	if hidden {
		_ = os.WriteFile(windowHiddenMarkerPath(), []byte("1"), 0o644)
		return
	}
	_ = os.Remove(windowHiddenMarkerPath())
}

// withoutEnv повертає копію середовища без змінної key.
func withoutEnv(env []string, key string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if len(kv) > len(key) && kv[:len(key)+1] == key+"=" {
			continue
		}
		out = append(out, kv)
	}
	return out
}
