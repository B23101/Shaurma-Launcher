package main

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
)

var (
	webviewInactiveDelay = 10 * time.Second
	webviewIdleAfter     = 60 * time.Second
	webviewIdlePoll      = 10 * time.Second
	webviewTrimSettle    = 2 * time.Second
)

// Ін'єкція для тестів.
var (
	webviewMemOp = func(op string) {
		setGCIdle(op == "memory-low")
		bridgeWindowOp("main", op)
	}
	webviewMemTrim = func() {
		releaseMemoryNow()
		trimProcessWorkingSets()
	}
	webviewIdleFn = systemIdleDuration
)

var wvMem = struct {
	sync.Mutex
	active  bool
	relaxed bool
	timer   *time.Timer
	gen     uint64
}{active: true}

var webviewInactiveTrimOff atomic.Bool

// setWebviewInactiveTrim вмикає/вимикає стиснення пам'яті неактивного вікна.
func setWebviewInactiveTrim(enabled bool) {
	webviewInactiveTrimOff.Store(!enabled)
	if !enabled {
		wvMem.Lock()
		restore := wvMem.relaxed && wvMem.active
		wvMem.Unlock()
		if restore {
			webviewMemoryRestore()
		}
	}
}

// webviewMemoryWindowActive — подія window:active від shell.
func webviewMemoryWindowActive(active bool) {
	wvMem.Lock()
	wvMem.active = active
	wvMem.gen++
	gen := wvMem.gen
	if wvMem.timer != nil {
		wvMem.timer.Stop()
		wvMem.timer = nil
	}
	if active {
		restore := wvMem.relaxed
		wvMem.relaxed = false
		wvMem.Unlock()
		if restore {
			webviewMemOp("memory-normal")
		}
		return
	}
	if webviewInactiveTrimOff.Load() {
		wvMem.Unlock()
		return
	}
	wvMem.timer = time.AfterFunc(webviewInactiveDelay, func() {
		defer crashguard.Recover("webviewMemory.inactive")
		webviewMemoryRelaxIf(func() bool { return wvMem.gen == gen && !wvMem.active })
	})
	wvMem.Unlock()
}

// webviewMemoryHidden — вікно сховане в трей або згорнуте (memtrim.go): одразу рівень Low, без очікування.
func webviewMemoryHidden() {
	wvMem.Lock()
	wvMem.active = false
	wvMem.gen++
	if wvMem.timer != nil {
		wvMem.timer.Stop()
		wvMem.timer = nil
	}
	already := wvMem.relaxed
	wvMem.relaxed = true
	wvMem.Unlock()
	if !already {
		webviewMemOp("memory-low")
	}
}

// webviewMemoryRestore — вікно показано користувачу (revealMainWindow).
func webviewMemoryRestore() {
	wvMem.Lock()
	wvMem.gen++
	if wvMem.timer != nil {
		wvMem.timer.Stop()
		wvMem.timer = nil
	}
	restore := wvMem.relaxed
	wvMem.relaxed = false
	wvMem.Unlock()
	if restore {
		webviewMemOp("memory-normal")
	}
}

// webviewMemoryRelaxIf переводить WebView2 в Low.
func webviewMemoryRelaxIf(cond func() bool) {
	wvMem.Lock()
	if wvMem.relaxed || !cond() {
		wvMem.Unlock()
		return
	}
	wvMem.relaxed = true
	wvMem.Unlock()

	webviewMemOp("memory-low")
	time.Sleep(webviewTrimSettle)
	wvMem.Lock()
	still := wvMem.relaxed
	wvMem.Unlock()
	if still {
		webviewMemTrim()
	}
}

// startWebviewIdleWatcher — фонова перевірка простою користувача, поки вікно активне.
func startWebviewIdleWatcher(ctx context.Context) {
	if _, ok := webviewIdleFn(); !ok {
		return
	}
	go func() {
		defer crashguard.Recover("webviewMemory.idleWatcher")
		t := time.NewTicker(webviewIdlePoll)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				webviewMemoryIdleTick()
			}
		}
	}()
}

// webviewMemoryIdleTick — один крок перевірки простою (окремо для тестів).
func webviewMemoryIdleTick() {
	idle, ok := webviewIdleFn()
	if !ok {
		return
	}
	if webviewInactiveTrimOff.Load() {
		return
	}
	wvMem.Lock()
	active, relaxed := wvMem.active, wvMem.relaxed
	wvMem.Unlock()
	switch {
	case active && !relaxed && idle >= webviewIdleAfter:
		webviewMemoryRelaxIf(func() bool { return wvMem.active })
	case active && relaxed && idle < webviewIdlePoll/2:
		wvMem.Lock()
		restore := wvMem.active && wvMem.relaxed
		if restore {
			wvMem.relaxed = false
		}
		wvMem.Unlock()
		if restore {
			webviewMemOp("memory-normal")
		}
	}
}
