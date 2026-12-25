package main

import (
	"fmt"
	"runtime/debug"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/browsersearch"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/neterr"
	"strings"
	"sync"
)

// BrowserSearchResult — результат пошуку, згрупований по джерелах.
type BrowserSearchResult struct {
	Modrinth         []model.BrowserEntry `json:"modrinth"`
	CurseForge       []model.BrowserEntry `json:"curseforge"`
	CFDisabled       bool                 `json:"cfDisabled"`
	CFError          string               `json:"cfError,omitempty"`
	ModrinthError    string               `json:"modrinthError,omitempty"`
	TotalHits        int                  `json:"totalHits"`
	HasMore          bool                 `json:"hasMore"`
	CFTotalHits      int                  `json:"cfTotalHits"`
	CFHasMore        bool                 `json:"cfHasMore"`
	SmartSearchTerms []string             `json:"smartSearchTerms,omitempty"`
}

// cfClient повертає CurseForge-клієнт (клієнт без стану, лише HTTP).
func (a *App) cfClient() *custompack.CurseForgeClient {
	return custompack.NewCurseForgeClient()
}

// BrowserSearch шукає контент на Modrinth.
func (a *App) BrowserSearch(query, projectType, source, mcVersion, loader, categories, sort string, client, server, openSource bool, limit, offset int) (res BrowserSearchResult) {
	defer func() {
		if r := recover(); r != nil {
			res.CFError = fmt.Sprintf("BrowserSearch panic: %v\n%s", r, debug.Stack())
		}
	}()
	res.Modrinth = []model.BrowserEntry{}
	res.CurseForge = []model.BrowserEntry{}

	var wg sync.WaitGroup
	if source == "" || source == "all" || source == "modrinth" {
		wg.Add(1)
		go func() {
			defer crashguard.Recover("BrowserSearch")
			defer wg.Done()
			mr := a.BrowserSearchModrinth(query, projectType, mcVersion, loader, categories, sort, client, server, openSource, limit, offset, "")
			res.Modrinth = mr.Modrinth
			res.ModrinthError = mr.ModrinthError
			res.TotalHits = mr.TotalHits
			res.HasMore = mr.HasMore
		}()
	}
	if source == "" || source == "all" || source == "curseforge" {
		wg.Add(1)
		go func() {
			defer crashguard.Recover("BrowserSearch")
			defer wg.Done()
			cf := a.BrowserSearchCurseForge(query, projectType, mcVersion, loader, categories, sort, limit, offset, "")
			res.CurseForge = cf.CurseForge
			res.CFDisabled = cf.CFDisabled
			res.CFError = cf.CFError
		}()
	}
	wg.Wait()

	if len(res.CurseForge) > 0 && len(res.Modrinth) > 0 {
		filtered := res.CurseForge[:0]
		for _, entry := range res.CurseForge {
			if browserEntryDuplicateName(entry.Name, res.Modrinth) {
				continue
			}
			filtered = append(filtered, entry)
		}
		res.CurseForge = filtered
	}
	return res
}

// BrowserSearchModrinth — пошук лише на Modrinth, незалежно від CurseForge.
func (a *App) BrowserSearchModrinth(query, projectType, mcVersion, loader, categories, sort string, client, server, openSource bool, limit, offset int, packID string) (res BrowserSearchResult) {
	return a.browserSearchModrinth(query, projectType, mcVersion, loader, categories, sort, client, server, openSource, limit, offset, packID, api.BrowserAdvancedFilters{})
}

func (a *App) BrowserSearchModrinthFiltered(query, projectType, mcVersion, loader, sort string, client, server, openSource bool, limit, offset int, packID string, filters api.BrowserAdvancedFilters) BrowserSearchResult {
	return a.browserSearchModrinth(query, projectType, mcVersion, loader, "", sort, client, server, openSource, limit, offset, packID, filters)
}

