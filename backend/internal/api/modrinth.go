package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"shaurma-launcher-backend/internal/netproxy"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
)

type ModrinthClient struct {
	baseURL string
	client  *http.Client
}

func NewModrinthClient() *ModrinthClient {
	return &ModrinthClient{
		baseURL: "https://api.modrinth.com/v2",
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				Proxy:                 netproxy.Func,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          64,
				MaxIdleConnsPerHost:   32,
				MaxConnsPerHost:       0,
				IdleConnTimeout:       120 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
				DialContext: (&net.Dialer{
					Timeout:   8 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
			},
		},
	}
}

// StatusError — Modrinth API відповів кодом помилки.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("Modrinth API error: %d", e.Status) }

// isStatus перевіряє, що err — відповідь Modrinth з кодом status.
func isStatus(err error, status int) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == status
}

// isClientError перевіряє, що Modrinth відхилив запит із кодом 4xx.
func isClientError(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status >= 400 && se.Status < 500
}

func (c *ModrinthClient) fetch(path string, params map[string]string) ([]byte, error) {
	return c.fetchJSON("GET", path, params, nil)
}

// fetchV3 — GET до API v3 (організації та is_owner у командах є лише там; v2 на /organization/* відповідає 404).
func (c *ModrinthClient) fetchV3(path string, params map[string]string) ([]byte, error) {
	v3 := *c
	v3.baseURL = strings.TrimSuffix(c.baseURL, "/v2") + "/v3"
	return v3.fetchJSON("GET", path, params, nil)
}

// fetchJSON виконує HTTP-запит (GET/POST/...) до Modrinth API.
func (c *ModrinthClient) fetchJSON(method, path string, params map[string]string, body any) ([]byte, error) {
	u, _ := url.Parse(c.baseURL + path)
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	var bodyBytes []byte
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyBytes = payload
	}

	for attempt := 0; attempt < 3; attempt++ {
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequest(method, u.String(), bodyReader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "shaurma-team/shaurma-launcher/2.0 (+https://github.com/B23101/Shaurma-Launcher)")
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.client.Do(req)
		if err != nil {
			var netErr net.Error
			if attempt == 2 || (errors.As(err, &netErr) && netErr.Timeout()) {
				return nil, err
			}
			time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			time.Sleep(time.Duration(attempt+1) * 700 * time.Millisecond)
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, &StatusError{Status: resp.StatusCode}
		}
		return io.ReadAll(resp.Body)
	}
	return nil, fmt.Errorf("Modrinth API: rate limit")
}

// GetVersionsByHashes resolve декілька файлів за SHA1 одним запитом (POST /version_files?algorithm=sha1).
func (c *ModrinthClient) GetVersionsByHashes(hashes []string) (map[string]*FullVersion, error) {
	if len(hashes) == 0 {
		return map[string]*FullVersion{}, nil
	}
	out := map[string]*FullVersion{}
	const chunkSize = 200
	for start := 0; start < len(hashes); start += chunkSize {
		end := start + chunkSize
		if end > len(hashes) {
			end = len(hashes)
		}
		chunk := hashes[start:end]
		data, err := c.fetchJSON("POST", "/version_files", nil, map[string]any{"hashes": chunk, "algorithm": "sha1"})
		if err != nil {
			return nil, err
		}
		var versions map[string]mrVersion
		if err := json.Unmarshal(data, &versions); err != nil {
			return nil, err
		}
		for h, v := range versions {
			out[h] = versionToFull(&v)
		}
	}
	return out, nil
}

// GetLatestVersionsByHashes — batch-перевірка оновлень одним запитом.
func (c *ModrinthClient) GetLatestVersionsByHashes(hashes, loaders, gameVersions []string) (map[string]*FullVersion, error) {
	return c.GetLatestVersionsByHashesFiltered(hashes, loaders, gameVersions, nil)
}

