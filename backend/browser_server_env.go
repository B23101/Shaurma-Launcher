package main

import (
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/ttlcache"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
)

// cfFileEnv — що файл каже про середовище.
type cfFileEnv int

const (
	cfEnvUnknown cfFileEnv = iota
	cfEnvClientOnly
	cfEnvServerCapable
)

func cfEnvOfGameVersions(gameVersions []string) cfFileEnv {
	hasClient, hasServer := false, false
	for _, v := range gameVersions {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "client":
			hasClient = true
		case "server":
			hasServer = true
		}
	}
	switch {
	case hasServer:
		return cfEnvServerCapable
	case hasClient:
		return cfEnvClientOnly
	default:
		return cfEnvUnknown
	}
}

// cfProjectIsClientOnly — true лише коли всі файли явно клієнтські.
func cfProjectIsClientOnly(filesGameVersions [][]string) bool {
	if len(filesGameVersions) == 0 {
		return false
	}
	for _, gv := range filesGameVersions {
		if cfEnvOfGameVersions(gv) != cfEnvClientOnly {
			return false
		}
	}
	return true
}

// cfClientOnlyCache — чи мод CurseForge лише клієнтський (ключ: проєкт|версія|лоадер).
var cfClientOnlyCache = ttlcache.New[string, bool](10*time.Minute, 5000)

// BrowserSearchCurseForgeForServer — пошук CurseForge для серверної цілі.
func (a *App) BrowserSearchCurseForgeForServer(query, projectType, mcVersion, loader, categoryIds, sort string, limit, offset int, packID string) BrowserSearchResult {
	res := a.BrowserSearchCurseForge(query, projectType, mcVersion, loader, categoryIds, sort, limit, offset, packID)
	if projectType != "mod" || len(res.CurseForge) == 0 {
		return res
	}
	res.CurseForge = a.dropClientOnlyCurseForge(res.CurseForge, mcVersion, loader)
	return res
}

// dropClientOnlyCurseForge перевіряє файли кожного хіта паралельно.
func (a *App) dropClientOnlyCurseForge(entries []model.BrowserEntry, mcVersion, loader string) []model.BrowserEntry {
	keep := make([]bool, len(entries))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, e := range entries {
		keep[i] = true
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, e model.BrowserEntry) {
			defer crashguard.Recover("dropClientOnlyCurseForge")
			defer wg.Done()
			defer func() { <-sem }()
			if a.cfEntryIsClientOnly(e, mcVersion, loader) {
				keep[i] = false
			}
		}(i, e)
	}
	wg.Wait()
	out := make([]model.BrowserEntry, 0, len(entries))
	for i, e := range entries {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) cfEntryIsClientOnly(e model.BrowserEntry, mcVersion, loader string) bool {
	id, err := strconv.Atoi(e.ProjectID)
	if err != nil {
		return false
	}
	key := e.ProjectID + "|" + mcVersion + "|" + strings.ToLower(loader)
	if clientOnly, ok := cfClientOnlyCache.Get(key); ok {
		return clientOnly
	}

	files, err := a.cfClient().GetModFiles(id, mcVersion, loader)
	if err != nil {
		return false
	}
	gvs := make([][]string, 0, len(files))
	for _, f := range files {
		gvs = append(gvs, f.GameVersions)
	}
	clientOnly := cfProjectIsClientOnly(gvs)

	cfClientOnlyCache.Set(key, clientOnly)
	return clientOnly
}
