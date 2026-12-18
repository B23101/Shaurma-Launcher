package main

import (
	_ "embed"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/season"
)

// Зимове оформлення: іконка вікна й трею. Сніг і сніг на розділах малює фронтенд.

//go:embed build/appicon-winter.png
var winterIconPNG []byte

var (
	winterMu    sync.Mutex
	winterShown bool
	winterWatch sync.Once
)

func winterIcon() bool {
	winterMu.Lock()
	defer winterMu.Unlock()
	return winterShown
}

// applyWinterLook міняє іконку, якщо сезон почався, скінчився або змінились налаштування.
func (a *App) applyWinterLook() {
	s := a.cfg.GetSettings()
	on := season.Active(s.WinterMode, s.WinterStart, s.WinterEnd, time.Now())
	winterMu.Lock()
	changed := on != winterShown
	winterShown = on
	winterMu.Unlock()
	if changed {
		op := "icon:default"
		if on {
			op = "icon:winter"
		}
		bridgeWindowOp("main", op)
		if trayRunning {
			a.setTray()
		}
	}
	winterWatch.Do(func() {
		go func() {
			for range time.Tick(15 * time.Minute) {
				a.applyWinterLook()
			}
		}()
	})
}
