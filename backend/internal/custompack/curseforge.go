package custompack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"shaurma-launcher-backend/internal/netproxy"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
)

// curseForgeAPIKey вшивається на етапі збірки через -ldflags.
var curseForgeAPIKey string

var userCurseForgeAPIKey string

func init() {
	if curseForgeAPIKey == "" {
		curseForgeAPIKey = os.Getenv("CF_API_KEY")
	}
}

// effectiveAPIKey — ключ, який реально використовується.
func effectiveAPIKey() string {
	if userCurseForgeAPIKey != "" {
		return userCurseForgeAPIKey
	}
	return curseForgeAPIKey
}

// SetUserCurseForgeAPIKey оновлює власний ключ користувача з налаштувань.
func SetUserCurseForgeAPIKey(key string) {
	userCurseForgeAPIKey = strings.TrimSpace(key)
}

// curseForgeAPIBase — base URL CurseForge Core API.
var curseForgeAPIBase = cfDefaultAPIBase

const (
	cfDefaultAPIBase  = "https://api.curseforge.com/v1"
	cfMirrorBase      = "https://api.curse.tools/v1"
	CFUnreachableText = "CurseForge не відповідає. Так буває, коли провайдер ріже доступ: увімкніть або вимкніть VPN і повторіть. Моди з Modrinth при цьому встановлюються як зазвичай."
)

// Fallback на Modrinth для заблокованих модів.
var modrinthResolver func(ctx context.Context, sha1hex string) (*ModrinthMirror, error)

// ModrinthMirror — результат fallback-пошуку.
type ModrinthMirror struct {
	URL      string
	Filename string
}

// SetModrinthBlockedResolver реєструє fallback-резолвер.
func SetModrinthBlockedResolver(fn func(ctx context.Context, sha1hex string) (*ModrinthMirror, error)) {
	modrinthResolver = fn
}

// CurseForgeClient — тонкий клієнт над офіційним CurseForge API, потрібним лише для одного виклику.
type CurseForgeClient struct {
	client *http.Client
}

// CurseForge Core API має жорсткий ліміт безкоштовного тарифу: 50 запитів на 10 секунд на API-ключ.
const cfRatePerSec = 4

type cfRateLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	last     time.Time
}

func newCFRateLimiter(perSec int) *cfRateLimiter {
	return &cfRateLimiter{interval: time.Second / time.Duration(perSec)}
}

// wait блокує до звільнення слота запиту.
func (l *cfRateLimiter) wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		next := l.last.Add(l.interval)
		now := time.Now()
		if !now.Before(next) {
			l.last = now
			l.mu.Unlock()
			return nil
		}
		wait := next.Sub(now)
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

var cfRateLimiterInst = newCFRateLimiter(cfRatePerSec)

var curseForgeAPIHeaderTimeout = 15 * time.Second

func NewCurseForgeClient() *CurseForgeClient {
	return &CurseForgeClient{client: &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy: netproxy.Func,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: curseForgeAPIHeaderTimeout,
			IdleConnTimeout:       90 * time.Second,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   32,
		},
	}}
}

// HasAPIKey — чи вшито ключ у цю збірку лаунчера.
func (c *CurseForgeClient) HasAPIKey() bool { return effectiveAPIKey() != "" }

// HasCurseForgeAPIKey / CurseForgeAPIKeyValue.
func HasCurseForgeAPIKey() bool { return effectiveAPIKey() != "" }

// CurseForgeAvailable — CurseForge доступний завжди.
func CurseForgeAvailable() bool     { return true }
func CurseForgeAPIKeyValue() string { return curseForgeAPIKey }

func IsCurseForgeCDNURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "forgecdn.net" || strings.HasSuffix(host, ".forgecdn.net")
}

type cfFileResponse struct {
	Data struct {
		ID           int      `json:"id"`
		FileName     string   `json:"fileName"`
		DownloadURL  string   `json:"downloadUrl"`
		FileLength   int64    `json:"fileLength"`
		GameVersions []string `json:"gameVersions"`
		Hashes       []struct {
			Value string `json:"value"`
			Algo  int    `json:"algo"`
		} `json:"hashes"`
	} `json:"data"`
}

// CFFileInfo — розв'язана інформація про файл мода з CurseForge.
type CFFileInfo struct {
	FileName     string
	DownloadURL  string
	FileLength   int64
	SHA1         string
	GameVersions []string
	ModLoaders   []string
	Blocked      bool
}

// cfClassIDs — відповідність типів проєктів лаунчера classId CurseForge; за замовчуванням — моди.
var cfClassIDs = map[string]int{"plugin": 5, "modpack": 4471, "resourcepack": 12, "shader": 6552, "datapack": 6945, "mod": 6}

