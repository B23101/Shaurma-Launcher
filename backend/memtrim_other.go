//go:build !linux

package main

import (
	"runtime/debug"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

const memReleaseInterval = 15 * time.Second

var (
	memReleaseMu   sync.Mutex
	memReleaseLast time.Time
)

// maybeReleaseMemory повертає пам'ять ОС, але не частіше ніж раз на memReleaseInterval.
func maybeReleaseMemory() {
	memReleaseMu.Lock()
	if time.Since(memReleaseLast) < memReleaseInterval {
		memReleaseMu.Unlock()
		return
	}
	memReleaseLast = time.Now()
	memReleaseMu.Unlock()
	go func() {
		defer crashguard.Recover("releaseMemoryNow")
		releaseMemoryNow()
	}()
}

// releaseMemoryNow — негайне повернення пам'яті (без тротлінгу).
func releaseMemoryNow() {
	debug.FreeOSMemory()
}