func (a *App) browserSearchModrinth(query, projectType, mcVersion, loader, categories, sort string, client, server, openSource bool, limit, offset int, packID string, filters api.BrowserAdvancedFilters) (res BrowserSearchResult) {
	defer func() {
		if r := recover(); r != nil {
			res.ModrinthError = fmt.Sprintf("BrowserSearchModrinth panic: %v\n%s", r, debug.Stack())
		}
	}()
	res.Modrinth = []model.BrowserEntry{}
	if limit <= 0 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	cats := catalog.ParseCategories(categories)
	extraLoaders := a.extraLoadersForPack(packID, loader)

	smartQuery, smartTerms := query, []string(nil)
	if expanded, matched, terms := browsersearch.Expand(query); matched {
		smartQuery, smartTerms = expanded, terms
	}

	entries, total, err := a.modrinth.SearchBrowser(api.BrowserSearchParams{
		Query:        smartQuery,
		ProjectType:  projectType,
		GameVersion:  mcVersion,
		Loader:       loader,
		ExtraLoaders: extraLoaders,
		Categories:   cats,
		Sort:         sort,
		Client:       client,
		Server:       server,
		OpenSource:   openSource,
		Limit:        limit,
		Offset:       offset,
		Advanced:     filters,
	})
	if err != nil {
		res.ModrinthError = neterr.Friendly(err, "завантажити список контенту").Error()
		return res
	}
	if total == 0 && len(entries) == 0 && len(smartTerms) > 0 && smartQuery != query {
		fallbackQuery := strings.Join(smartTerms, " ")
		if fbEntries, fbTotal, fbErr := a.modrinth.SearchBrowser(api.BrowserSearchParams{
			Query:        fallbackQuery,
			ProjectType:  projectType,
			GameVersion:  mcVersion,
			Loader:       loader,
			ExtraLoaders: extraLoaders,
			Categories:   cats,
			Sort:         sort,
			Client:       client,
			Server:       server,
			OpenSource:   openSource,
			Limit:        limit,
			Offset:       offset,
			Advanced:     filters,
		}); fbErr == nil && len(fbEntries) > 0 {
			entries, total = fbEntries, fbTotal
		}
	}
	if smartTerms != nil {
		res.SmartSearchTerms = smartTerms
	}
	res.TotalHits = total
	res.HasMore = offset+len(entries) < total

	if mcVersion != "" {
		res.Modrinth = entries
	} else {
		res.Modrinth = entries
	}
	return res
}

// BrowserSearchCurseForge — пошук лише на CurseForge, незалежно від Modrinth.
func (a *App) BrowserSearchCurseForge(query, projectType, mcVersion, loader, categoryIds, sort string, limit, offset int, packID string) (res BrowserSearchResult) {
	defer func() {
		if r := recover(); r != nil {
			res.CFError = fmt.Sprintf("BrowserSearchCurseForge panic: %v\n%s", r, debug.Stack())
		}
	}()
	res.CurseForge = []model.BrowserEntry{}
	if limit <= 0 {
		limit = 30
	}
	if projectType == "plugin" {
		supported := false
		for _, platform := range strings.Split(loader, ",") {
			supported = supported || catalog.CurseForgeLoaderSupported(projectType, platform)
		}
		if !supported {
			return res
		}
	}
	if !custompack.CurseForgeAvailable() {
		res.CFDisabled = true
		return res
	}
	cfCategoryIDs := catalog.ParseCategoryIDs(categoryIds)

	smartQuery, smartTerms := query, []string(nil)
	if expanded, matched, terms := browsersearch.Expand(query); matched {
		smartQuery, smartTerms = expanded, terms
	}

	cfLoader := catalog.EffectiveLoader(projectType, loader)
	var extraLoaders []string
	if projectType != "plugin" { // у плагінів CurseForge немає позначок лоадера
		extraLoaders = a.extraLoadersForPack(packID, loader)
	}
	entries, total, err := a.cfClient().SearchProjectsPage(smartQuery, projectType, mcVersion, cfLoader, sort, limit, offset, cfCategoryIDs)
	if err != nil {
		res.CFError = err.Error()
		return res
	}
	if len(entries) == 0 && len(smartTerms) > 0 && smartQuery != query {
		fallbackQuery := strings.Join(smartTerms, " ")
		if fbEntries, fbTotal, fbErr := a.cfClient().SearchProjectsPage(fallbackQuery, projectType, mcVersion, cfLoader, sort, limit, offset, cfCategoryIDs); fbErr == nil && len(fbEntries) > 0 {
			entries, total = fbEntries, fbTotal
		}
	}
	if smartTerms != nil {
		res.SmartSearchTerms = smartTerms
	}
	seenIDs := make(map[int]bool, len(entries))
	for _, h := range entries {
		seenIDs[h.ID] = true
	}
	for _, extra := range extraLoaders {
		extraQuery := smartQuery
		if smartQuery == "" {
			extraQuery = query
		}
		extraEntries, extraTotal, extraErr := a.cfClient().SearchProjectsPage(extraQuery, projectType, mcVersion, extra, sort, limit, offset, cfCategoryIDs)
		if extraErr != nil {
			continue
		}
		if extraTotal > total {
			total = extraTotal
		}
		for _, h := range extraEntries {
			if seenIDs[h.ID] {
				continue
			}
			seenIDs[h.ID] = true
			entries = append(entries, h)
		}
	}
	cfEntries := make([]model.BrowserEntry, 0, len(entries))
	for _, h := range entries {
		cfEntries = append(cfEntries, custompack.CFToBrowserEntry(h, projectType))
	}

	res.CurseForge = cfEntries
	res.CFTotalHits = total
	res.CFHasMore = offset+limit < total
	return res
}

