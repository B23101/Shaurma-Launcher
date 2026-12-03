package sync

import (
	"context"
	"fmt"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

// Manager тримає всі активні Runner-сесії одночасно — по одній на packID.
type Manager struct {
	mu      sync.Mutex
	active  map[string]*activeSync
	onEvent func(p RunnerProgress)
	// changed закривається й замінюється новим при кожному старті синхронізації або Wake.
	changed chan struct{}
}

type activeSync struct {
	runner *Runner
	cancel context.CancelFunc
	done   chan struct{}
}

func NewManager(onEvent func(p RunnerProgress)) *Manager {
	return &Manager{
		active:  map[string]*activeSync{},
		onEvent: onEvent,
		changed: make(chan struct{}),
	}
}

// Start запускає синхронізацію збірки у фоні.
func (m *Manager) Start(runner *Runner, manifest *PackManifest, maxConcurrentDownloads int) (<-chan struct{}, error) {
	m.mu.Lock()
	if _, exists := m.active[runner.PackID]; exists {
		m.mu.Unlock()
		return nil, fmt.Errorf("збірка %s вже синхронізується", runner.PackID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	as := &activeSync{runner: runner, cancel: cancel, done: done}
	m.active[runner.PackID] = as
	m.wakeLocked()
	m.mu.Unlock()

	baseOnProgress := runner.OnProgress
	runner.OnProgress = func(p RunnerProgress) {
		if baseOnProgress != nil {
			baseOnProgress(p)
		}
		if m.onEvent != nil {
			m.onEvent(p)
		}
	}

	go func() {
		defer crashguard.Recover("Start")
		defer close(done)
		defer func() {
			m.mu.Lock()
			delete(m.active, runner.PackID)
			m.mu.Unlock()
		}()
		runner.Run(ctx, manifest, maxConcurrentDownloads)
	}()

	return done, nil
}

// Pause запитує м'яку зупинку для конкретної збірки (прогрес зберігається, кнопка в UI стане "Продовжити").
func (m *Manager) Pause(packID string) {
	m.mu.Lock()
	as, ok := m.active[packID]
	m.mu.Unlock()
	if ok {
		as.runner.Pause()
	}
}

// Cancel запитує повне скасування конкретної збірки.
func (m *Manager) Cancel(packID string) {
	m.mu.Lock()
	as, ok := m.active[packID]
	m.mu.Unlock()
	if ok {
		as.runner.Cancel()
	}
}

// PauseAll — викликається при закритті лаунчера/panic-recovery.
func (m *Manager) PauseAll() {
	m.mu.Lock()
	runners := make([]*Runner, 0, len(m.active))
	for _, as := range m.active {
		runners = append(runners, as.runner)
	}
	m.mu.Unlock()
	for _, r := range runners {
		r.Pause()
	}
}

func (m *Manager) wakeLocked() {
	close(m.changed)
	m.changed = make(chan struct{})
}

// Wake будить усіх, хто чекає в WaitStarted, щоб вони перевірили свою умову виходу.
func (m *Manager) Wake() {
	m.mu.Lock()
	m.wakeLocked()
	m.mu.Unlock()
}

// WaitStarted чекає, доки синхронізація packID стане активною. Повертає false, якщо минув timeout
// або failed() повернула true (її перевіряють після кожного Wake).
func (m *Manager) WaitStarted(packID string, timeout time.Duration, failed func() bool) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		m.mu.Lock()
		_, ok := m.active[packID]
		changed := m.changed
		m.mu.Unlock()
		if ok {
			return true
		}
		if failed != nil && failed() {
			return false
		}
		select {
		case <-changed:
		case <-timer.C:
			return false
		}
	}
}

// WaitFor блокується, доки активна синхронізація packID не завершиться.
func (m *Manager) WaitFor(packID string) {
	m.mu.Lock()
	as, ok := m.active[packID]
	m.mu.Unlock()
	if ok {
		<-as.done
	}
}

// WaitAll блокується.
func (m *Manager) WaitAll() {
	m.mu.Lock()
	dones := make([]chan struct{}, 0, len(m.active))
	for _, as := range m.active {
		dones = append(dones, as.done)
	}
	m.mu.Unlock()
	for _, d := range dones {
		<-d
	}
}

// HasActive — true, якщо хоч одна збірка зараз синхронізується.
func (m *Manager) HasActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active) > 0
}

// ActivePackIDs повертає список packID, що зараз синхронізуються.
func (m *Manager) ActivePackIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.active))
	for id := range m.active {
		ids = append(ids, id)
	}
	return ids
}

// IsActive — чи синхронізується конкретна збірка зараз.
func (m *Manager) IsActive(packID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.active[packID]
	return ok
}
