package sync

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitStartedWakesOnStart(t *testing.T) {
	m := NewManager(nil)
	go func() {
		time.Sleep(20 * time.Millisecond)
		m.mu.Lock()
		m.active["p"] = &activeSync{done: make(chan struct{})}
		m.wakeLocked()
		m.mu.Unlock()
	}()
	begin := time.Now()
	if !m.WaitStarted("p", 5*time.Second, nil) {
		t.Fatal("старт не помічено")
	}
	if time.Since(begin) > 2*time.Second {
		t.Fatal("очікування не прокинулось одразу після старту")
	}
}

func TestWaitStartedStopsOnFailure(t *testing.T) {
	m := NewManager(nil)
	var failed atomic.Bool
	go func() {
		time.Sleep(20 * time.Millisecond)
		failed.Store(true)
		m.Wake()
	}()
	if m.WaitStarted("p", 5*time.Second, failed.Load) {
		t.Fatal("має повернути false після невдачі")
	}
}

func TestWaitStartedTimeout(t *testing.T) {
	m := NewManager(nil)
	if m.WaitStarted("p", 30*time.Millisecond, nil) {
		t.Fatal("має повернути false після тайм-ауту")
	}
}
