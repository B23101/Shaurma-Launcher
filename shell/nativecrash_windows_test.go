//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	nativeCrashTestEnv  = "SHAURMA_NATIVE_CRASH_TEST"
	nativeCrashDirEnv   = "SHAURMA_CRASH_LOGS_DIR"
	nativeCrashTestCode = 0xC0000374
)

// init виконується і в дитині: там він одразу вмикає запис збоїв і завершується так, ніби пам'ять пошкодив хтось інший.
func init() {
	if os.Getenv(nativeCrashTestEnv) != "1" {
		return
	}
	installNativeCrashReporter()
	raiseHeapCorruption()
}

// raiseHeapCorruption піднімає справжнє системне виключення 0xC0000374.
func raiseHeapCorruption() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setErrorMode := kernel32.NewProc("SetErrorMode")
	_, _, _ = setErrorMode.Call(0x0001 | 0x0002 | 0x8000)
	raise := kernel32.NewProc("RaiseException")
	_, _, _ = raise.Call(uintptr(nativeCrashTestCode), 0, 0, 0)
	os.Exit(99)
}

func TestNativeCrashReporterWritesReport(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=TestNativeCrashReporterWritesReport")
	cmd.Env = append(os.Environ(),
		nativeCrashTestEnv+"=1",
		nativeCrashDirEnv+"="+dir,
	)
	out, err := cmd.CombinedOutput()

	code := 0
	var exit *exec.ExitError
	switch {
	case err == nil:
		t.Fatalf("дитина завершилась «нормально» — виключення не спрацювало.\nвивід:\n%s", out)
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("не вдалось запустити дитину: %v", err)
	}
	if code == 0 {
		t.Fatalf("код виходу дитини = 0 — очікували аварійне завершення.\nвивід:\n%s", out)
	}
	t.Logf("дитина завершилась з кодом 0x%08X", uint32(code))

	t.Setenv(nativeCrashDirEnv, dir)
	path := filepath.Join(nativeCrashLogsDir(), "crash-native.log")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("звіт %s не створено: %v\nвивід дитини:\n%s", path, err, out)
	}
	report := string(b)
	for _, want := range []string{"STATUS_HEAP_CORRUPTION", "код:", "адреса:", "потік:", "+0x"} {
		if !strings.Contains(report, want) {
			t.Errorf("у звіті немає %q:\n%s", want, report)
		}
	}
	if !strings.Contains(report, "exe:") {
		t.Errorf("у звіті немає шляху до exe:\n%s", report)
	}
	if dumps := nativeDumpList(dir); len(dumps) == 0 {
		t.Errorf("міні-дамп не записано (dbghelp недоступний?): директорія %s", dir)
	} else {
		t.Logf("звіт і дамп записано: %v", dumps)
	}
}