// ClassIDFor повертає classId CurseForge для типу проєкту.
func ClassIDFor(projectType string) int {
	if id, ok := cfClassIDs[strings.ToLower(projectType)]; ok {
		return id
	}
	return cfClassIDs["mod"]
}

// ProjectTypeForClass повертає тип проєкту для classId CurseForge.
func ProjectTypeForClass(classID int) string {
	for t, id := range cfClassIDs {
		if id == classID {
			return t
		}
	}
	return "mod"
}

// CFSortField — поле сортування /mods/search (ті самі значення, що в офіційному клієнті CurseForge).
func cfSearchSortField(query, sort string) int {
	if strings.TrimSpace(query) != "" && (sort == "" || sort == "featured" || sort == "relevance") {
		return 1
	}
	return cfSortField(sort)
}

func cfSortField(sort string) int {
	switch sort {
	case "downloads":
		return 6
	case "updated":
		return 3
	case "newest":
		return 11
	default:
		return 2
	}
}

// CFProjectSummary — компактний опис проєкту для пошуку.
type CFProjectSummary struct {
	ID      int    `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Logo    struct {
		URL          string `json:"url"`
		ThumbnailURL string `json:"thumbnailUrl"`
	} `json:"logo"`
	LogoURL       string   `json:"-"`
	DownloadCount int64    `json:"downloadCount"`
	DateModified  string   `json:"dateModified"`
	DateCreated   string   `json:"dateCreated"`
	GameVersions  []string `json:"gameVersions"`
	ClassID       int      `json:"classId"`
	Authors       []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"authors"`
	Categories []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"categories"`
	Links struct {
		WebsiteURL string `json:"websiteUrl"`
	} `json:"links"`
	Screenshots []struct {
		URL          string `json:"url"`
		ThumbnailURL string `json:"thumbnailUrl"`
	} `json:"screenshots"`
}

func (h CFProjectSummary) logoURL() string {
	if h.Logo.ThumbnailURL != "" {
		return h.Logo.ThumbnailURL
	}
	if h.Logo.URL != "" {
		return h.Logo.URL
	}
	return h.LogoURL
}

// SearchProjects шукає контент будь-якого типу на CurseForge за назвою.
func (c *CurseForgeClient) SearchProjects(query, projectType, gameVersion, loader string, sort string, limit int, categoryIDs []int) ([]CFProjectSummary, error) {
	hits, _, err := c.SearchProjectsPage(query, projectType, gameVersion, loader, sort, limit, 0, categoryIDs)
	return hits, err
}

const cfSearchMaxIndex = 10000

// SearchProjectsPage — те саме, що SearchProjects, але для конкретної сторінки видачі.
func (c *CurseForgeClient) SearchProjectsPage(query, projectType, gameVersion, loader string, sort string, limit, offset int, categoryIDs []int) ([]CFProjectSummary, int, error) {
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if offset+limit > cfSearchMaxIndex {
		return []CFProjectSummary{}, cfSearchMaxIndex, nil
	}
	u := fmt.Sprintf("%s/mods/search?searchFilter=%s&gameId=432&classId=%d&sortField=%d&sortOrder=desc&pageSize=%d&index=%d",
		curseForgeAPIBase, url.QueryEscape(query), ClassIDFor(projectType), cfSearchSortField(query, sort), limit, offset)
	if versions := strings.FieldsFunc(gameVersion, func(r rune) bool { return r == ',' }); len(versions) > 1 {
		encoded, _ := json.Marshal(versions)
		u += "&gameVersions=" + url.QueryEscape(string(encoded))
	} else if len(versions) == 1 {
		u += "&gameVersion=" + url.QueryEscape(versions[0])
	}
	if strings.EqualFold(projectType, "mod") || strings.EqualFold(projectType, "modpack") {
		var loaderNames []string
		for _, name := range strings.Split(loader, ",") {
			switch cfLoaderTypeID(name) {
			case 1:
				loaderNames = append(loaderNames, "Forge")
			case 4:
				loaderNames = append(loaderNames, "Fabric")
			case 5:
				loaderNames = append(loaderNames, "Quilt")
			case 6:
				loaderNames = append(loaderNames, "NeoForge")
			}
		}
		if len(loaderNames) > 1 {
			u += "&modLoaderTypes=" + url.QueryEscape("["+strings.Join(loaderNames, ",")+"]")
		} else if len(loaderNames) == 1 {
			u += fmt.Sprintf("&modLoaderType=%d", cfLoaderTypeID(loaderNames[0]))
		}
	}
	if len(categoryIDs) == 1 {
		u += fmt.Sprintf("&categoryId=%d", categoryIDs[0])
	} else if len(categoryIDs) > 1 {
		parts := make([]string, len(categoryIDs))
		for i, id := range categoryIDs {
			parts[i] = strconv.Itoa(id)
		}
		u += "&categoryIds=" + url.QueryEscape("["+strings.Join(parts, ",")+"]")
	}
	body, err := cfSearchCacheGet(u, func() ([]byte, error) {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.doRequest(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == 403 || resp.StatusCode == 401 {
			return nil, keyRejected(resp.StatusCode)
		}
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("CurseForge API: HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	})
	if err != nil {
		return nil, 0, err
	}
	var parsed struct {
		Data       []CFProjectSummary `json:"data"`
		Pagination struct {
			TotalCount int `json:"totalCount"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}
	total := parsed.Pagination.TotalCount
	if total > cfSearchMaxIndex {
		total = cfSearchMaxIndex
	}
	wantClass := ClassIDFor(projectType)
	filtered := parsed.Data[:0]
	for _, h := range parsed.Data {
		if h.ClassID != 0 && h.ClassID != wantClass {
			continue
		}
		filtered = append(filtered, h)
	}
	return filtered, total, nil
}

