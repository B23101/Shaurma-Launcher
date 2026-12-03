package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Завершення лаунчера. Зупинка бекенду має межу часу, а процес гарантовано виходить, навіть якщо щось зависло:
// інакше процес без вікон тримав би «один екземпляр», і ярлик більше не відкривав би лаунчер.
const (
	moduleShutdownTimeout = 8 * time.Second
	exitWatchdogTimeout   = 15 * time.Second
)

var (
	quitting      atomic.Bool
	relaunchMu    sync.Mutex
	relaunchArgsQ []string
	relaunchWant  bool
)

// shutdownShell — OnShutdown: зупинка активного модуля (backend або updater) з обмеженням часу.
func shutdownShell() {
	quitting.Store(true)
	go exitWatchdog(exitWatchdogTimeout)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				logShellPanic("shutdownModule", r, debug.Stack())
			}
		}()
		if current != nil {
			current.shutdownModule()
		}
	}()
	select {
	case <-done:
	case <-time.After(moduleShutdownTimeout):
		bootstrapLog(exeDir(), "зупинка модуля триває понад %s — лаунчер завершується без очікування", moduleShutdownTimeout)
	}
	trayDestroy()
}

// exitWatchdog завершує процес, якщо після початку виходу він досі живий.
func exitWatchdog(after time.Duration) {
	time.Sleep(after)
	bootstrapLog(exeDir(), "лаунчер не завершився за %s після закриття — примусовий вихід", after)
	finishExit()
}

// queueRelaunchDuringQuit запам'ятовує запуск лаунчера, що прийшов, поки цей процес закривається.
// Повертає false, якщо процес не закривається і запуск треба обробити як звичайно.
func queueRelaunchDuringQuit(args []string) bool {
	if !quitting.Load() {
		return false
	}
	relaunchMu.Lock()
	relaunchArgsQ = secondInstanceArgs(args)
	relaunchWant = true
	relaunchMu.Unlock()
	return true
}

// secondInstanceArgs прибирає з аргументів другого екземпляра шлях до exe (він іде першим).
func secondInstanceArgs(args []string) []string {
	if len(args) > 0 && (strings.EqualFold(filepath.Ext(args[0]), ".exe") || filepath.IsAbs(args[0])) {
		args = args[1:]
	}
	return append([]string(nil), args...)
}

// finishExit відкриває лаунчер знову, якщо його запускали під час закриття, і завершує процес.
func finishExit() {
	relaunchMu.Lock()
	want, args := relaunchWant, relaunchArgsQ
	relaunchWant = false
	relaunchMu.Unlock()
	if want {
		if exe, err := os.Executable(); err == nil {
			cmd := exec.Command(exe, append(stripWaitPIDArg(args), waitPIDFlag, strconv.Itoa(os.Getpid()))...)
			cmd.Dir = exeDir()
			cmd.Env = withoutEnv(os.Environ(), supEnv)
			if cmd.Start() == nil {
				_ = cmd.Process.Release()
			}
		}
	}
	os.Exit(0)
}
