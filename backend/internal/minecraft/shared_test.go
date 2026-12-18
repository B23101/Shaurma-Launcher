package minecraft

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Двоє чекають одну версію: обоє бачать прогрес, скасування одного не зупиняє другого.
func TestEnsureGameSharedCancelAffectsOnlyCaller(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "versions", "test-1")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	// Локальна версія без жодних завантажень — тест не ходить у мережу.
	if err := os.WriteFile(filepath.Join(dir, "test-1.json"),
		[]byte(`{"id":"test-1","downloads":{"client":{"url":"http://127.0.0.1:0/c.jar"}}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test-1.jar"), []byte("jar"), 0644); err != nil {
		t.Fatal(err)
	}
	inst := NewInstaller(base)
	inst.runMu.Lock()

	type call struct {
		seen   chan struct{}
		result chan error
		stop   atomic.Bool
	}
	start := func() *call {
		c := &call{seen: make(chan struct{}, 1), result: make(chan error, 1)}
		go func() {
			_, _, err := inst.EnsureGame("vanilla", "test-1", "", "", func(InstallProgress) {
				select {
				case c.seen <- struct{}{}:
				default:
				}
			}, c.stop.Load)
			c.result <- err
		}()
		select {
		case <-c.seen:
		case <-time.After(5 * time.Second):
			t.Fatal("немає прогресу")
		}
		return c
	}
	first, second := start(), start()

	first.stop.Store(true)
	if err := <-first.result; !errors.Is(err, ErrInstallCancelled) {
		t.Fatalf("перший: %v", err)
	}
	inst.runMu.Unlock()
	select {
	case err := <-second.result:
		if err != nil {
			t.Fatalf("другий: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("другий не завершився")
	}
}