// GetLatestVersionsByHashesFiltered — те саме, але з фільтром каналу релізів (version_types).
func (c *ModrinthClient) GetLatestVersionsByHashesFiltered(hashes, loaders, gameVersions, versionTypes []string) (map[string]*FullVersion, error) {
	if len(hashes) == 0 {
		return map[string]*FullVersion{}, nil
	}
	out := map[string]*FullVersion{}
	const chunkSize = 500
	for start := 0; start < len(hashes); start += chunkSize {
		end := start + chunkSize
		if end > len(hashes) {
			end = len(hashes)
		}
		chunk := hashes[start:end]
		body := map[string]any{
			"hashes":    chunk,
			"algorithm": "sha1",
			"loaders":   loaders,
		}
		// Проксі не має версії гри, а порожній рядок у фільтрі не збігається ні з чим.
		if games := slices.DeleteFunc(slices.Clone(gameVersions), func(v string) bool { return v == "" }); len(games) > 0 {
			body["game_versions"] = games
		}
		if len(versionTypes) > 0 {
			body["version_types"] = versionTypes
		}
		data, err := c.fetchJSON("POST", "/version_files/update", nil, body)
		if err != nil && len(versionTypes) > 0 && isClientError(err) {
			delete(body, "version_types")
			data, err = c.fetchJSON("POST", "/version_files/update", nil, body)
		}
		if err != nil {
			return nil, err
		}
		var versions map[string]mrVersion
		if err := json.Unmarshal(data, &versions); err != nil {
			return nil, err
		}
		for h, v := range versions {
			out[h] = versionToFull(&v)
		}
	}
	return out, nil
}

// GetVersionsByHashes512 resolve декілька файлів за SHA512 одним запитом (POST /version_files?algorithm=sha512).
func (c *ModrinthClient) GetVersionsByHashes512(hashes []string) (map[string]*FullVersion, error) {
	if len(hashes) == 0 {
		return map[string]*FullVersion{}, nil
	}
	out := map[string]*FullVersion{}
	const chunkSize = 200
	for start := 0; start < len(hashes); start += chunkSize {
		end := start + chunkSize
		if end > len(hashes) {
			end = len(hashes)
		}
		chunk := hashes[start:end]
		data, err := c.fetchJSON("POST", "/version_files", nil, map[string]any{"hashes": chunk, "algorithm": "sha512"})
		if err != nil {
			return nil, err
		}
		var versions map[string]mrVersion
		if err := json.Unmarshal(data, &versions); err != nil {
			return nil, err
		}
		for h, v := range versions {
			out[h] = versionToFull(&v)
		}
	}
	return out, nil
}

// GetProjectsBatch повертає інформацію.
func (c *ModrinthClient) GetProjectsBatch(ids []string) (map[string]*ModrinthProjectInfo, error) {
	out := map[string]*ModrinthProjectInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	const chunkSize = 50
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		idsJSON, _ := json.Marshal(chunk)
		data, err := c.fetch("/projects", map[string]string{"ids": string(idsJSON)})
		if err != nil {
			return nil, err
		}
		var raw []struct {
			ID         string `json:"id"`
			Slug       string `json:"slug"`
			Title      string `json:"title"`
			IconURL    string `json:"icon_url"`
			ClientSide string `json:"client_side"`
			ServerSide string `json:"server_side"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, err
		}
		for _, r := range raw {
			if r.ID == "" {
				continue
			}
			p := &ModrinthProjectInfo{ID: r.ID, Slug: r.Slug, Title: r.Title, IconURL: r.IconURL,
				ClientSide: r.ClientSide, ServerSide: r.ServerSide}
			out[r.ID] = p
			projectCacheMu.Lock()
			projectCache[r.ID] = p
			projectCacheMu.Unlock()
		}
	}
	return out, nil
}

type mrHit struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Slug        string   `json:"slug"`
	ProjectType string   `json:"project_type"`
	Versions    []string `json:"versions"`
	Downloads   int64    `json:"downloads"`
	IconURL     string   `json:"icon_url"`
	ClientSide  string   `json:"client_side"`
}

func (c *ModrinthClient) Search(query string, limit int) ([]model.BrowserEntry, error) {
	params := map[string]string{
		"query":  query,
		"limit":  fmt.Sprintf("%d", limit),
		"facets": `[["project_type:modpack","project_type:mod","project_type:shader","project_type:resourcepack"]]`,
	}
	data, err := c.fetch("/search", params)
	if err != nil {
		return nil, err
	}
	var result struct {
		Hits []mrHit `json:"hits"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	var entries []model.BrowserEntry
	for _, h := range result.Hits {
		entries = append(entries, model.BrowserEntry{
			ID:          h.Slug,
			Name:        h.Title,
			Type:        h.ProjectType,
			Description: h.Description,
			Downloads:   h.Downloads,
			IconURL:     h.IconURL,
			Source:      "modrinth",
		})
	}
	return entries, nil
}

// ModrinthProjectInfo — коротка інформація про проєкт (для іконок/посилань).
type ModrinthProjectInfo struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	IconURL    string `json:"iconUrl"`
	ClientSide string `json:"clientSide,omitempty"`
	ServerSide string `json:"serverSide,omitempty"`
}

