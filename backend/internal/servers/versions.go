// versions.go — версії Minecraft і версії ядра/лоадера для UI створення сервера.
package servers

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/versions"
)

type ServerCoreVersionEntry struct {
	Version     string `json:"version"`
	Stable      bool   `json:"stable"`
	Recommended bool   `json:"recommended"`
}

// GetServerMCVersions повертає версії Minecraft для селектора "Версія гри" у створенні сервера.
func (a *API) GetServerMCVersions() ([]custompack.MCVersionEntry, error) {
	if a.versions == nil {
		return nil, fmt.Errorf("провайдер версій недоступний")
	}
	return a.versions.GetMCVersions()
}

func (a *API) GetServerDefaultMCVersion() (string, error) {
	if a.versions == nil {
		return "", fmt.Errorf("провайдер версій недоступний")
	}
	return a.versions.LatestReleaseMCVersion()
}

// GetServerCoreVersions повертає версії конкретного ядра.
func (a *API) GetServerCoreVersions(core, mcVersion string) ([]ServerCoreVersionEntry, error) {
	switch core {
	case CoreVanilla:
		return nil, nil
	case CoreVelocity:
		return getVelocityVersions()
	case CorePaper:
		return getPaperBuilds(mcVersion)
	case CorePurpur:
		return getPurpurVersions(mcVersion)
	case CoreFabric, CoreForge, CoreNeoForge, CoreQuilt:
		if a.versions == nil {
			return nil, fmt.Errorf("провайдер версій недоступний")
		}
		list, err := a.versions.GetLoaderVersions(custompack.Loader(core), mcVersion)
		if err != nil {
			return nil, err
		}
		out := make([]ServerCoreVersionEntry, 0, len(list))
		for _, v := range list {
			out = append(out, ServerCoreVersionEntry{Version: v.Version, Stable: v.Stable, Recommended: v.Recommended})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("невідоме ядро: %s", core)
	}
}

// GetServerAvailableCores повертає ядра.
func (a *API) GetServerAvailableCores(mcVersion string) []string {
	available := []string{CoreVanilla, CorePaper, CorePurpur, CoreVelocity}
	candidates := []string{CoreFabric, CoreForge, CoreNeoForge, CoreQuilt}

	staticOK := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if mcVersion == "" || minCoreMCVersionOK(c, mcVersion) {
			staticOK = append(staticOK, c)
		}
	}
	if a.versions == nil || mcVersion == "" {
		return append(available, staticOK...)
	}

	networkAvail := map[string]bool{}
	for _, l := range a.versions.GetAvailableLoaders(mcVersion) {
		networkAvail[string(l)] = true
	}
	for _, c := range staticOK {
		if networkAvail[c] {
			available = append(available, c)
		}
	}
	return available
}

// minCoreMCVersionOK — статична, offline-детермінована перевірка.
func minCoreMCVersionOK(core, mcVersion string) bool {
	var minVersion string
	switch core {
	case CoreFabric, CoreQuilt:
		minVersion = "1.14"
	case CoreNeoForge:
		minVersion = "1.20.1"
	case CoreForge:
		minVersion = "1.1"
	default:
		return true
	}
	return versions.Compare(mcVersion, minVersion) >= 0
}

type velocityCandidate struct {
	Version   string
	JavaMajor int
	Builds    int
	Supported bool
}

var velocityCandMu sync.Mutex
var velocityCandCache []velocityCandidate
var velocityCandAt time.Time

// velocityCandidates повертає версії Velocity з fill.papermc.io v3, найновіші першими (так віддає API).
func velocityCandidates() ([]velocityCandidate, error) {
	velocityCandMu.Lock()
	defer velocityCandMu.Unlock()
	if len(velocityCandCache) > 0 && time.Since(velocityCandAt) < cacheTTLServers {
		return velocityCandCache, nil
	}

	type fillResp struct {
		Versions []struct {
			Version struct {
				ID   string `json:"id"`
				Java struct {
					Version struct {
						Minimum int `json:"minimum"`
					} `json:"version"`
				} `json:"java"`
			} `json:"version"`
			Support struct {
				Status string `json:"status"`
			} `json:"support"`
			Builds []int `json:"builds"`
		} `json:"versions"`
	}
	var r fillResp
	if err := fetchJSONWithUAReal("https://fill.papermc.io/v3/projects/velocity/versions", &r); err != nil {
		return nil, err
	}

	out := make([]velocityCandidate, 0, len(r.Versions))
	for _, v := range r.Versions {
		if v.Version.ID == "" {
			continue
		}
		jm := v.Version.Java.Version.Minimum
		if jm == 0 {
			jm = 21
		}
		out = append(out, velocityCandidate{
			Version:   v.Version.ID,
			JavaMajor: jm,
			Builds:    len(v.Builds),
			Supported: v.Support.Status == "SUPPORTED",
		})
	}
	velocityCandCache = out
	velocityCandAt = time.Now()
	return out, nil
}

// velocityStable — чи це стабільний реліз (не -SNAPSHOT) з білдами.
func (c velocityCandidate) velocityStable() bool {
	return !strings.HasSuffix(c.Version, "-SNAPSHOT") && c.Builds > 0
}

