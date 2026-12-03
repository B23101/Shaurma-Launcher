// Пакет custompack реалізує створення та імпорт кастомних (не-Shaurma) збірок гравця.
package custompack

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/prismmeta"
	"shaurma-launcher-backend/internal/versions"
)

// Loader — підтримувані завантажувачі модів кастомної збірки.
type Loader string

const (
	LoaderVanilla  Loader = "vanilla"
	LoaderFabric   Loader = "fabric"
	LoaderForge    Loader = "forge"
	LoaderNeoForge Loader = "neoforge"
	LoaderQuilt    Loader = "quilt"
)

// MCVersionEntry — одна версія Minecraft у списку вибору.
type MCVersionEntry struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	ReleaseTime string `json:"releaseTime"`
}

// LoaderVersionEntry — одна версія конкретного лоадера.
type LoaderVersionEntry struct {
	Version     string `json:"version"`
	Stable      bool   `json:"stable"`
	Recommended bool   `json:"recommended"`
}

// VersionsProvider якає й кешує списки версій із зовнішніх API.
type VersionsProvider struct {
	client *http.Client
	prism  *prismmeta.Client

	mcCache     []MCVersionEntry
	mcCacheAt   time.Time
	loaderCache map[Loader]loaderCacheEntry
}

type loaderCacheEntry struct {
	versions map[string][]LoaderVersionEntry
	at       time.Time
}

const cacheTTL = 30 * time.Minute

func NewVersionsProvider() *VersionsProvider {
	return &VersionsProvider{
		client:      &http.Client{Timeout: 15 * time.Second},
		prism:       prismmeta.NewClient(),
		loaderCache: map[Loader]loaderCacheEntry{},
	}
}

func (p *VersionsProvider) get(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+custompack)")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	buf := make([]byte, 0, 65536)
	tmp := make([]byte, 65536)
	for {
		n, e := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if e != nil {
			break
		}
	}
	return buf, nil
}

type mojangManifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []struct {
		ID          string `json:"id"`
		Type        string `json:"type"`
		ReleaseTime string `json:"releaseTime"`
	} `json:"versions"`
}

// GetMCVersions повертає всі версії Minecraft (release+snapshot+старі), найновіші перші.
func (p *VersionsProvider) GetMCVersions() ([]MCVersionEntry, error) {
	if p.mcCache != nil && time.Since(p.mcCacheAt) < cacheTTL {
		return p.mcCache, nil
	}
	data, err := p.get("https://launchermeta.mojang.com/mc/game/version_manifest_v2.json")
	if err != nil {
		if p.mcCache != nil {
			return p.mcCache, nil
		}
		return nil, fmt.Errorf("не вдалося отримати список версій Minecraft: %w", err)
	}
	var m mojangManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	out := make([]MCVersionEntry, 0, len(m.Versions))
	for _, v := range m.Versions {
		out = append(out, MCVersionEntry{ID: v.ID, Type: v.Type, ReleaseTime: v.ReleaseTime})
	}
	p.mcCache = out
	p.mcCacheAt = time.Now()
	return out, nil
}

// LatestReleaseMCVersion — поточна стабільна версія (для дефолтного вибору у формі створення збірки).
func (p *VersionsProvider) LatestReleaseMCVersion() (string, error) {
	data, err := p.get("https://launchermeta.mojang.com/mc/game/version_manifest_v2.json")
	if err != nil {
		return "", err
	}
	var m mojangManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	return m.Latest.Release, nil
}

type fabricLoaderMeta struct {
	Loader struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
	} `json:"loader"`
}

// GetFabricLoaderVersions повертає версії Fabric loader, сумісні з вказаною версією Minecraft.
func (p *VersionsProvider) GetFabricLoaderVersions(mcVersion string) ([]LoaderVersionEntry, error) {
	if cached, ok := p.cachedLoader(LoaderFabric, mcVersion); ok {
		return cached, nil
	}
	url := "https://meta.fabricmc.net/v2/versions/loader/" + strings.TrimSpace(mcVersion)
	data, err := p.get(url)
	if err != nil {
		return nil, fmt.Errorf("Fabric Meta: %w", err)
	}
	var raw []fabricLoaderMeta
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := make([]LoaderVersionEntry, 0, len(raw))
	for _, r := range raw {
		out = append(out, LoaderVersionEntry{
			Version: r.Loader.Version,
			Stable:  r.Loader.Stable,
		})
	}
	prismSortAndRecommend(out)
	p.storeLoader(LoaderFabric, mcVersion, out)
	return out, nil
}

type quiltLoaderMeta struct {
	Loader struct {
		Version string `json:"version"`
	} `json:"loader"`
}