// projectCache — in-memory кеш проєктів (іконки/слаги).
var (
	projectCacheMu sync.Mutex
	projectCache   = map[string]*ModrinthProjectInfo{}
)

// GetProject повертає інформацію про проєкт (з кешем).
func (c *ModrinthClient) GetProject(projectID string) (*ModrinthProjectInfo, error) {
	if projectID == "" {
		return nil, fmt.Errorf("порожній projectID")
	}
	projectCacheMu.Lock()
	if p, ok := projectCache[projectID]; ok {
		projectCacheMu.Unlock()
		return p, nil
	}
	projectCacheMu.Unlock()

	data, err := c.fetch("/project/"+url.PathEscape(projectID), nil)
	if err != nil {
		return nil, err
	}
	var raw struct {
		ID         string `json:"id"`
		Slug       string `json:"slug"`
		Title      string `json:"title"`
		IconURL    string `json:"icon_url"`
		ClientSide string `json:"client_side"`
		ServerSide string `json:"server_side"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	p := &ModrinthProjectInfo{ID: raw.ID, Slug: raw.Slug, Title: raw.Title, IconURL: raw.IconURL,
		ClientSide: raw.ClientSide, ServerSide: raw.ServerSide}
	projectCacheMu.Lock()
	projectCache[projectID] = p
	projectCacheMu.Unlock()
	return p, nil
}

// GetProjectVersions повертає список версій проєкту.
func (c *ModrinthClient) GetProjectVersions(projectID, gameVersion, loader string) ([]mrVersion, error) {
	return c.getProjectVersions(projectID, gameVersion, loader, true)
}

func (c *ModrinthClient) GetProjectVersionSummaries(projectID, gameVersion, loader string) ([]mrVersion, error) {
	path := "/project/" + url.PathEscape(projectID) + "/version"
	params := map[string]string{"include_changelog": "false"}
	if gameVersion != "" {
		fields, _ := json.Marshal(map[string][]string{"game_versions": {gameVersion}})
		params["loader_fields"] = string(fields)
	}
	if data, err := c.fetchV3(path, params); err == nil {
		var raw []catalogVersion
		if json.Unmarshal(data, &raw) == nil {
			versions := make([]mrVersion, 0, len(raw))
			for _, v := range raw {
				version := v.normalized()
				if LoaderFits(version.Loaders, loader) {
					versions = append(versions, version)
				}
			}
			preferNativeBuilds(versions, loader)
			return versions, nil
		}
	}
	return c.getProjectVersions(projectID, gameVersion, loader, false)
}

type catalogVersion struct {
	mrVersion
	ModpackLoaders []string `json:"mrpack_loaders"`
}

func (v catalogVersion) normalized() mrVersion {
	if slices.Contains(v.Loaders, "mrpack") {
		v.Loaders = v.ModpackLoaders
	}
	return v.mrVersion
}

func (c *ModrinthClient) getProjectVersions(projectID, gameVersion, loader string, includeChangelog bool) ([]mrVersion, error) {
	path := "/project/" + url.PathEscape(projectID) + "/version"
	params := map[string]string{}
	if !includeChangelog {
		params["include_changelog"] = "false"
	}
	if gameVersion != "" {
		gv, _ := json.Marshal([]string{gameVersion})
		params["game_versions"] = string(gv)
	}
	if loader != "" {
		params["loaders"] = loaderFamilyJSON(loader)
	}
	data, err := c.fetch(path, params)
	if err != nil {
		return nil, err
	}
	var versions []mrVersion
	if err := json.Unmarshal(data, &versions); err != nil {
		return nil, err
	}
	preferNativeBuilds(versions, loader)
	return versions, nil
}

// versionToOption конвертує mrVersion у model.ModVersionOption (менеджер модів).
func versionToOption(v mrVersion) *model.ModVersionOption {
	opt := &model.ModVersionOption{
		ID: v.ID, Name: v.Name, VersionNumber: v.VersionNumber,
		DatePublished: v.DatePublished, VersionType: v.VersionType, Changelog: v.Changelog,
	}
	if len(v.GameVersions) > 0 {
		opt.GameVersion = v.GameVersions[0]
	}
	if len(v.Loaders) > 0 {
		opt.Loader = v.Loaders[0]
	}
	if len(v.Files) > 0 {
		f := v.Files[v.PrimaryFileIndex()]
		opt.URL = f.URL
		opt.Filename = f.Filename
		opt.Sha1 = f.Hashes.Sha1
	}
	return opt
}

// LatestVersionFor повертає найсвіжішу версію проєкту під конкретну версію гри та лоадер.
func (c *ModrinthClient) LatestVersionFor(projectID, gameVersion, loader string, allowAlphaBeta bool) (*model.ModVersionOption, error) {
	versions, err := c.GetProjectVersions(projectID, gameVersion, loader)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, nil
	}
	if allowAlphaBeta {
		return versionToOption(versions[0]), nil
	}
	for _, v := range versions {
		if v.VersionType == "release" {
			return versionToOption(v), nil
		}
	}
	return versionToOption(versions[0]), nil
}

// AllVersionsFor повертає список версій проєкту (модалка «Змінити версію»).
func (c *ModrinthClient) AllVersionsFor(projectID, gameVersion, loader string) ([]model.ModVersionOption, error) {
	versions, err := c.GetProjectVersions(projectID, gameVersion, loader)
	if err != nil {
		return nil, err
	}
	out := make([]model.ModVersionOption, 0, len(versions))
	for _, v := range versions {
		if opt := versionToOption(v); opt != nil {
			out = append(out, *opt)
		}
	}
	return out, nil
}

type mrBrowserHit struct {
	ProjectID       string   `json:"project_id"`
	Title           string   `json:"title"`
	Name            string   `json:"name"`
	Slug            string   `json:"slug"`
	ProjectType     string   `json:"project_type"`
	Description     string   `json:"description"`
	Summary         string   `json:"summary"`
	Versions        []string `json:"versions"`
	GameVersions    []string `json:"game_versions"`
	Downloads       int64    `json:"downloads"`
	Followers       int64    `json:"follows"`
	IconURL         string   `json:"icon_url"`
	Categories      []string `json:"categories"`
	Loaders         []string `json:"loaders"`
	Author          string   `json:"author"`
	Organization    string   `json:"organization"`
	DateCreated     string   `json:"date_created"`
	DateModified    string   `json:"date_modified"`
	FeaturedGallery string   `json:"featured_gallery"`
	Gallery         []string `json:"gallery"`
}

// BrowserSearchParams — параметри пошуку контенту (браузер).
type BrowserSearchParams struct {
	Query        string
	ProjectType  string
	GameVersion  string
	Loader       string
	ExtraLoaders []string
	Categories   []string
	Sort         string
	Client       bool
	Server       bool
	OpenSource   bool
	Limit        int
	Offset       int
	Advanced     BrowserAdvancedFilters
}

type BrowserAdvancedFilters struct {
	CategoryGroups      [][]string                `json:"categoryGroups"`
	ExcludedCategories  []string                  `json:"excludedCategories"`
	IncludedDisclosures []string                  `json:"includedDisclosures"`
	ExcludedDisclosures []string                  `json:"excludedDisclosures"`
	DependencyID        string                    `json:"dependencyId"`
	Dependencies        []BrowserDependencyFilter `json:"dependencies"`
	ExcludedLoaders     []string                  `json:"excludedLoaders"`
	ExcludedTypes       []string                  `json:"excludedTypes"`
	ExcludedProjects    []string                  `json:"excludedProjects"`
	ClosedSource        bool                      `json:"closedSource"`
	// ServerTarget — шукаємо для сервера: сховати лише те, що на сервері не працює.
	ServerTarget bool `json:"serverTarget"`
}

type BrowserDependencyFilter struct {
	ID    string   `json:"id"`
	Kinds []string `json:"kinds"`
}

// mrSearchResponse — відповідь /search.
type mrSearchResponse struct {
	Hits      []mrBrowserHit `json:"hits"`
	Offset    int            `json:"offset"`
	Limit     int            `json:"limit"`
	TotalHits int            `json:"total_hits"`
}

// SearchBrowser шукає контент за типом/версією/лоадером/сортуванням.
func (c *ModrinthClient) SearchBrowser(p BrowserSearchParams) ([]model.BrowserEntry, int, error) {
	if p.Limit <= 0 {
		p.Limit = 20
	}
	params := map[string]string{
		"query":  p.Query,
		"limit":  fmt.Sprintf("%d", p.Limit),
		"offset": fmt.Sprintf("%d", p.Offset),
	}
	index := p.Sort
	if index == "" || index == "featured" {
		index = "relevance"
	}
	if index != "relevance" {
		params["index"] = index
	}
	var facets [][]string
	if p.ProjectType != "" {
		facets = append(facets, []string{"project_type:" + p.ProjectType})
	}
	if versions := browserFacetValues("versions:", p.GameVersion); len(versions) != 0 {
		facets = append(facets, versions)
	}
	if p.Loader != "" && loaderFacetApplies(p.ProjectType) {
		facets = append(facets, browserFacetValues("categories:", strings.ToLower(p.Loader), strings.ToLower(strings.Join(p.ExtraLoaders, ","))))
	}
	categoryGroups := p.Advanced.CategoryGroups
	if len(p.Categories) > 0 {
		categoryGroups = append(categoryGroups, p.Categories)
	}
	for _, group := range categoryGroups {
		if len(group) == 0 {
			continue
		}
		cats := make([]string, 0, len(group))
		for _, c := range group {
			cats = append(cats, "categories:"+c)
		}
		facets = append(facets, cats)
	}
	for _, c := range p.Advanced.ExcludedCategories {
		facets = append(facets, []string{"categories!=" + c})
	}
	for _, loader := range p.Advanced.ExcludedLoaders {
		facets = append(facets, []string{"categories!=" + loader})
	}
	for _, kind := range p.Advanced.ExcludedTypes {
		facets = append(facets, []string{"all_project_types!=" + kind})
	}
	for _, id := range p.Advanced.ExcludedProjects {
		facets = append(facets, []string{"project_id!=" + id})
	}
	for _, d := range p.Advanced.IncludedDisclosures {
		facets = append(facets, []string{"disclosure_types:" + d})
	}
	for _, d := range p.Advanced.ExcludedDisclosures {
		facets = append(facets, []string{"disclosure_types!=" + d})
	}
	dependencies := append([]BrowserDependencyFilter{}, p.Advanced.Dependencies...)
	if p.Advanced.DependencyID != "" {
		dependencies = append(dependencies, BrowserDependencyFilter{ID: p.Advanced.DependencyID})
	}
	if p.Client || p.Server {
		if len(dependencies) == 0 {
			facets = append(facets, createEnvironmentFacets(p.Client, p.Server)...)
		} else {
			facets = append(facets, browserEnvironmentOptions(p.Client, p.Server))
		}
	}
	if p.Advanced.ServerTarget {
		if len(dependencies) == 0 {
			facets = append(facets, []string{"server_side!=unsupported"})
		} else {
			facets = append(facets, []string{"environment!=client_only"}, []string{"environment!=singleplayer_only"})
		}
	}
	if p.OpenSource {
		facets = append(facets, []string{"open_source:true"})
	} else if p.Advanced.ClosedSource {
		facets = append(facets, []string{"open_source:false"})
	}
	if len(facets) > 0 {
		fj, _ := json.Marshal(facets)
		params["facets"] = string(fj)
	}
	fetch := c.fetch
	if len(dependencies) > 0 {
		filters := append(browserV3Filters(facets), browserDependencyFilters(p.ProjectType, dependencies)...)
		params["new_filters"] = strings.Join(filters, " AND ")
		delete(params, "facets")
		fetch = c.fetchV3
	}
	cacheKey := params["query"] + "|" + params["limit"] + "|" + params["offset"] + "|" + params["index"] + "|" + params["facets"] + "|" + params["new_filters"]
	data, err := searchCacheGet(cacheKey, func() ([]byte, error) {
		return fetch("/search", params)
	})
	if err != nil {
		return nil, 0, err
	}
	var res mrSearchResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, 0, err
	}
	out := make([]model.BrowserEntry, 0, len(res.Hits))
	for _, h := range res.Hits {
		entry := model.BrowserEntry{
			ID:           h.Slug,
			ProjectID:    h.ProjectID,
			Name:         firstNonEmptyStr(h.Title, h.Name),
			Type:         firstNonEmptyStr(h.ProjectType, p.ProjectType),
			Description:  firstNonEmptyStr(h.Description, h.Summary),
			Downloads:    h.Downloads,
			Followers:    h.Followers,
			IconURL:      h.IconURL,
			Source:       "modrinth",
			Author:       firstNonEmptyStr(h.Organization, h.Author),
			Categories:   h.Categories,
			Loaders:      h.Loaders,
			DateCreated:  h.DateCreated,
			DateModified: h.DateModified,
		}
		if len(h.Versions) == 0 {
			h.Versions = h.GameVersions
		}
		if len(h.Versions) > 0 {
			entry.MCVersion = h.Versions[0]
		}
		if len(h.Loaders) > 0 {
			entry.Loader = h.Loaders[0]
		}
		if h.FeaturedGallery != "" {
			entry.BannerURL = h.FeaturedGallery
		} else if len(h.Gallery) > 0 {
			entry.BannerURL = h.Gallery[0]
		}
		out = append(out, entry)
	}
	return out, res.TotalHits, nil
}

// loaderFacetApplies — чи має лоадер-фасет зміст для цього типу контенту.
func loaderFacetApplies(projectType string) bool {
	switch strings.ToLower(projectType) {
	case "mod", "modpack", "plugin", "shader", "":
		return true
	default:
		return false
	}
}

func createEnvironmentFacets(client, server bool) [][]string {
	var facets [][]string
	switch {
	case client && server:
		facets = append(facets, []string{"client_side:required"}, []string{"server_side:required"})
	case client:
		facets = append(facets,
			[]string{"client_side:optional", "client_side:required"},
			[]string{"server_side:optional", "server_side:unsupported"},
		)
	case server:
		facets = append(facets,
			[]string{"client_side:optional", "client_side:unsupported"},
			[]string{"server_side:optional", "server_side:required"},
		)
	}
	return facets
}

// ModrinthGalleryImage — один елемент gallery проєкту (скріншот).
type ModrinthGalleryImage struct {
	URL         string `json:"url"`
	RawURL      string `json:"raw_url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Created     string `json:"created"`
	Featured    bool   `json:"featured"`
}

// GetProjectAuthor повертає ім'я власника проєкту (team → власник).
func (c *ModrinthClient) GetProjectAuthor(projectID string) (string, error) {
	a, err := c.GetProjectAuthorFull(projectID)
	if err != nil {
		return "", err
	}
	return a.Username, nil
}

// ModrinthAuthor — власник проєкту (з /project/{id}/members): ID + ім'я + аватар + роль.
type ModrinthAuthor struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Role      string `json:"role"`
}