// velocityRecommended повертає найкращу версію за замовчуванням.
func velocityRecommended(cands []velocityCandidate) (velocityCandidate, bool) {
	for _, c := range cands {
		if c.velocityStable() && c.Supported {
			return c, true
		}
	}
	for _, c := range cands {
		if c.velocityStable() {
			return c, true
		}
	}
	if len(cands) > 0 {
		return cands[0], true
	}
	return velocityCandidate{}, false
}

// velocityJavaForVersion повертає мінімальну Java для конкретної версії проксі (за кешем).
func velocityJavaForVersion(loaderVer string) int {
	if loaderVer != "" {
		if cands, err := velocityCandidates(); err == nil {
			for _, c := range cands {
				if c.Version == loaderVer {
					return c.JavaMajor
				}
			}
		}
	}
	return 25
}

// getVelocityVersions повертає версії Velocity для селектора "Новий сервер → Проксі".
func getVelocityVersions() ([]ServerCoreVersionEntry, error) {
	cands, err := velocityCandidates()
	if err != nil {
		return nil, err
	}
	rec, _ := velocityRecommended(cands)
	out := make([]ServerCoreVersionEntry, 0, len(cands))
	for _, c := range cands {
		if c.Builds == 0 {
			continue
		}
		out = append(out, ServerCoreVersionEntry{
			Version:     c.Version,
			Stable:      c.velocityStable(),
			Recommended: c.Version == rec.Version,
		})
	}
	return out, nil
}

var paperCache = struct {
	mu        sync.Mutex
	byVersion map[string]paperCacheEntry
}{byVersion: map[string]paperCacheEntry{}}

type paperCacheEntry struct {
	builds []ServerCoreVersionEntry
	at     time.Time
}

func getPaperBuilds(mcVersion string) ([]ServerCoreVersionEntry, error) {
	if mcVersion == "" {
		return nil, nil
	}
	paperCache.mu.Lock()
	if e, ok := paperCache.byVersion[mcVersion]; ok && time.Since(e.at) < cacheTTLServers {
		paperCache.mu.Unlock()
		return e.builds, nil
	}
	paperCache.mu.Unlock()

	type paperBuild struct {
		ID      int    `json:"id"`
		Channel string `json:"channel"`
	}
	url := fmt.Sprintf("https://fill.papermc.io/v3/projects/paper/versions/%s/builds", mcVersion)
	var builds []paperBuild
	if err := fetchJSONWithUAReal(url, &builds); err != nil {
		return nil, err
	}

	sort.Slice(builds, func(i, j int) bool { return builds[i].ID > builds[j].ID })
	out := make([]ServerCoreVersionEntry, 0, len(builds))
	recommendedSet := false
	for _, b := range builds {
		isStable := b.Channel == "STABLE"
		out = append(out, ServerCoreVersionEntry{
			Version:     fmt.Sprintf("%d", b.ID),
			Stable:      isStable,
			Recommended: isStable && !recommendedSet,
		})
		if isStable {
			recommendedSet = true
		}
	}
	paperCache.mu.Lock()
	paperCache.byVersion[mcVersion] = paperCacheEntry{builds: out, at: time.Now()}
	paperCache.mu.Unlock()
	return out, nil
}

var purpurCache = struct {
	mu        sync.Mutex
	byVersion map[string]paperCacheEntry
}{byVersion: map[string]paperCacheEntry{}}

func getPurpurVersions(mcVersion string) ([]ServerCoreVersionEntry, error) {
	if mcVersion == "" {
		return getPurpurMCVersions()
	}
	purpurCache.mu.Lock()
	if e, ok := purpurCache.byVersion[mcVersion]; ok && time.Since(e.at) < cacheTTLServers {
		purpurCache.mu.Unlock()
		return e.builds, nil
	}
	purpurCache.mu.Unlock()

	type purpurVersionInfo struct {
		Builds struct {
			Latest string   `json:"latest"`
			All    []string `json:"all"`
		} `json:"builds"`
	}
	url := fmt.Sprintf("https://api.purpurmc.org/v2/purpur/%s", mcVersion)
	var info purpurVersionInfo
	if err := fetchJSONWithUAReal(url, &info); err != nil {
		return nil, err
	}

	out := make([]ServerCoreVersionEntry, 0, len(info.Builds.All))
	for i := len(info.Builds.All) - 1; i >= 0; i-- {
		b := info.Builds.All[i]
		out = append(out, ServerCoreVersionEntry{
			Version:     b,
			Stable:      true,
			Recommended: b == info.Builds.Latest,
		})
	}
	purpurCache.mu.Lock()
	purpurCache.byVersion[mcVersion] = paperCacheEntry{builds: out, at: time.Now()}
	purpurCache.mu.Unlock()
	return out, nil
}

func getPurpurMCVersions() ([]ServerCoreVersionEntry, error) {
	type purpurProject struct {
		Versions []string `json:"versions"`
	}
	var proj purpurProject
	if err := fetchJSONWithUAReal("https://api.purpurmc.org/v2/purpur", &proj); err != nil {
		return nil, err
	}
	out := make([]ServerCoreVersionEntry, 0, len(proj.Versions))
	for i := len(proj.Versions) - 1; i >= 0; i-- {
		out = append(out, ServerCoreVersionEntry{Version: proj.Versions[i]})
	}
	return out, nil
}

const cacheTTLServers = 30 * time.Minute
