package main

import (
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"time"
)

// quitFlagName — файл-прапорець м'якого завершення.
const quitFlagName = "shrm-quit.flag"

// quitFlagFreshness — прапорець вважається «свіжим» лише 10 секунд.
const quitFlagFreshness = 10 * time.Second

// startQuitFlagWatcher запускає полінг прапорця м'якого завершення.
func (a *App) startQuitFlagWatcher() {
	path := filepath.Join(a.cfg.ConfigDir(), quitFlagName)
	startTime := time.Now()
	go func() {
		defer crashguard.Recover("startQuitFlagWatcher")
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			fi, err := os.Stat(path)
			if err != nil {
				continue
			}
			os.Remove(path)
			if fi.ModTime().Before(startTime) || time.Since(fi.ModTime()) > quitFlagFreshness {
				continue
			}
			consoleAppQuitting.Store(true)
			if a.syncMgr != nil {
				a.syncMgr.PauseAll()
			}
			bridgeAppQuit()
			return
		}
	}()
}
