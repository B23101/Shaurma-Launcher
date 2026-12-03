//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// gpuSafeModeEnv — env-прапорець.
const gpuSafeModeEnv = "SHAURMA_NO_HARDWARE_ACCELERATION"

// gpuCrashMarkerName — маркер «пробний запуск не дожив до штатного завершення».
const gpuCrashMarkerName = ".gpu-crash"

// gpuStartupProbe — рішення, прийняте на старті цього процесу.
var gpuStartupProbe bool

func gpuSafeModeRequested() bool {
	return envFlagTrue(gpuSafeModeEnv)
}

// gpuProbeActive — чи має цей запуск працювати у пробному режимі.
func gpuProbeActive() bool {
	if envFlagTrue("SHAURMA_NO_GPU_RECOVERY") {
		return false
	}
	if envFlagTrue("SHAURMA_FORCE_GPU") ||
		envFlagTrue("SHAURMA_FORCE_SOFTWARE") ||
		gpuSafeModeRequested() ||
		lowMemoryModeEnabled() {
		return false
	}
	if !hasWorkingGPU() {
		return false
	}
	return !gpuCrashMarkerExists()
}

// gpuCrashMarkerPath — шлях до маркера ("" = теки exe не знайшли, механізм відключається).
func gpuCrashMarkerPath() string {
	dir := exeDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, gpuCrashMarkerName)
}

func gpuCrashMarkerExists() bool {
	p := gpuCrashMarkerPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// writeGPUCrashMarker створює маркер.
func writeGPUCrashMarker() bool {
	p := gpuCrashMarkerPath()
	if p == "" {
		return false
	}
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return false
	}
	content := fmt.Sprintf("pid=%d\nstarted=%s\n", os.Getpid(), time.Now().Format(time.RFC3339))
	return os.WriteFile(p, []byte(content), 0o644) == nil
}

func removeGPUCrashMarker() {
	if p := gpuCrashMarkerPath(); p != "" {
		_ = os.Remove(p)
	}
}

func recoverGPUStartup() {
	gpuStartupProbe = gpuProbeActive()
	if gpuStartupProbe {
		writeGPUCrashMarker()
	}
	if gpuSafeModeRequested() {
		println("GPU: safe mode (aparatne pryskorennia vymkneno) — " + gpuSafeModeEnv + "=1")
	} else if gpuStartupProbe {
		println("GPU: probe startup (hardware acceleration on, crash marker set)")
	}
}

// recoverGPUStartupRecover — defer у main(), зареєстрований після стандартного defer з showStartupCrashDialog.
func recoverGPUStartupRecover() {
	r := recover()
	if r == nil {
		return
	}
	stack := fmt.Sprintf("%v", r)
	if !gpuStartupProbe {
		showStartupCrashDialog(stack)
		os.Exit(1)
	}
	if writeGPUCrashMarker() {
		if err := relaunchInGPUSafeMode(); err == nil {
			return
		}
	}
	showStartupCrashDialog(stack + "\n\n(gpu safe-mode relaunch failed — next start will use software rendering)")
	os.Exit(1)
}

// relaunchInGPUSafeMode — exec(3) себе ж із env-прапорцем безпечного режиму.
func relaunchInGPUSafeMode() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	env := append(os.Environ(), gpuSafeModeEnv+"=1")
	argv := append([]string{os.Args[0]}, os.Args[1:]...)
	return syscall.Exec(exe, argv, env)
}
