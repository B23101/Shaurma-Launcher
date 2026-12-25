//go:build !windows

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runJob запускає сценарій встановлення прямо, без flatpak-spawn.
func runJob(t *testing.T, args ...string) string {
	t.Helper()
	job := t.TempDir()
	prev := hostCommand
	hostCommand = func(ctx context.Context, a ...string) ([]byte, error) {
		return exec.CommandContext(ctx, a[0], a[1:]...).Output()
	}
	t.Cleanup(func() { hostCommand = prev })
	started := time.Now()
	if out, err := exec.Command("sh", append([]string{"-c", jobScript, "sh", job}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if time.Since(started) > time.Second {
		t.Fatal("сценарій має повертатися одразу, а робота — тривати окремо")
	}
	return job
}

func TestFlatpakJobOutlivesCaller(t *testing.T) {
	job := runJob(t, "sh", "-c", "sleep 1; echo done; printf '%s' \"$LC_ALL\"")
	for i := 0; i < 20 && !flatpakJobAlive(context.Background(), job); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !flatpakJobAlive(context.Background(), job) {
		t.Fatal("процес мав працювати після виходу запускача")
	}
	if err := waitFlatpakJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(job, "log")); string(raw) != "done\nC" {
		t.Fatalf("журнал: %q", raw)
	}
}

func TestFlatpakJobReportsError(t *testing.T) {
	job := runJob(t, "sh", "-c", "echo Installing; echo 'error: No such file' >&2; exit 3")
	err := waitFlatpakJob(context.Background(), job)
	if err == nil || !strings.Contains(err.Error(), "exit status 3: error: No such file") {
		t.Fatalf("помилка: %v", err)
	}
}
