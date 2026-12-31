package main

import (
	"strconv"
	"sync"

	"shaurma-launcher-backend/internal/launchlog"
)

var taskbarBadge struct {
	mu     sync.Mutex
	unread map[string]int
	shown  int
}

// taskbarBadgeOnSocial — обробник подій соціального сервісу.
func (a *App) taskbarBadgeOnSocial(event string, payload any) {
	if event != "friends:unread" {
		return
	}
	snap, ok := payload.(map[string]int)
	if !ok {
		launchlog.Warn("TaskbarBadge", "friends:unread має несподіваний тип %T", payload)
	}
	a.taskbarBadgeUpdate(snap)
}

// taskbarBadgeUpdate запам'ятовує знімок непрочитаного (nil — усе прочитано / вихід з акаунта).
func (a *App) taskbarBadgeUpdate(snap map[string]int) {
	cp := make(map[string]int, len(snap))
	for id, n := range snap {
		if n > 0 {
			cp[id] = n
		}
	}
	taskbarBadge.mu.Lock()
	taskbarBadge.unread = cp
	taskbarBadge.mu.Unlock()
	a.taskbarBadgeRefresh()
}

// taskbarBadgeRefresh перераховує число й шле його shell'у, якщо воно змінилось.
func (a *App) taskbarBadgeRefresh() {
	s := a.cfg.GetSettings()
	taskbarBadge.mu.Lock()
	total := 0
	if !s.NotifyDnd && !s.ChatMuteAll {
		for id, n := range taskbarBadge.unread {
			if !isChatMutedAccount(s, id) {
				total += n
			}
		}
	}
	changed := total != taskbarBadge.shown
	taskbarBadge.shown = total
	raw := len(taskbarBadge.unread)
	taskbarBadge.mu.Unlock()
	if changed {
		launchlog.Info("TaskbarBadge", "число %d (діалогів з непрочитаним: %d, DND=%v, мут усіх=%v)", total, raw, s.NotifyDnd, s.ChatMuteAll)
		bridgeWindowOp("main", "badge:"+strconv.Itoa(total))
		applyTaskbarOverlay(total)
	}
}

// taskbarBadgeReapply малює бейдж наново з поточним числом.
func (a *App) taskbarBadgeReapply() {
	taskbarBadge.mu.Lock()
	n := taskbarBadge.shown
	taskbarBadge.mu.Unlock()
	if n > 0 {
		applyTaskbarOverlay(n)
	}
}

// applyTaskbarOverlay малює число на іконці.
func applyTaskbarOverlay(n int) {
	if setTaskbarOverlay(n) {
		return
	}
	taskbarBadge.mu.Lock()
	if taskbarBadge.shown == n {
		taskbarBadge.shown = -1
	}
	taskbarBadge.mu.Unlock()
}
