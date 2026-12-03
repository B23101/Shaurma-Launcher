package main

import (
	"path/filepath"

	"shaurma-launcher-backend/internal/autopacks"
	"shaurma-launcher-backend/internal/newsbanner"
)

// Сервіси розділів створюються при першому зверненні, тож App у тестах можна збирати лише з cfg.

func (a *App) autoPackStore() *autopacks.Store {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.autoPacks == nil {
		a.autoPacks = autopacks.NewStore(filepath.Join(a.cfg.Dir(), "autopacks.json"))
	}
	return a.autoPacks
}

func (a *App) bannerService() *newsbanner.Service {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.banners == nil {
		a.banners = newsbanner.New(a.cfg.CacheDir)
	}
	return a.banners
}

func (a *App) caches() *contentCaches {
	a.servicesMu.Lock()
	defer a.servicesMu.Unlock()
	if a.netCaches == nil {
		a.netCaches = newContentCaches()
	}
	return a.netCaches
}