func (p *VersionsProvider) GetQuiltLoaderVersions(mcVersion string) ([]LoaderVersionEntry, error) {
	if cached, ok := p.cachedLoader(LoaderQuilt, mcVersion); ok {
		return cached, nil
	}
	url := "https://meta.quiltmc.org/v3/versions/loader/" + strings.TrimSpace(mcVersion)
	data, err := p.get(url)
	if err != nil {
		return nil, fmt.Errorf("Quilt Meta: %w", err)
	}
	var raw []quiltLoaderMeta
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := make([]LoaderVersionEntry, 0, len(raw))
	for _, r := range raw {
		out = append(out, LoaderVersionEntry{Version: r.Loader.Version, Stable: true})
	}
	prismSortAndRecommend(out)
	p.storeLoader(LoaderQuilt, mcVersion, out)
	return out, nil
}

type mavenMetadata struct {
	Versioning struct {
		Versions struct {
			Version []string `xml:"version"`
		} `xml:"versions"`
	} `xml:"versioning"`
}

// GetForgeLoaderVersions повертає версії Forge, сумісні з вказаною версією Minecraft.
func (p *VersionsProvider) GetForgeLoaderVersions(mcVersion string) ([]LoaderVersionEntry, error) {
	if cached, ok := p.cachedLoader(LoaderForge, mcVersion); ok {
		return cached, nil
	}
	mcVersion = strings.TrimSpace(mcVersion)

	list, err := p.prism.Index(prismmeta.UIDForge)
	if err == nil {
		out := prismEntriesToLoaderVersions(prismmeta.FilterByMinecraft(list, mcVersion))
		p.storeLoader(LoaderForge, mcVersion, out)
		return out, nil
	}
	prismErr := err

	out, mavenErr := p.getForgeLoaderVersionsMaven(mcVersion)
	if mavenErr != nil {
		return nil, fmt.Errorf("Forge: Prism-meta: %v; Maven: %v", prismErr, mavenErr)
	}
	p.storeLoader(LoaderForge, mcVersion, out)
	return out, nil
}

// getForgeLoaderVersionsMaven — колишній шлях через maven-metadata.xml Forge.
func (p *VersionsProvider) getForgeLoaderVersionsMaven(mcVersion string) ([]LoaderVersionEntry, error) {
	data, err := p.get("https://maven.minecraftforge.net/net/minecraftforge/forge/maven-metadata.xml")
	if err != nil {
		return nil, fmt.Errorf("Forge Maven: %w", err)
	}
	var meta mavenMetadata
	if err := xml.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	prefix := mcVersion + "-"
	out := make([]LoaderVersionEntry, 0, 16)
	for _, v := range meta.Versioning.Versions.Version {
		if !strings.HasPrefix(v, prefix) {
			continue
		}
		forgeVer := strings.TrimPrefix(v, prefix)
		if idx := strings.Index(forgeVer, "-"); idx >= 0 {
			continue
		}
		out = append(out, LoaderVersionEntry{Version: forgeVer, Stable: true})
	}
	prismSortAndRecommend(out)
	return out, nil
}

// GetNeoForgeLoaderVersions повертає версії NeoForge для вказаної версії Minecraft з мета-сервера Prism.
func (p *VersionsProvider) GetNeoForgeLoaderVersions(mcVersion string) ([]LoaderVersionEntry, error) {
	if cached, ok := p.cachedLoader(LoaderNeoForge, mcVersion); ok {
		return cached, nil
	}
	mcVersion = strings.TrimSpace(mcVersion)

	list, err := p.prism.Index(prismmeta.UIDNeoForge)
	if err == nil {
		out := prismEntriesToLoaderVersions(prismmeta.FilterByMinecraft(list, mcVersion))
		p.storeLoader(LoaderNeoForge, mcVersion, out)
		return out, nil
	}
	prismErr := err

	out, mavenErr := p.getNeoForgeLoaderVersionsMaven(mcVersion)
	if mavenErr != nil {
		return nil, fmt.Errorf("NeoForge: Prism-meta: %v; Maven: %v", prismErr, mavenErr)
	}
	p.storeLoader(LoaderNeoForge, mcVersion, out)
	return out, nil
}

// getNeoForgeLoaderVersionsMaven — колишній шлях через maven-metadata.xml NeoForge.
func (p *VersionsProvider) getNeoForgeLoaderVersionsMaven(mcVersion string) ([]LoaderVersionEntry, error) {
	mcVersion = strings.TrimSpace(mcVersion)
	legacy := mcVersion == "1.20.1"

	metaURL := "https://maven.neoforged.net/releases/net/neoforged/neoforge/maven-metadata.xml"
	prefix := mcVersion
	parts := strings.SplitN(mcVersion, ".", 2)
	if len(parts) == 2 {
		prefix = parts[1] + "."
	}
	if legacy {
		metaURL = "https://maven.neoforged.net/releases/net/neoforged/forge/maven-metadata.xml"
		prefix = mcVersion + "-"
	}

	data, err := p.get(metaURL)
	if err != nil {
		return nil, fmt.Errorf("NeoForge Maven: %w", err)
	}
	var meta mavenMetadata
	if err := xml.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	out := make([]LoaderVersionEntry, 0, 16)
	for _, v := range meta.Versioning.Versions.Version {
		if !strings.HasPrefix(v, prefix) {
			continue
		}
		ver := strings.TrimPrefix(v, prefix)
		if ver == "" {
			continue
		}
		out = append(out, LoaderVersionEntry{Version: ver, Stable: true})
	}
	prismSortAndRecommend(out)
	return out, nil
}