// BrowserCategory — один тег-категорія у фільтрі браузера (джерело + назва + іконка).
type BrowserCategory struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Header string `json:"header"`
	CFID   int    `json:"cfId"`
}

// GetBrowserCategories повертає теги-категорії для типу контенту з обох джерел.
func (a *App) GetBrowserCategories(projectType string) []BrowserCategory {
	out := []BrowserCategory{}

	if cats, err := a.modrinth.GetCategories(projectType); err == nil {
		for _, c := range cats {
			if c.Name == "" {
				continue
			}
			header := c.Header
			if header == "" {
				header = "category"
			}
			out = append(out, BrowserCategory{Source: "modrinth", Name: c.Name, Icon: c.Icon, Header: header})
		}
	}

	if custompack.CurseForgeAvailable() {
		if cats, err := a.cfClient().GetCategories(); err == nil {
			for _, c := range cats {
				if c.ClassID == custompack.ClassIDFor(projectType) {
					out = append(out, BrowserCategory{
						Source: "curseforge", Name: c.Name, Icon: c.IconURL,
						Header: catalog.CurseForgeCategoryHeader(c.Name), CFID: c.ID,
					})
				}
			}
		}
	}
	return out
}

type BrowserGameVersion struct {
	ID          string `json:"id"`
	VersionType string `json:"versionType"`
	Date        string `json:"date"`
	Major       bool   `json:"major"`
}

// GetBrowserGameVersions повертає список версій гри для фільтра браузера.
func (a *App) GetBrowserGameVersions() []BrowserGameVersion {
	if gv, err := a.modrinth.GetGameVersionTags(); err == nil && len(gv) > 0 {
		out := make([]BrowserGameVersion, 0, len(gv))
		for _, g := range gv {
			if g.Version == "" {
				continue
			}
			out = append(out, BrowserGameVersion{ID: g.Version, VersionType: g.VersionType, Date: g.Date, Major: g.Major})
		}
		return out
	}
	if list, err := a.versionsProv.GetMCVersions(); err == nil {
		out := make([]BrowserGameVersion, 0, len(list))
		for _, v := range list {
			out = append(out, BrowserGameVersion{ID: v.ID, VersionType: v.Type, Date: v.ReleaseTime})
		}
		return out
	}
	return []BrowserGameVersion{}
}

// BrowserLoaderTag — лоадер для фільтра браузера (з /tag/loader Modrinth).
type BrowserLoaderTag struct {
	Name  string   `json:"name"`
	Icon  string   `json:"icon"`
	Types []string `json:"types"`
}

// GetBrowserLoaders lists catalog platforms.
func (a *App) GetBrowserLoaders() []BrowserLoaderTag {
	if ls, err := a.modrinth.GetLoaderTags(); err == nil && len(ls) > 0 {
		out := make([]BrowserLoaderTag, 0, len(ls))
		for _, l := range ls {
			if l.Name == "" {
				continue
			}
			out = append(out, BrowserLoaderTag{Name: l.Name, Icon: l.Icon, Types: l.SupportedProjectTypes})
		}
		return out
	}
	return []BrowserLoaderTag{
		{Name: "fabric", Types: []string{"mod"}},
		{Name: "forge", Types: []string{"mod"}},
		{Name: "neoforge", Types: []string{"mod"}},
		{Name: "quilt", Types: []string{"mod"}},
		{Name: "vanilla", Types: []string{"mod", "shader", "datapack"}},
		{Name: "iris", Types: []string{"shader"}},
		{Name: "optifine", Types: []string{"shader"}},
		{Name: "paper", Types: []string{"plugin"}},
		{Name: "purpur", Types: []string{"plugin"}},
		{Name: "velocity", Types: []string{"plugin"}},
	}
}