// GetProjectAuthorFull повертає повну інформацію про власника проєкту.
func (c *ModrinthClient) GetProjectAuthorFull(projectID string) (*ModrinthAuthor, error) {
	if projectID == "" {
		return &ModrinthAuthor{}, nil
	}
	data, err := c.fetch("/project/"+url.PathEscape(projectID)+"/members", nil)
	if err != nil {
		return &ModrinthAuthor{}, err
	}
	var members []struct {
		User struct {
			ID        string `json:"id"`
			Username  string `json:"username"`
			AvatarURL string `json:"avatar_url"`
		} `json:"user"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal(data, &members); err != nil {
		return &ModrinthAuthor{}, err
	}
	for _, m := range members {
		if m.Role == "Owner" && m.User.Username != "" {
			return &ModrinthAuthor{ID: m.User.ID, Username: m.User.Username, AvatarURL: m.User.AvatarURL, Role: m.Role}, nil
		}
	}
	if len(members) > 0 {
		m := members[0]
		return &ModrinthAuthor{ID: m.User.ID, Username: m.User.Username, AvatarURL: m.User.AvatarURL, Role: m.Role}, nil
	}
	return &ModrinthAuthor{}, nil
}

// ModrinthUserProfile — профіль користувача (GET /user/{id}).
type ModrinthUserProfile struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	Bio       string `json:"bio"`
	Role      string `json:"role"`
	Created   string `json:"created"`
}

// GetUserProfile повертає профіль користувача Modrinth за ID або username (GET /user/{id}).
func (c *ModrinthClient) GetUserProfile(userID string) (*ModrinthUserProfile, error) {
	if userID == "" {
		return nil, fmt.Errorf("порожній userID")
	}
	data, err := c.fetch("/user/"+url.PathEscape(userID), nil)
	if err != nil {
		return nil, err
	}
	var p ModrinthUserProfile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

type ModrinthUserProject struct {
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	ProjectType string   `json:"project_type"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Downloads   int64    `json:"downloads"`
	Follows     int64    `json:"follows"`
	IconURL     string   `json:"icon_url"`
	Author      string   `json:"author"`
	Versions    []string `json:"versions"`
}

// GetUserProjects повертає всі проєкти користувача (GET /user/{id}/projects).
func (c *ModrinthClient) GetUserProjects(userID string) ([]ModrinthUserProject, error) {
	if userID == "" {
		return nil, fmt.Errorf("порожній userID")
	}
	data, err := c.fetch("/user/"+url.PathEscape(userID)+"/projects", nil)
	if err != nil {
		return nil, err
	}
	var out []ModrinthUserProject
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ModrinthOrganization — профіль організації (GET /organization/{id}, v3).
type ModrinthOrganization struct {
	ID          string               `json:"id"`
	Slug        string               `json:"slug"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	IconURL     string               `json:"icon_url"`
	Created     string               `json:"created"`
	Members     []ModrinthTeamMember `json:"members"`
}

// ModrinthTeamMember — учасник команди проєкту чи організації (v3).
type ModrinthTeamMember struct {
	User struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Role     string `json:"role"`
	IsOwner  bool   `json:"is_owner"`
	Accepted *bool  `json:"accepted"`
	Ordering int64  `json:"ordering"`
}

// GetProjectMembers повертає всіх учасників команди проєкту (GET /v3/project/{id}/members).
func (c *ModrinthClient) GetProjectMembers(projectID string) ([]ModrinthTeamMember, error) {
	if projectID == "" {
		return nil, fmt.Errorf("порожній projectID")
	}
	data, err := c.fetchV3("/project/"+url.PathEscape(projectID)+"/members", nil)
	if err != nil {
		return nil, err
	}
	var out []ModrinthTeamMember
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetOrganizationProfile повертає профіль організації (GET /organization/{id}).
func (c *ModrinthClient) GetOrganizationProfile(orgID string) (*ModrinthOrganization, error) {
	if orgID == "" {
		return nil, fmt.Errorf("порожній orgID")
	}
	data, err := c.fetchV3("/organization/"+url.PathEscape(orgID), nil)
	if err != nil {
		return nil, err
	}
	var o ModrinthOrganization
	if err := json.Unmarshal(data, &o); err != nil {
		return nil, err
	}
	return &o, nil
}

// GetOrganizationProjects повертає проєкти організації (GET /organization/ {id}/projects, v3).
func (c *ModrinthClient) GetOrganizationProjects(orgID string) ([]ModrinthUserProject, error) {
	if orgID == "" {
		return nil, fmt.Errorf("порожній orgID")
	}
	data, err := c.fetchV3("/organization/"+url.PathEscape(orgID)+"/projects", nil)
	if err != nil {
		return nil, err
	}
	var ids []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil, err
	}
	out := []ModrinthUserProject{}
	for start := 0; start < len(ids); start += 100 {
		end := min(start+100, len(ids))
		list := make([]string, 0, end-start)
		for _, it := range ids[start:end] {
			list = append(list, it.ID)
		}
		raw, _ := json.Marshal(list)
		page, err := c.fetch("/projects", map[string]string{"ids": string(raw)})
		if err != nil {
			return nil, err
		}
		var part []struct {
			ModrinthUserProject
			Followers int64  `json:"followers"`
			Team      string `json:"team"`
		}
		if err := json.Unmarshal(page, &part); err != nil {
			return nil, err
		}
		for _, p := range part {
			if p.Follows == 0 {
				p.Follows = p.Followers
			}
			out = append(out, p.ModrinthUserProject)
		}
	}
	return out, nil
}

// ModrinthProjectDetail — повний опис проєкту для сторінки модпаку.
type ModrinthProjectDetail struct {
	ID                   string                 `json:"id"`
	Slug                 string                 `json:"slug"`
	Title                string                 `json:"title"`
	Description          string                 `json:"description"`
	Body                 string                 `json:"body"`
	IconURL              string                 `json:"icon_url"`
	ProjectType          string                 `json:"project_type"`
	Downloads            int64                  `json:"downloads"`
	Followers            int64                  `json:"followers"`
	Published            string                 `json:"published"`
	Updated              string                 `json:"updated"`
	Categories           []string               `json:"categories"`
	AdditionalCategories []string               `json:"additional_categories"`
	Gallery              []ModrinthGalleryImage `json:"gallery"`
	Organization         string                 `json:"organization"`
	ClientSide           string                 `json:"client_side"`
	ServerSide           string                 `json:"server_side"`
	IssuesURL            string                 `json:"issues_url"`
	SourceURL            string                 `json:"source_url"`
	DiscordURL           string                 `json:"discord_url"`
	WikiURL              string                 `json:"wiki_url"`
	License              ModrinthLicense        `json:"license"`
	GameVersions         []string               `json:"game_versions"`
	Loaders              []string               `json:"loaders"`
}

// ModrinthLicense — ліцензія проєкту (для секції «Деталі» на сторінці).
type ModrinthLicense struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type ModrinthCategory struct {
	Name        string `json:"name"`
	Icon        string `json:"icon"`
	ProjectType string `json:"project_type"`
	Header      string `json:"header"`
}

// GetCategories повертає теги-категорії для типу контенту (mod/modpack/ resourcepack/shader/datapack/plugin).
func (c *ModrinthClient) GetCategories(projectType string) ([]ModrinthCategory, error) {
	data, err := c.fetch("/tag/category", nil)
	if err != nil {
		return nil, err
	}
	var all []ModrinthCategory
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	want := projectType
	if want == "plugin" || want == "datapack" {
		want = "mod"
	}
	out := make([]ModrinthCategory, 0, len(all))
	for _, cat := range all {
		if cat.ProjectType == want {
			out = append(out, cat)
		}
	}
	return out, nil
}

// ModrinthGameVersion — одна версія гри з /tag/game_version.
type ModrinthGameVersion struct {
	Version     string `json:"version"`
	VersionType string `json:"version_type"`
	Date        string `json:"date"`
	Major       bool   `json:"major"`
}

// GetGameVersionTags повертає глобальний список версій гри.
func (c *ModrinthClient) GetGameVersionTags() ([]ModrinthGameVersion, error) {
	data, err := c.fetch("/tag/game_version", nil)
	if err != nil {
		return nil, err
	}
	var out []ModrinthGameVersion
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ModrinthLoaderTag — один лоадер з /tag/loader.
type ModrinthLoaderTag struct {
	Icon                  string   `json:"icon"`
	Name                  string   `json:"name"`
	SupportedProjectTypes []string `json:"supported_project_types"`
}

// GetLoaderTags повертає глобальний список лоадерів з /tag/loader.
func (c *ModrinthClient) GetLoaderTags() ([]ModrinthLoaderTag, error) {
	data, err := c.fetch("/tag/loader", nil)
	if err != nil {
		return nil, err
	}
	var out []ModrinthLoaderTag
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetProjectDetail повертає повний опис проєкту Modrinth (/project/{id}) з галереєю і описом-розміткою.
func (c *ModrinthClient) GetProjectDetail(projectID string) (*ModrinthProjectDetail, error) {
	if projectID == "" {
		return nil, fmt.Errorf("порожній projectID")
	}
	data, err := c.fetch("/project/"+url.PathEscape(projectID), nil)
	if err != nil {
		return nil, err
	}
	var d ModrinthProjectDetail
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		d.ID = projectID
	}
	return &d, nil
}

type ModrinthDisclosureSource struct {
	Label string `json:"label"`
	Link  string `json:"link,omitempty"`
	Note  string `json:"note,omitempty"`
}

type ModrinthProjectDisclosure struct {
	Type          string                     `json:"type"`
	Uses          []string                   `json:"uses,omitempty"`
	Note          string                     `json:"note,omitempty"`
	Consent       string                     `json:"consent,omitempty"`
	DataCollected []string                   `json:"data_collected,omitempty"`
	Features      []string                   `json:"features,omitempty"`
	Interactions  []string                   `json:"interactions,omitempty"`
	Sources       []ModrinthDisclosureSource `json:"sources,omitempty"`
}

func (c *ModrinthClient) GetProjectDisclosures(projectID string) ([]ModrinthProjectDisclosure, error) {
	data, err := c.fetchV3("/project/"+url.PathEscape(projectID)+"/disclosures", nil)
	if err != nil {
		return nil, err
	}
	var result struct {
		Disclosures []struct {
			ModrinthProjectDisclosure
			DeletedAt *string `json:"deleted_at"`
		} `json:"disclosures"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	out := make([]ModrinthProjectDisclosure, 0, len(result.Disclosures))
	for _, disclosure := range result.Disclosures {
		if disclosure.DeletedAt == nil && disclosure.Type != "" {
			out = append(out, disclosure.ModrinthProjectDisclosure)
		}
	}
	return out, nil
}

// GetVersionByHash шукає версію мода за SHA1 файлу (/version_file/{hash}).
func (c *ModrinthClient) GetVersionByHash(sha1hex string) (*mrVersion, error) {
	if sha1hex == "" {
		return nil, nil
	}
	data, err := c.fetch("/version_file/"+url.PathEscape(sha1hex)+"?algorithm=sha1", nil)
	if err != nil {
		if isStatus(err, http.StatusNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var v mrVersion
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// firstNonEmptyStr повертає перший непорожній рядок.
func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