// CFProjectDetail — повний опис проєкту CurseForge (сторінка модпаку).
type CFProjectDetail struct {
	ID            int    `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Summary       string `json:"summary"`
	Description   string `json:"description"`
	DownloadCount int64  `json:"downloadCount"`
	DateCreated   string `json:"dateCreated"`
	DateModified  string `json:"dateModified"`
	Links         struct {
		WebsiteURL string `json:"websiteUrl"`
		IssuesURL  string `json:"issuesUrl"`
		SourceURL  string `json:"sourceUrl"`
		WikiURL    string `json:"wikiUrl"`
		DiscordURL string `json:"discordUrl"`
	} `json:"links"`
	Logo struct {
		URL string `json:"url"`
	} `json:"logo"`
	Screenshots []struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"screenshots"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
	GameVersions []string `json:"gameVersions"`
	ModLoaders   []string `json:"-"`
	ClassID      int      `json:"classId"`
	Authors      []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"authors"`
}

// GetProjectDetail повертає повний опис проєкту CurseForge (/mods/{id}) з описом, скріншотами та посиланнями.
func (c *CurseForgeClient) GetProjectDetail(projectID int) (*CFProjectDetail, error) {
	url := fmt.Sprintf("%s/mods/%d", curseForgeAPIBase, projectID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d (project %d)", resp.StatusCode, projectID)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data CFProjectDetail `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	d := &parsed.Data
	d.ModLoaders = cfLoaderNamesFrom(d.GameVersions)
	if desc, derr := c.getProjectDescription(projectID); derr == nil && strings.TrimSpace(desc) != "" {
		d.Description = desc
	}
	return d, nil
}

// getProjectDescription отримує повний HTML-опис проєкту з окремого ендпоінта /mods/{id}/description.
func (c *CurseForgeClient) getProjectDescription(projectID int) (string, error) {
	return c.getCatalogText(fmt.Sprintf("/mods/%d/description", projectID))
}

func (c *CurseForgeClient) GetFileChangelog(projectID, fileID int) (string, error) {
	return c.getCatalogText(fmt.Sprintf("/mods/%d/files/%d/changelog", projectID, fileID))
}

func (c *CurseForgeClient) getCatalogText(path string) (string, error) {
	body, err := c.getCatalogJSON(path)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	return parsed.Data, nil
}

func (c *CurseForgeClient) getCatalogJSON(path string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, curseForgeAPIBase+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("CurseForge API: HTTP %d (%s)", resp.StatusCode, path)
	}
	return io.ReadAll(resp.Body)
}

// CFToBrowserEntry конвертує CFProjectSummary у model.BrowserEntry.
func CFToBrowserEntry(h CFProjectSummary, projectType string) model.BrowserEntry {
	entry := model.BrowserEntry{
		ID:           h.Slug,
		ProjectID:    fmt.Sprintf("%d", h.ID),
		Name:         h.Name,
		Type:         projectType,
		Description:  h.Summary,
		Downloads:    h.DownloadCount,
		IconURL:      h.logoURL(),
		Source:       "curseforge",
		DateCreated:  h.DateCreated,
		DateModified: h.DateModified,
	}
	if len(h.GameVersions) > 0 {
		entry.MCVersion = h.GameVersions[0]
	}
	for _, c := range h.Categories {
		entry.Categories = append(entry.Categories, c.Name)
	}
	if len(h.Screenshots) > 0 {
		entry.BannerURL = h.Screenshots[0].URL
		if h.Screenshots[0].ThumbnailURL != "" {
			entry.BannerURL = h.Screenshots[0].ThumbnailURL
		}
	}
	return entry
}

// CFCategory — один тег-категорія CurseForge.
type CFCategory struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	IconURL  string `json:"iconUrl"`
	ClassID  int    `json:"classId"`
	ParentID int    `json:"parentCategoryId"`
	IsClass  bool   `json:"isClass"`
}

