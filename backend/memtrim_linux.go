//go:build linux

package main

/*
#include <stdlib.h>
#if defined(__GLIBC__)
#include <malloc.h>
static void shaurma_malloc_trim(void) { malloc_trim(0); }
#else
// musl та інші libc не мають malloc_trim — там це просто no-op.
static void shaurma_malloc_trim(void) {}
#endif
*/
import "C"

import (
	"runtime/debug"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

const memReleaseInterval = 30 * time.Second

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
	C.shaurma_malloc_trim()
}
