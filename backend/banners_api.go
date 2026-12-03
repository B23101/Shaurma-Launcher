package main

import (
	"log"

	"shaurma-launcher-backend/internal/crashguard"
)

// GetNewsBanner повертає банер останнього релізу Minecraft як data: URL.
func (a *App) GetNewsBanner() (string, error) {
	return a.bannerService().Latest()
}

// GetSnapshotBanner повертає банер останнього снапшота як data: URL.
func (a *App) GetSnapshotBanner() (string, error) {
	return a.bannerService().Snapshot()
}

// ensureNewsBannerAtStartup завантажує банер наперед і передає його в інтерфейс.
func (a *App) ensureNewsBannerAtStartup() {
	go func() {
		defer crashguard.Recover("ensureNewsBannerAtStartup")
		dataURL, err := a.bannerService().Latest()
		if err != nil {
			log.Printf("newsBanner: %v", err)
			return
		}
		a.emit("news:banner", map[string]any{"dataUrl": dataURL})
	}()
}
