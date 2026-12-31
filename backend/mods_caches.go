package main

import (
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/ttlcache"
	"strings"
	"time"
)

// modsCacheTTL — кеш результатів перевірки оновлень модів.
const modsCacheTTL = 12 * time.Minute

// contentCaches тримає мережеві відповіді про моди й проєкти каталогу короткий час.
type contentCaches struct {
	updates       *ttlcache.Cache[string, modUpdateCacheEntry]
	resolve       *ttlcache.Cache[string, modResolveEntry]
	onlineLoaders *ttlcache.Cache[string, []string]
	suggest       *ttlcache.Cache[string, *model.SuggestedMod]
	compat        *ttlcache.Cache[string, compatResult]
	installed     *ttlcache.Cache[string, map[string]BrowserInstalledItem]
}

func newContentCaches() *contentCaches {
	return &contentCaches{
		updates:       ttlcache.New[string, modUpdateCacheEntry](modsCacheTTL, 0),
		resolve:       ttlcache.New[string, modResolveEntry](30*time.Minute, 5000),
		onlineLoaders: ttlcache.New[string, []string](modsCacheTTL, 0),
		suggest:       ttlcache.New[string, *model.SuggestedMod](30*time.Minute, 0),
		compat:        ttlcache.New[string, compatResult](10*time.Minute, 20000),
		installed:     ttlcache.New[string, map[string]BrowserInstalledItem](time.Minute, 0),
	}
}

func (c *contentCaches) prune() {
	c.updates.Prune()
	c.resolve.Prune()
	c.onlineLoaders.Prune()
	c.suggest.Prune()
	c.compat.Prune()
	c.installed.Prune()
}

// startModsCachePruner періодично вичищає прострочені записи з кешів модів.
func (a *App) startModsCachePruner() {
	go func() {
		defer crashguard.Recover("startModsCachePruner")
		ticker := time.NewTicker(8 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.pruneModsCaches()
			}
		}
	}()
}

// pruneModsCaches видаляє записи старші modsCacheTTL з кешів модів.
func (a *App) pruneModsCaches() {
	cutoff := time.Now().Add(-modsCacheTTL)
	a.caches().prune()

	mods.PruneJarMetaCache(cutoff)
	mods.PruneModSha1Cache(cutoff)

	releaseMemoryNow()
}

// modCacheFileKey — ключ мода в кеші оновлень: без ".disabled". Вимкнення лише перейменовує файл, тож проєкт,
// іконка й сторінка мода (Modrinth/CurseForge) мають лишатись і для вимкненого мода.
func modCacheFileKey(fileName string) string {
	return strings.TrimSuffix(fileName, ".disabled")
}

func modUpdateCacheKey(packID, mcVersion, loader string) string {
	return packID + "|" + mcVersion + "|" + strings.ToLower(loader)
}

// invalidateModUpdateCache скидає кеш оновлень збірки або лише вказаних файлів.
func (a *App) invalidateModUpdateCache(packID string, fileNames ...string) {
	prefix := packID + "|"
	remove := make(map[string]bool, len(fileNames))
	for _, f := range fileNames {
		remove[modCacheFileKey(f)] = true
	}
	a.caches().updates.Edit(func(key string, entry *modUpdateCacheEntry) bool {
		if !strings.HasPrefix(key, prefix) {
			return true
		}
		if len(remove) == 0 {
			return false
		}
		kept := make([]model.ModEntry, 0, len(entry.mods))
		for _, m := range entry.mods {
			if !remove[modCacheFileKey(m.FileName)] {
				kept = append(kept, m)
			}
		}
		entry.mods = kept
		entry.byFile = make(map[string]int, len(kept))
		for i, m := range kept {
			entry.byFile[modCacheFileKey(m.FileName)] = i
		}
		return true
	})
}

// invalidateModResolveCache забуває, якому проєкту належить кожен файл мода.
func (a *App) invalidateModResolveCache() {
	a.caches().resolve.Clear()
}

func (a *App) getModResolveCache(key string) (modResolveEntry, bool) {
	return a.caches().resolve.Get(key)
}

// modResolveKey: оновлення залежить від версії гри й лоадера, тож той самий файл у двох збірках — два записи.
func modResolveKey(sha1, mcVersion, loader string) string {
	return sha1 + "|" + mcVersion + "|" + strings.ToLower(loader)
}

// setModResolveCache запам'ятовує результат мережевого пошуку мода (ключ — modResolveKey).
func (a *App) setModResolveCache(key string, m *model.ModEntry) {
	a.caches().resolve.Set(key, modResolveEntry{
		source: m.Source, projectID: m.ProjectID, projectSlug: m.ProjectSlug,
		iconURL: m.IconURL, hasUpdate: m.HasUpdate,
		latestVersion: m.LatestVersion, latestURL: m.LatestURL,
		name: m.Name, author: m.Author, version: m.Version,
	})
}

// applyModResolveEntry переносить закешований результат резолву на конкретний ModEntry цієї збірки.
func applyModResolveEntry(m *model.ModEntry, e modResolveEntry) {
	m.Source = e.source
	m.ProjectID = e.projectID
	m.ProjectSlug = e.projectSlug
	if e.iconURL != "" {
		m.IconURL = e.iconURL
	}
	m.HasUpdate = e.hasUpdate
	m.LatestVersion = e.latestVersion
	m.LatestURL = e.latestURL
	applyRemoteMeta(m, e.name, e.author, e.version)
}

// modUpdateCacheEntry — один запис кешу перевірки оновлень для конкретної (packID, mcVersion, loader) пари.
type modUpdateCacheEntry struct {
	mods   []model.ModEntry
	byFile map[string]int
}

// modResolveEntry — закешований результат мережевого резолву одного мода (за sha1).
type modResolveEntry struct {
	source        string
	projectID     string
	projectSlug   string
	iconURL       string
	hasUpdate     bool
	latestVersion string
	latestURL     string
	// Назва/автор/версія мода (з jar або з Modrinth) — заповнюють прогалини в записі без метаданих.
	name, author, version string
}
