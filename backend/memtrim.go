package main

import (
	"context"
	"os"
	"runtime"
	"runtime/debug"
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
	"time"
)

// memoryTrimInterval — як часто повертаємо вільні сторінки ОС, працюючи у фоні.
const memoryTrimInterval = 90 * time.Second

// startMemoryTrimmer запускає фоновий прибиральник памʼяті до завершення ctx.
func (a *App) startMemoryTrimmer() {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	setWebviewInactiveTrim(a.cfg.GetSettings().InactiveWindowMode != "off")
	startWebviewIdleWatcher(ctx)
	go func() {
		defer crashguard.Recover("startMemoryTrimmer")
		ticker := time.NewTicker(memoryTrimInterval)
		defer ticker.Stop()
		lastReport := time.Time{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				maybeReleaseMemory()
				if time.Since(lastReport) >= memReportInterval {
					lastReport = time.Now()
					a.reportMemory()
				}
			}
		}
	}()
}

// trimNowForHiddenWindow — вікно щойно приховано (трей / старт гри).
func trimNowForHiddenWindow() {
	webviewMemoryHidden()
	go func() {
		defer crashguard.Recover("trimNowForHiddenWindow")
		releaseMemoryNow()
		trimmed := trimProcessWorkingSets()
		time.Sleep(webviewTrimSettle)
		if n := trimProcessWorkingSets(); n > trimmed {
			trimmed = n
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		logWorkingSetTrim(trimmed, ms.HeapAlloc)
	}()
}

// applyMemoryProfile застосовує профіль памʼяті з налаштувань.
func (a *App) applyMemoryProfile(lowMemoryMode bool) {
	if lowMemoryMode {
		setActiveGCProfile(25, 64<<20)
	} else {
		setActiveGCProfile(40, 96<<20)
	}
	if os.Getenv("GOGC") != "" {
		return
	}
	if lowMemoryMode {
		applyGCProfile()
		return
	}
	applyGCProfile()
}

// Профіль збирача сміття.
var (
	gcMu          sync.Mutex
	gcActivePct   = 40
	gcActiveLimit = int64(96 << 20)
	gcIdle        bool
)

const (
	gcIdlePct   = 10
	gcIdleLimit = int64(48 << 20)
)

func setActiveGCProfile(pct int, limit int64) {
	gcMu.Lock()
	gcActivePct, gcActiveLimit = pct, limit
	gcMu.Unlock()
}

func setGCIdle(idle bool) {
	gcMu.Lock()
	gcIdle = idle
	gcMu.Unlock()
	applyGCProfile()
}

// applyGCProfile застосовує поточний профіль.
func applyGCProfile() {
	if os.Getenv("GOGC") != "" {
		return
	}
	gcMu.Lock()
	pct, limit := gcActivePct, gcActiveLimit
	if gcIdle {
		pct = gcIdlePct
		if limit > gcIdleLimit {
			limit = gcIdleLimit
		}
	}
	gcMu.Unlock()
	debug.SetGCPercent(pct)
	debug.SetMemoryLimit(limit)
}
