package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// waitPIDFlag — прапорець командного рядка, яким relaunchExe повідомляє новому процесу PID процесу-попередника.
const waitPIDFlag = "--wait-pid"

// relaunchWaitTimeout — максимум, скільки новий процес чекає завершення попереднього.
const relaunchWaitTimeout = 60 * time.Second

// relaunchWaitPoll — інтервал опитування живості попереднього процесу.
const relaunchWaitPoll = 50 * time.Millisecond

// waitPIDFromArgs витягує PID з "--wait-pid <pid>" серед аргументів.
func waitPIDFromArgs(args []string) int {
	found := 0
	for i := 0; i < len(args)-1; i++ {
		if args[i] != waitPIDFlag {
			continue
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(args[i+1])); err == nil && pid > 0 {
			found = pid
		}
	}
	return found
}

// stripWaitPIDArg прибирає з аргументів усі пари "--wait-pid <pid>".
func stripWaitPIDArg(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == waitPIDFlag {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// relaunchArgs — аргументи для нового процесу при самоперезапуску.
func relaunchArgs(in []string, windowHidden bool, pid int) []string {
	args := restartArgs(stripWaitPIDArg(in), windowHidden)
	return append(args, waitPIDFlag, strconv.Itoa(pid))
}

func waitForPreviousInstance() {
	pid := waitPIDFromArgs(os.Args)
	if pid == 0 {
		return
	}
	deadline := time.Now().Add(relaunchWaitTimeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(relaunchWaitPoll)
	}
	bootstrapLog(exeDir(),
		"relaunch: попередній процес %d ще живий через %s — продовжую старт (можливий single-instance конфлікт)",
		pid, relaunchWaitTimeout)
}