// GetCategories повертає категорії-теги CurseForge для гри Minecraft (gameId=432).
func (c *CurseForgeClient) GetCategories() ([]CFCategory, error) {
	u := curseForgeAPIBase + "/categories?gameId=432"
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d (categories)", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var all []CFCategory
	if err := json.Unmarshal(body, &all); err != nil {
		return nil, err
	}
	out := make([]CFCategory, 0, len(all))
	for _, c := range all {
		if !c.IsClass && c.ParentID > 0 {
			out = append(out, c)
		}
	}
	return out, nil
}

// SearchProjectsByAuthor шукає проєкти конкретного автора за authorId (/mods/search?authorId=...).
func (c *CurseForgeClient) SearchProjectsByAuthor(authorID int, sort string, limit int) ([]CFProjectSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	u := fmt.Sprintf("%s/mods/search?gameId=432&authorId=%d&sortField=%d&sortOrder=desc&pageSize=%d",
		curseForgeAPIBase, authorID, cfSortField(sort), limit)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 401 {
		return nil, keyRejected(resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []CFProjectSummary `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return parsed.Data, nil
}

// CFSearchHit — знайдений мод.
type CFSearchHit struct {
	ID      int    `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Logo    struct {
		URL string `json:"url"`
	} `json:"logo"`
	LogoURL string `json:"-"`
	Links   struct {
		WebsiteURL string `json:"websiteUrl"`
	} `json:"links"`
}

// CFFileHit — файл (версія) мода CurseForge.
type CFFileHit struct {
	ID           int                `json:"id"`
	ModID        int                `json:"modId"`
	DisplayName  string             `json:"displayName"`
	FileName     string             `json:"fileName"`
	FileLength   int64              `json:"fileLength"`
	Downloads    int64              `json:"downloadCount"`
	DownloadURL  string             `json:"downloadUrl"`
	FileDate     string             `json:"fileDate"`
	GameVersions []string           `json:"gameVersions"`
	ModLoaders   []string           `json:"modLoaders"`
	Dependencies []CFFileDependency `json:"dependencies"`
	ReleaseType  int                `json:"releaseType"`
	Hashes       []struct {
		Value string `json:"value"`
		Algo  int    `json:"algo"`
	} `json:"hashes"`
}

type CFFileDependency struct {
	ModID        int `json:"modId"`
	RelationType int `json:"relationType"`
}

func (c *CurseForgeClient) GetCatalogFile(projectID, fileID int) (*CFFileHit, error) {
	body, err := c.getCatalogJSON(fmt.Sprintf("/mods/%d/files/%d", projectID, fileID))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data CFFileHit `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	f := &parsed.Data
	if f.ID != fileID || (f.ModID != 0 && f.ModID != projectID) {
		return nil, fmt.Errorf("CurseForge file %d does not belong to project %d", fileID, projectID)
	}
	f.ModLoaders = cfLoaderNamesFrom(f.GameVersions)
	return f, nil
}

func (c *CurseForgeClient) ResolveCatalogSlug(projectType, slug string) (int, error) {
	path := fmt.Sprintf("/mods/search?gameId=432&classId=%d&slug=%s", ClassIDFor(projectType), url.QueryEscape(slug))
	body, err := c.getCatalogJSON(path)
	if err != nil {
		return 0, err
	}
	var parsed struct {
		Data []CFProjectSummary `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, err
	}
	for _, p := range parsed.Data {
		if p.ID > 0 && strings.EqualFold(p.Slug, slug) && p.ClassID == ClassIDFor(projectType) {
			return p.ID, nil
		}
	}
	return 0, fmt.Errorf("CurseForge project %q not found", slug)
}

func CFReleaseTypeName(releaseType int) string {
	switch releaseType {
	case 1:
		return "release"
	case 2:
		return "beta"
	case 3:
		return "alpha"
	default:
		return ""
	}
}

// CFLatestFile — «найкращий» файл з відсортованого GetModFiles списку (новіші-перші) за каналом релізу.
func CFLatestFile(files []CFFileHit, allowBeta, allowAlpha bool) *CFFileHit {
	allowed := func(rt int) bool {
		switch rt {
		case 1, 0:
			return true
		case 2:
			return allowBeta || allowAlpha
		case 3:
			return allowAlpha
		default:
			return true
		}
	}
	for i := range files {
		if allowed(files[i].ReleaseType) {
			return &files[i]
		}
	}
	return nil
}

func (h *CFFileHit) SHA1() string {
	for _, x := range h.Hashes {
		if x.Algo == 1 {
			return x.Value
		}
	}
	return ""
}

// cfLoaderTypeID — числовий код лоадера для параметра modLoaderType CurseForge API.
func cfLoaderTypeID(loader string) int {
	switch strings.ToLower(strings.TrimSpace(loader)) {
	case "forge":
		return 1
	case "fabric":
		return 4
	case "quilt":
		return 5
	case "neoforge":
		return 6
	default:
		return 0
	}
}

// doRequest виконує запит до CurseForge API з ретраєм на 429 (rate limit).
func (c *CurseForgeClient) doRequest(req *http.Request) (*http.Response, error) {
	return c.doRequestCtx(context.Background(), req)
}

// doRequestCtx — той самий doRequest, але з контекстом.
func (c *CurseForgeClient) doRequestCtx(ctx context.Context, req *http.Request) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reqURL := req.URL.String()
	canMirror := (req.Method == http.MethodGet || (req.Method == http.MethodPost && req.GetBody != nil)) &&
		curseForgeAPIBase == cfDefaultAPIBase &&
		strings.HasPrefix(reqURL, cfDefaultAPIBase)
	if !canMirror {
		return c.doRequestDirect(ctx, req, true)
	}
	if effectiveAPIKey() != "" {
		resp, err := c.doRequestDirect(ctx, req, true)
		if err == nil && resp.StatusCode != 401 && resp.StatusCode != 403 && resp.StatusCode < 500 {
			return resp, nil
		}
		if ctx.Err() != nil {
			if resp != nil {
				resp.Body.Close()
			}
			return nil, ctx.Err()
		}
		if resp != nil {
			resp.Body.Close()
		}
	}
	var mbody io.Reader
	if req.Method == http.MethodPost && req.GetBody != nil {
		if rc, gerr := req.GetBody(); gerr == nil {
			mbody = rc
		}
	}
	mreq, err := http.NewRequest(req.Method, cfMirrorBase+strings.TrimPrefix(reqURL, cfDefaultAPIBase), mbody)
	if err != nil {
		return nil, err
	}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		mreq.Header.Set("Content-Type", ct)
	}
	resp, err := c.doRequestDirect(ctx, mreq, false)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s", CFUnreachableText)
	}
	return resp, nil
}