// prismEntriesToLoaderVersions конвертує відсортований список Prism-meta у LoaderVersionEntry.
func prismEntriesToLoaderVersions(entries []prismmeta.IndexEntry) []LoaderVersionEntry {
	out := make([]LoaderVersionEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, LoaderVersionEntry{
			Version: e.Version,
			Stable:  prismmeta.IsStableVersion(e.Version),
		})
	}
	rec := prismmeta.RecommendedVersion(entries)
	for i := range out {
		out[i].Recommended = out[i].Version == rec
	}
	return out
}

// prismSortAndRecommend — порт логіки Prism для списку версій лоадера:.
func prismSortAndRecommend(list []LoaderVersionEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		return versions.Compare(list[i].Version, list[j].Version) > 0
	})
	rec := pickRecommendedLoaderVersion(list)
	for i := range list {
		list[i].Recommended = list[i].Version == rec
	}
}

// pickRecommendedLoaderVersion — порт Prism getBetterVersion().
func pickRecommendedLoaderVersion(list []LoaderVersionEntry) string {
	best := ""
	bestStable := false
	for _, e := range list {
		if e.Version == "" {
			continue
		}
		if best == "" {
			best, bestStable = e.Version, e.Stable
			continue
		}
		if e.Stable == bestStable {
			if versions.Compare(e.Version, best) > 0 {
				best = e.Version
			}
		} else if e.Stable {
			best, bestStable = e.Version, true
		}
	}
	return best
}

// GetAvailableLoaders повертає лоадери, для яких існують версії під вказану версію Minecraft.
func (p *VersionsProvider) GetAvailableLoaders(mcVersion string) []Loader {
	available := []Loader{LoaderVanilla}
	candidates := []Loader{LoaderFabric, LoaderQuilt, LoaderForge, LoaderNeoForge}
	for _, l := range candidates {
		if (l == LoaderFabric || l == LoaderQuilt) && versions.Compare(mcVersion, "1.14") < 0 {
			continue
		}
		list, err := p.GetLoaderVersions(l, mcVersion)
		if err != nil {
			available = append(available, l)
			continue
		}
		if len(list) > 0 {
			available = append(available, l)
		}
	}
	return available
}

func (p *VersionsProvider) cachedLoader(l Loader, mcVersion string) ([]LoaderVersionEntry, bool) {
	entry, ok := p.loaderCache[l]
	if !ok || time.Since(entry.at) >= cacheTTL {
		return nil, false
	}
	v, ok := entry.versions[mcVersion]
	return v, ok
}

func (p *VersionsProvider) storeLoader(l Loader, mcVersion string, versions []LoaderVersionEntry) {
	entry, ok := p.loaderCache[l]
	if !ok || entry.versions == nil {
		entry = loaderCacheEntry{versions: map[string][]LoaderVersionEntry{}}
	}
	entry.versions[mcVersion] = versions
	entry.at = time.Now()
	p.loaderCache[l] = entry
}

// GetLoaderVersions — єдина точка входу для UI: обирає потрібний провайдер за типом лоадера.
func (p *VersionsProvider) GetLoaderVersions(loader Loader, mcVersion string) ([]LoaderVersionEntry, error) {
	switch loader {
	case LoaderFabric:
		return p.GetFabricLoaderVersions(mcVersion)
	case LoaderQuilt:
		return p.GetQuiltLoaderVersions(mcVersion)
	case LoaderForge:
		return p.GetForgeLoaderVersions(mcVersion)
	case LoaderNeoForge:
		return p.GetNeoForgeLoaderVersions(mcVersion)
	case LoaderVanilla:
		return nil, nil
	default:
		return nil, fmt.Errorf("невідомий лоадер: %s", loader)
	}
}

// ValidateLoaderVersion перевіряє.
func (p *VersionsProvider) ValidateLoaderVersion(loader Loader, mcVersion, loaderVersion string) (bool, []string, error) {
	if loader == LoaderVanilla || loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return true, nil, nil
	}

	versions, err := p.GetLoaderVersions(loader, mcVersion)
	if err != nil {
		return false, nil, fmt.Errorf("не вдалося отримати список версій: %w", err)
	}

	if len(versions) == 0 {
		return false, nil, fmt.Errorf("%s не підтримує Minecraft %s", loader, mcVersion)
	}

	for _, v := range versions {
		if v.Version == loaderVersion {
			return true, nil, nil
		}
	}

	available := make([]string, 0, 10)
	for i, v := range versions {
		if i >= 10 {
			break
		}
		if v.Recommended {
			available = append(available, v.Version+" (рекомендовано)")
		} else {
			available = append(available, v.Version)
		}
	}

	return false, available, nil
}
