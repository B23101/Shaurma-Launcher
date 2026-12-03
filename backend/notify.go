package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Дебаунс: ретраї качки/повторні installer:log для однієї й тієї ж помилки можуть слати кілька NotifyOS підряд.
var (
	notifyMu     sync.Mutex
	lastNotifyAt time.Time
)

// Мінімальний інтервал між двома системними сповіщеннями.
const notifyMinInterval = 6 * time.Second

// NotifyOS показує сповіщення лаунчера (віджет у правому нижньому куті).
func (a *App) NotifyOS(title, message string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	if title == "" && message == "" {
		return nil
	}
	if title == "" {
		title = "Shaurma Launcher"
	}
	if message == "" {
		message = title
	}
	if a.cfg != nil && !a.notificationsAllowed() {
		return nil
	}

	notifyMu.Lock()
	if time.Since(lastNotifyAt) < notifyMinInterval {
		notifyMu.Unlock()
		return nil
	}
	lastNotifyAt = time.Now()
	notifyMu.Unlock()

	a.pushNotify(NotifyPayload{Kind: "info", Title: title, Body: message})
	return nil
}

// execPath кешує os.Executable(): це дорогий syscall, а рахуємо один раз.
var execPath = sync.OnceValue(func() string {
	if p, err := os.Executable(); err == nil {
		return filepath.Clean(p)
	}
	return "."
})