// doRequestDirect — один запит із rate limiter-ом і ретраями на 429.
func (c *CurseForgeClient) doRequestDirect(ctx context.Context, req *http.Request, withKey bool) (*http.Response, error) {
	if withKey && effectiveAPIKey() != "" {
		req.Header.Set("x-api-key", effectiveAPIKey())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "shaurma-team/shaurma-launcher/2.0 (+https://github.com/B23101/Shaurma-Launcher)")
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	for attempt := 0; attempt < 5; attempt++ {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := cfRateLimiterInst.wait(ctx); err != nil {
			return nil, err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			sleep := time.Duration(attempt+1) * 700 * time.Millisecond
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, perr := strconv.Atoi(ra); perr == nil && secs > 0 {
					if s := time.Duration(secs) * time.Second; s < 10*time.Second {
						sleep = s
					}
				}
			}
			resp.Body.Close()
			if ctx != nil {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(sleep):
				}
			} else {
				time.Sleep(sleep)
			}
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("CurseForge API: rate limit")
}

// SearchMods шукає моди на CurseForge за назвою (+ версія гри + лоадер).
func (c *CurseForgeClient) SearchMods(query, gameVersion, loader string) ([]CFSearchHit, error) {
	u := fmt.Sprintf("%s/mods/search?searchFilter=%s&gameId=432&classId=6&sortField=1&sortOrder=desc&pageSize=20",
		curseForgeAPIBase, url.QueryEscape(query))
	if gameVersion != "" {
		u += "&gameVersion=" + url.QueryEscape(gameVersion)
	}
	if loader != "" {
		u += fmt.Sprintf("&modLoaderType=%d", cfLoaderTypeID(loader))
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 401 {
		return nil, keyRejected(resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []CFSearchHit `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return parsed.Data, nil
}

// GetModFiles повертає файли (версії) мода проєкту, опційно відфільтровані за версією гри та лоадером.
func (c *CurseForgeClient) GetModFiles(projectID int, gameVersion, loader string) ([]CFFileHit, error) {
	files, err := c.getModFilesPages(projectID, gameVersion, loader, true)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 && loader != "" {
		files, err = c.getModFilesPages(projectID, gameVersion, loader, false)
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func (c *CurseForgeClient) getModFilesPages(projectID int, gameVersion, loader string, sendLoaderParam bool) ([]CFFileHit, error) {
	const pageSize = 50
	const maxPages = 10
	const parallel = 4

	fetchPage := func(page int) ([]CFFileHit, int, error) {
		u := fmt.Sprintf("%s/mods/%d/files?pageSize=%d&index=%d", curseForgeAPIBase, projectID, pageSize, page*pageSize)
		if gameVersion != "" {
			u += "&gameVersion=" + url.QueryEscape(gameVersion)
		}
		if loader != "" && sendLoaderParam && cfLoaderTypeID(loader) > 0 {
			u += fmt.Sprintf("&modLoaderType=%d", cfLoaderTypeID(loader))
		}
		body, err := cfSearchCacheGet(u, func() ([]byte, error) {
			req, err := http.NewRequest(http.MethodGet, u, nil)
			if err != nil {
				return nil, err
			}
			resp, err := c.doRequest(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode == 403 || resp.StatusCode == 401 {
				return nil, keyRejected(resp.StatusCode)
			}
			if resp.StatusCode != 200 {
				return nil, fmt.Errorf("CurseForge API: HTTP %d (project %d)", resp.StatusCode, projectID)
			}
			return io.ReadAll(resp.Body)
		})
		if err != nil {
			return nil, 0, err
		}
		var parsed struct {
			Data       []CFFileHit `json:"data"`
			Pagination struct {
				TotalCount int `json:"totalCount"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, 0, err
		}
		return parsed.Data, parsed.Pagination.TotalCount, nil
	}

	// The first page tells how many files there are; the rest are fetched in parallel instead of one after another
	// (popular mods have hundreds of files, and the project page waits for this list).
	first, total, err := fetchPage(0)
	if err != nil {
		return nil, err
	}
	pages := [][]CFFileHit{first}
	if len(first) >= pageSize && total > pageSize {
		count := (total + pageSize - 1) / pageSize
		if count > maxPages {
			count = maxPages
		}
		rest := make([][]CFFileHit, count-1)
		errs := make([]error, count-1)
		sem := make(chan struct{}, parallel)
		var wg sync.WaitGroup
		for page := 1; page < count; page++ {
			wg.Add(1)
			sem <- struct{}{}
			go func(page int) {
				defer wg.Done()
				defer func() { <-sem }()
				rest[page-1], _, errs[page-1] = fetchPage(page)
			}(page)
		}
		wg.Wait()
		for i, data := range rest {
			if errs[i] != nil {
				// Keep what loaded before the failed page, as the sequential loop did; a failed first page is an error.
				break
			}
			pages = append(pages, data)
			if len(data) < pageSize {
				break
			}
		}
	}

	var out []CFFileHit
	for _, data := range pages {
		for _, f := range data {
			if gameVersion != "" && !slices.Contains(f.GameVersions, gameVersion) {
				continue
			}
			if loader != "" {
				if tags := cfLoaderNamesFrom(f.GameVersions); len(tags) > 0 && !containsLoader(f.GameVersions, loader) {
					continue
				}
			}
			f.ModLoaders = cfLoaderNamesFrom(f.GameVersions)
			if f.DownloadURL == "" {
				f.DownloadURL = cfCDNURL(f.ID, f.FileName)
			}
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return cfParseFileDate(out[i].FileDate).After(cfParseFileDate(out[j].FileDate))
	})
	return out, nil
}

func (c *CurseForgeClient) GetProjectsByIDs(ids []int) (map[int]CFProjectSummary, error) {
	out := map[int]CFProjectSummary{}
	for start := 0; start < len(ids); start += 100 {
		end := start + 100
		if end > len(ids) {
			end = len(ids)
		}
		body, _ := json.Marshal(map[string]any{"modIds": ids[start:end]})
		req, err := http.NewRequest(http.MethodPost, curseForgeAPIBase+"/mods", bytes.NewReader(body))
		if err != nil {
			return out, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.doRequest(req)
		if err != nil {
			return out, err
		}
		raw, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if rerr != nil || resp.StatusCode != 200 {
			continue
		}
		var parsed struct {
			Data []CFProjectSummary `json:"data"`
		}
		if json.Unmarshal(raw, &parsed) == nil {
			for _, p := range parsed.Data {
				out[p.ID] = p
			}
		}
	}
	return out, nil
}

// CFLogoURL — мініатюра лого проєкту (публічний доступ до logoURL()).
func (h CFProjectSummary) CFLogoURL() string { return h.logoURL() }

// cfParseFileDate — time.Time з FileDate CurseForge.
func cfParseFileDate(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// cfCDNURL — пряме посилання CurseForge CDN за fileId і назвою файлу.
func cfCDNURL(fileID int, fileName string) string {
	if fileID <= 0 || fileName == "" {
		return ""
	}
	return fmt.Sprintf("https://edge.forgecdn.net/files/%d/%d/%s",
		fileID/1000, fileID%1000, url.PathEscape(fileName))
}

// isForgeCDNURL — лише https і лише *.forgecdn.net.
func isForgeCDNURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".forgecdn.net")
}

// CurseForgeFileURLs — упорядкований список адрес файлу (порт cf_file_urls з Millida).
func CurseForgeFileURLs(downloadURL string, fileID int, fileName string) []string {
	var out []string
	if downloadURL != "" && isForgeCDNURL(downloadURL) {
		out = append(out, downloadURL)
	}
	if fileID > 0 && fileName != "" {
		enc := url.PathEscape(fileName)
		for _, host := range []string{"https://edge.forgecdn.net", "https://mediafilez.forgecdn.net"} {
			u := fmt.Sprintf("%s/files/%d/%d/%s", host, fileID/1000, fileID%1000, enc)
			dup := false
			for _, e := range out {
				if e == u {
					dup = true
				}
			}
			if !dup {
				out = append(out, u)
			}
		}
	}
	return out
}

// ResolveFileDownloadURL повертає посилання на завантаження файлу CurseForge.
func (c *CurseForgeClient) ResolveFileDownloadURL(projectID, fileID int, fileName string) string {
	if u, err := c.resolveDownloadURL(projectID, fileID); err == nil && u != "" {
		return u
	}
	return cfCDNURL(fileID, fileName)
}

func (c *CurseForgeClient) resolveDownloadURL(projectID, fileID int) (string, error) {
	return c.resolveDownloadURLCtx(context.Background(), projectID, fileID)
}

// resolveDownloadURLCtx — версія resolveDownloadURL з контекстом (скасування імпорту обриває запит, що висить).
func (c *CurseForgeClient) resolveDownloadURLCtx(ctx context.Context, projectID, fileID int) (string, error) {
	url := fmt.Sprintf("%s/mods/%d/files/%d/download-url", curseForgeAPIBase, projectID, fileID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.doRequestCtx(ctx, req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("CurseForge API: HTTP %d (download-url, project %d, file %d)", resp.StatusCode, projectID, fileID)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if parsed.Data == "" {
		return "", fmt.Errorf("порожнє посилання на завантаження")
	}
	return parsed.Data, nil
}

// CFFingerprintMatch — файл мода, знайдений на CurseForge за fingerprint.
type CFFingerprintMatch struct {
	Fingerprint string
	ProjectID   int
	FileID      int
	FileName    string
}

// ResolveFingerprints відправляє список fingerprint-ів на POST /v1/fingerprints і повертає мапу fingerprint → знайдений файл.
func (c *CurseForgeClient) ResolveFingerprints(fingerprints []string) (map[string]CFFingerprintMatch, error) {
	if len(fingerprints) == 0 {
		return map[string]CFFingerprintMatch{}, nil
	}

	nums := make([]uint64, 0, len(fingerprints))
	for _, f := range fingerprints {
		if n, err := strconv.ParseUint(f, 10, 64); err == nil {
			nums = append(nums, n)
		}
	}
	if len(nums) == 0 {
		return map[string]CFFingerprintMatch{}, nil
	}

	body, err := json.Marshal(map[string]any{"fingerprints": nums})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, curseForgeAPIBase+"/fingerprints", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 401 {
		return nil, keyRejected(resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d (fingerprints)", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data struct {
			ExactMatches []struct {
				File struct {
					ID          int    `json:"id"`
					ModID       int    `json:"modId"`
					FileName    string `json:"displayName"`
					Fingerprint uint64 `json:"fileFingerprint"`
				} `json:"file"`
			} `json:"exactMatches"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	out := make(map[string]CFFingerprintMatch, len(parsed.Data.ExactMatches))
	for _, m := range parsed.Data.ExactMatches {
		if m.File.ID == 0 || m.File.ModID == 0 {
			continue
		}
		key := strconv.FormatUint(m.File.Fingerprint, 10)
		out[key] = CFFingerprintMatch{
			Fingerprint: key,
			ProjectID:   m.File.ModID,
			FileID:      m.File.ID,
			FileName:    m.File.FileName,
		}
	}
	return out, nil
}

func cfLoaderNamesFrom(gameVersions []string) []string {
	var out []string
	for _, v := range gameVersions {
		lv := strings.ToLower(strings.TrimSpace(v))
		// Lowercase ids, as Modrinth and pack configs use ("forge", not "Forge"): the UI matches them exactly.
		if lv == "forge" || lv == "fabric" || lv == "quilt" || lv == "neoforge" || lv == "cauldron" || lv == "liteloader" {
			out = append(out, lv)
		}
	}
	return out
}

// CFVersionsOnly — публічний хелпер (пакет custompack) для решти бекенду.
func CFVersionsOnly(gameVersions []string) []string {
	out := make([]string, 0, len(gameVersions))
	for _, v := range gameVersions {
		if !cfKnownLoaderNames[strings.ToLower(strings.TrimSpace(v))] {
			out = append(out, v)
		}
	}
	return out
}

// CFLoaderNamesFrom — публічний хелпер (пакет custompack) для решти бекенду.
func CFLoaderNamesFrom(gameVersions []string) []string {
	return cfLoaderNamesFrom(gameVersions)
}

var cfKnownLoaderNames = map[string]bool{
	"forge":      true,
	"fabric":     true,
	"quilt":      true,
	"neoforge":   true,
	"cauldron":   true,
	"liteloader": true,
	"client":     true,
	"server":     true,
}

// containsLoader — чи є серед рядків gameVersions назва потрібного лоадера.
func containsLoader(gameVersions []string, loader string) bool {
	l := strings.ToLower(strings.TrimSpace(loader))
	if l == "" {
		return true
	}
	for _, x := range gameVersions {
		if strings.ToLower(strings.TrimSpace(x)) == l {
			return true
		}
	}
	return false
}

// cfExtractMCVersion — версія Minecraft із масиву gameVersions, що змішує в собі і версії гри, і назву лоадера.
func cfExtractMCVersion(gameVersions []string) string {
	for _, v := range gameVersions {
		if !cfKnownLoaderNames[strings.ToLower(strings.TrimSpace(v))] {
			return v
		}
	}
	return ""
}

// cfExtractLoaderName — назва лоадера.
func cfExtractLoaderName(gameVersions []string) string {
	for _, v := range gameVersions {
		lv := strings.ToLower(strings.TrimSpace(v))
		if lv == "forge" || lv == "fabric" || lv == "quilt" || lv == "neoforge" || lv == "cauldron" || lv == "liteloader" {
			return v
		}
	}
	return ""
}

// GetProjectWebsiteURL повертає websiteUrl проєкту.
func (c *CurseForgeClient) GetProjectWebsiteURL(ctx context.Context, projectID int) string {
	u := fmt.Sprintf("%s/mods/%d", curseForgeAPIBase, projectID)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return ""
	}
	resp, err := c.doRequestCtx(ctx, req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ""
	}
	var parsed struct {
		Data struct {
			Links struct {
				WebsiteURL string `json:"websiteUrl"`
			} `json:"links"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}
	return strings.TrimRight(parsed.Data.Links.WebsiteURL, "/")
}

// GetModFile повертає інформацію про конкретний файл мода за (projectID, fileID).
func (c *CurseForgeClient) GetModFile(projectID, fileID int) (*CFFileInfo, error) {
	return c.GetModFileCtx(context.Background(), projectID, fileID)
}

// GetModFileCtx — версія GetModFile з контекстом.
func (c *CurseForgeClient) GetModFileCtx(ctx context.Context, projectID, fileID int) (*CFFileInfo, error) {
	url := fmt.Sprintf("%s/mods/%d/files/%d", curseForgeAPIBase, projectID, fileID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequestCtx(ctx, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 401 {
		return nil, keyRejected(resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CurseForge API: HTTP %d (project %d, file %d)", resp.StatusCode, projectID, fileID)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var parsed cfFileResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	downloadURL := parsed.Data.DownloadURL
	info := &CFFileInfo{
		FileName:     parsed.Data.FileName,
		DownloadURL:  downloadURL,
		FileLength:   parsed.Data.FileLength,
		GameVersions: parsed.Data.GameVersions,
		ModLoaders:   cfLoaderNamesFrom(parsed.Data.GameVersions),
	}
	for _, h := range parsed.Data.Hashes {
		if h.Algo == 1 {
			info.SHA1 = h.Value
		}
	}
	if downloadURL == "" {
		if resolved, err := c.resolveDownloadURLCtx(ctx, projectID, fileID); err == nil && resolved != "" {
			info.DownloadURL = resolved
		} else {
			info.Blocked = true
		}
	}
	return info, nil
}

// Strip the API key on cross-origin redirects; custom headers are otherwise forwarded by Go.
func protectDownloadRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return fmt.Errorf("too many download redirects")
	}
	if len(via) > 0 {
		first := via[0].URL
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("insecure download redirect")
		}
		if !strings.EqualFold(first.Host, req.URL.Host) || first.Scheme != req.URL.Scheme {
			req.Header.Del("x-api-key")
		}
	}
	return nil
}

// ErrCurseForgeKey — ключ CurseForge API відсутній або відхилений: повторювати запит немає сенсу.
var ErrCurseForgeKey = errors.New("curseforge: api key")

// keyError — помилка ключа CurseForge з текстом для користувача.
type keyError struct{ msg string }

func (e keyError) Error() string        { return e.msg }
func (e keyError) Is(target error) bool { return target == ErrCurseForgeKey }

// KeyError створює помилку ключа CurseForge з текстом для користувача.
func KeyError(msg string) error { return keyError{msg} }

func keyRejected(status int) error {
	return keyError{fmt.Sprintf("CurseForge API відхилив запит (%d) — перевірте API-ключ", status)}
}

// ErrNoCurseForgeKey — у цій збірці лаунчера немає ключа CurseForge API.
var ErrNoCurseForgeKey = KeyError("CurseForge API-ключ не налаштовано у цій збірці лаунчера")
