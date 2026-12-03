package main

import (
	"context"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
)

const (
	socialAwayAfter = 5 * time.Minute
	socialIdlePoll  = 5 * time.Second
)

// socialIdleFn — джерело простою (підміняється в тестах).
var socialIdleFn = systemIdleDuration

// socialIdleSupported — чи вміє ця платформа міряти простій ПК.
func socialIdleSupported() bool {
	_, ok := socialIdleFn()
	return ok
}

// startSocialIdleWatcher запускає фонову перевірку простою до завершення контексту застосунку.
func (a *App) startSocialIdleWatcher() {
	if !socialIdleSupported() {
		return
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer crashguard.Recover("socialIdleWatcher")
		t := time.NewTicker(socialIdlePoll)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.socialIdleTick()
			}
		}
	}()
}

// socialIdleTick — один крок перевірки (окремо для тестів).
func (a *App) socialIdleTick() {
	idle, ok := socialIdleFn()
	if !ok {
		return
	}
	if svc := currentSocialService(); svc != nil {
		svc.SetUserIdle(idle >= socialAwayAfter)
	}
}
