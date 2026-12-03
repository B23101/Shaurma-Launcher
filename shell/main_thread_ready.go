package main

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	mainThreadReadyCh   = make(chan struct{})
	mainThreadReadyOnce sync.Once
)

func markMainThreadReady() {
	mainThreadReadyOnce.Do(func() {
		close(mainThreadReadyCh)
	})
}

// awaitMainThreadReady блокує виклик.
func awaitMainThreadReady(timeout time.Duration) {
	select {
	case <-mainThreadReadyCh:
	case <-time.After(timeout):
	}
}

const mainThreadReadyTimeout = 5 * time.Second

// safeInvokeAsync — application.InvokeAsync з бар'єром готовності головного потоку.
func safeInvokeAsync(fn func()) {
	awaitMainThreadReady(mainThreadReadyTimeout)
	application.InvokeAsync(fn)
}

// safeInvokeSync — синхронний аналог safeInvokeAsync.
func safeInvokeSync(fn func()) {
	awaitMainThreadReady(mainThreadReadyTimeout)
	application.InvokeSync(fn)
}
