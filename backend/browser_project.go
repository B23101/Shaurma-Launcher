package main

import (
	"fmt"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"sort"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// BrowserProjectDetail — уніфікований опис проєкту для сторінки модпаку.
type BrowserProjectDetail struct {
	Source       string                          `json:"source"`
	ProjectID    string                          `json:"projectId"`
	Slug         string                          `json:"slug"`
	ProjectType  string                          `json:"projectType"`
	Name         string                          `json:"name"`
	Description  string                          `json:"description"`
	Body         string                          `json:"body"`
	IconURL      string                          `json:"iconUrl"`
	Downloads    int64                           `json:"downloads"`
	Followers    int64                           `json:"followers"`
	Categories   []string                        `json:"categories"`
	MCVersions   []string                        `json:"mcVersions"`
	Loaders      []string                        `json:"loaders"`
	Gallery      []BrowserGalleryImage           `json:"gallery"`
	ProjectURL   string                          `json:"projectUrl"`
	Published    string                          `json:"published"`
	Updated      string                          `json:"updated"`
	LicenseID    string                          `json:"licenseId"`
	LicenseName  string                          `json:"licenseName"`
	LicenseURL   string                          `json:"licenseUrl"`
	Disclosures  []api.ModrinthProjectDisclosure `json:"disclosures,omitempty"`
	ClientSide   string                          `json:"clientSide"`
	ServerSide   string                          `json:"serverSide"`
	IssuesURL    string                          `json:"issuesUrl"`
	SourceURL    string                          `json:"sourceUrl"`
	DiscordURL   string                          `json:"discordUrl"`
	WikiURL      string                          `json:"wikiUrl"`
	Author       string                          `json:"author"`
	AuthorID     string                          `json:"authorId"`
	AuthorAvatar string                          `json:"authorAvatar"`
	AuthorURL    string                          `json:"authorUrl"`
	Creators     []BrowserCreator                `json:"creators"`
}

// BrowserCreator — один автор проєкту (організація або учасник команди).
type BrowserCreator struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Role    string `json:"role"`
	IsOwner bool   `json:"isOwner"`
	IsOrg   bool   `json:"isOrg"`
	URL     string `json:"url"`
}

// modrinthCreators складає список авторів проєкту в порядку показу.
func modrinthCreators(org *api.ModrinthOrganization, members []api.ModrinthTeamMember) []BrowserCreator {
	out := []BrowserCreator{}
	if org != nil && org.ID != "" {
		out = append(out, BrowserCreator{
			ID: org.ID, Name: org.Name, Avatar: org.IconURL, IsOrg: true,
			URL: "https://modrinth.com/organization/" + org.Slug,
		})
	}
	accepted := make([]api.ModrinthTeamMember, 0, len(members))
	for _, m := range members {
		if (m.Accepted == nil || *m.Accepted) && m.User.Username != "" {
			accepted = append(accepted, m)
		}
	}
	isOwner := func(m api.ModrinthTeamMember) bool {
		if org != nil && org.ID != "" {
			for _, om := range org.Members {
				if om.User.ID == m.User.ID && om.IsOwner {
					return true
				}
			}
			return false
		}
		return m.IsOwner
	}
	ownerIdx := -1
	for i, m := range accepted {
		if isOwner(m) {
			ownerIdx = i
			break
		}
	}
	var owner *api.ModrinthTeamMember
	rest := make([]api.ModrinthTeamMember, 0, len(accepted))
	for i := range accepted {
		if i == ownerIdx {
			owner = &accepted[i]
			continue
		}
		rest = append(rest, accepted[i])
	}
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].Role == rest[j].Role {
			return rest[i].User.Username < rest[j].User.Username
		}
		return rest[i].Role < rest[j].Role
	})
	toCreator := func(m api.ModrinthTeamMember, own bool) BrowserCreator {
		return BrowserCreator{
			ID: m.User.ID, Name: m.User.Username, Avatar: m.User.AvatarURL, Role: m.Role, IsOwner: own,
			URL: "https://modrinth.com/user/" + m.User.Username,
		}
	}
	if owner != nil {
		out = append(out, toCreator(*owner, true))
	}
	for _, m := range rest {
		out = append(out, toCreator(m, false))
	}
	return out
}

// BrowserGalleryImage — один скріншот у галереї сторінки модпаку.
type BrowserGalleryImage struct {
	URL         string `json:"url"`
	RawURL      string `json:"rawUrl,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Created     string `json:"created,omitempty"`
	Featured    bool   `json:"featured"`
}

// GetBrowserProjectDetail повертає повний опис проєкту для сторінки модпаку в браузері.
func (a *App) GetBrowserProjectDetail(source, projectID string) (*BrowserProjectDetail, error) {
	switch source {
	case "modrinth":
		d, err := a.modrinth.GetProjectDetail(projectID)
		if err != nil {
			return nil, err
		}
		var (
			members     []api.ModrinthTeamMember
			org         *api.ModrinthOrganization
			disclosures []api.ModrinthProjectDisclosure
			wg          sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer crashguard.Recover("GetBrowserProjectDetail")
			defer wg.Done()
			members, _ = a.modrinth.GetProjectMembers(d.ID)
		}()
		go func() {
			defer crashguard.Recover("GetBrowserProjectDetail")
			defer wg.Done()
			disclosures, _ = a.modrinth.GetProjectDisclosures(d.ID)
		}()
		if d.Organization != "" {
			wg.Add(1)
			go func() {
				defer crashguard.Recover("GetBrowserProjectDetail")
				defer wg.Done()
				org, _ = a.modrinth.GetOrganizationProfile(d.Organization)
			}()
		}
		wg.Wait()
		creators := modrinthCreators(org, members)
		var author, authorID, authorAvatar, authorURL string
		if len(creators) > 0 {
			c := creators[0]
			author, authorID, authorAvatar, authorURL = c.Name, c.ID, c.Avatar, c.URL
		} else if af, err := a.modrinth.GetProjectAuthorFull(d.ID); err == nil {
			author, authorID, authorAvatar, authorURL = af.Username, af.ID, af.AvatarURL, "https://modrinth.com/user/"+af.Username
		}
		out := &BrowserProjectDetail{
			Source:       "modrinth",
			ProjectID:    d.ID,
			Slug:         d.Slug,
			ProjectType:  d.ProjectType,
			Name:         d.Title,
			Description:  d.Description,
			Body:         d.Body,
			IconURL:      d.IconURL,
			Downloads:    d.Downloads,
			Followers:    d.Followers,
			Categories:   append(append([]string{}, d.Categories...), d.AdditionalCategories...),
			ProjectURL:   "https://modrinth.com/" + d.ProjectType + "/" + d.Slug,
			Published:    d.Published,
			Updated:      d.Updated,
			LicenseID:    d.License.ID,
			LicenseName:  d.License.Name,
			LicenseURL:   d.License.URL,
			Disclosures:  disclosures,
			ClientSide:   d.ClientSide,
			ServerSide:   d.ServerSide,
			IssuesURL:    d.IssuesURL,
			SourceURL:    d.SourceURL,
			DiscordURL:   d.DiscordURL,
			WikiURL:      d.WikiURL,
			Author:       author,
			AuthorID:     authorID,
			AuthorAvatar: authorAvatar,
			AuthorURL:    authorURL,
			Creators:     creators,
			MCVersions:   append([]string{}, d.GameVersions...),
			Loaders:      append([]string{}, d.Loaders...),
		}
		for _, g := range d.Gallery {
			out.Gallery = append(out.Gallery, BrowserGalleryImage{URL: g.URL, RawURL: g.RawURL, Title: g.Title, Description: g.Description, Created: g.Created, Featured: g.Featured})
		}
		return out, nil

	case "curseforge":
		if !custompack.CurseForgeAvailable() {
			return nil, custompack.ErrNoCurseForgeKey
		}
		id, err := strconv.Atoi(projectID)
		if err != nil {
			return nil, fmt.Errorf("CurseForge projectID має бути числом: %s", projectID)
		}
		d, err := a.cfClient().GetProjectDetail(id)
		if err != nil {
			return nil, err
		}
		body := d.Description
		if strings.TrimSpace(body) == "" {
			body = d.Summary
		}
		out := &BrowserProjectDetail{
			Source:      "curseforge",
			ProjectID:   projectID,
			Slug:        d.Slug,
			ProjectType: custompack.ProjectTypeForClass(d.ClassID),
			Name:        d.Name,
			Description: d.Summary,
			Body:        body,
			Downloads:   d.DownloadCount,
			ProjectURL:  d.Links.WebsiteURL,
			MCVersions:  custompack.CFVersionsOnly(d.GameVersions),
			Loaders:     d.ModLoaders,
			Published:   d.DateCreated,
			Updated:     d.DateModified,
			IssuesURL:   d.Links.IssuesURL,
			SourceURL:   d.Links.SourceURL,
			DiscordURL:  d.Links.DiscordURL,
			WikiURL:     d.Links.WikiURL,
		}
		if d.Logo.URL != "" {
			out.IconURL = d.Logo.URL
		}
		for _, s := range d.Screenshots {
			out.Gallery = append(out.Gallery, BrowserGalleryImage{URL: s.URL, Title: s.Title, Description: s.Description})
		}
		for _, c := range d.Categories {
			out.Categories = append(out.Categories, c.Name)
		}
		if len(d.Authors) > 0 {
			out.Author = d.Authors[0].Name
			out.AuthorID = strconv.Itoa(d.Authors[0].ID)
			out.AuthorURL = d.Authors[0].URL
		}
		out.Creators = []BrowserCreator{}
		for _, au := range d.Authors {
			out.Creators = append(out.Creators, BrowserCreator{ID: strconv.Itoa(au.ID), Name: au.Name, URL: au.URL})
		}
		return out, nil

	default:
		return nil, fmt.Errorf("невідоме джерело: %s", source)
	}
}

// GetBrowserProjectVersions повертає версії проєкту (сторінка модпаку / діалог «Оновити з джерела»).
func (a *App) GetBrowserProjectVersions(source, projectID, projectType, mcVersion, loader string) ([]catalog.Version, error) {
	return a.browserProjectVersions(source, projectID, projectType, mcVersion, loader, true)
}

func (a *App) GetBrowserVersionSummaries(source, projectID, projectType, mcVersion, loader string) ([]catalog.Version, error) {
	return a.browserProjectVersions(source, projectID, projectType, mcVersion, loader, false)
}

func (a *App) browserProjectVersions(source, projectID, projectType, mcVersion, loader string, includeChangelog bool) ([]catalog.Version, error) {
	loader = catalog.EffectiveLoader(projectType, loader)
	switch source {
	case "modrinth":
		list := a.modrinth.GetProjectVersionSummaries
		if includeChangelog {
			list = a.modrinth.GetProjectVersions
		}
		versions, err := list(projectID, mcVersion, loader)
		if err != nil {
			return nil, err
		}
		out := make([]catalog.Version, 0, len(versions))
		for _, v := range versions {
			view := catalog.Version{
				ID:            v.ID,
				Name:          v.Name,
				VersionNumber: v.VersionNumber,
				VersionType:   v.VersionType,
				GameVersions:  v.GameVersions,
				Loaders:       v.Loaders,
				Environment:   v.Environment,
				DatePublished: v.DatePublished,
				Downloads:     v.Downloads,
				Changelog:     v.Changelog,
			}
			if len(v.Files) > 0 {
				pf := v.Files[v.PrimaryFileIndex()]
				view.FileName = pf.Filename
				view.FileURL = pf.URL
				view.FileSize = pf.Size
				view.SHA1 = pf.Hashes.Sha1
			}
			out = append(out, view)
		}
		return out, nil

	case "curseforge":
		if !catalog.CurseForgeLoaderSupported(projectType, loader) {
			return []catalog.Version{}, nil
		}
		if !custompack.CurseForgeAvailable() {
			return nil, custompack.ErrNoCurseForgeKey
		}
		id, err := strconv.Atoi(projectID)
		if err != nil {
			return nil, fmt.Errorf("CurseForge projectID має бути числом: %s", projectID)
		}
		files, err := a.curseForgeFiles(id, projectType, mcVersion, loader)
		if err != nil {
			return nil, err
		}
		out := make([]catalog.Version, 0, len(files))
		for _, f := range files {
			view := catalog.Version{
				ID:            strconv.Itoa(f.ID),
				Name:          firstNonEmpty(f.DisplayName, f.FileName),
				VersionNumber: f.FileName,
				VersionType:   custompack.CFReleaseTypeName(f.ReleaseType),
				GameVersions:  custompack.CFVersionsOnly(f.GameVersions),
				Loaders:       f.ModLoaders,
				DatePublished: f.FileDate,
				Downloads:     f.Downloads,
				FileName:      f.FileName,
				FileSize:      f.FileLength,
				DownloadURL:   f.DownloadURL,
				SHA1:          f.SHA1(),
			}
			out = append(out, view)
		}
		return out, nil

	default:
		return nil, fmt.Errorf("невідоме джерело: %s", source)
	}
}

// curseForgeFiles — файли проєкту для лоадера цілі, разом із сумісними (Quilt запускає моди Fabric).
func (a *App) curseForgeFiles(projectID int, projectType, mcVersion, loader string) ([]custompack.CFFileHit, error) {
	files, err := a.cfClient().GetModFiles(projectID, mcVersion, loader)
	family := api.LoaderFamily(loader)
	if err != nil || projectType != "mod" || len(family) < 2 {
		return files, err
	}
	for _, extra := range family[1:] {
		more, err := a.cfClient().GetModFiles(projectID, mcVersion, extra)
		if err != nil {
			return files, nil
		}
		for _, f := range more {
			if !slices.ContainsFunc(files, func(x custompack.CFFileHit) bool { return x.ID == f.ID }) {
				files = append(files, f)
			}
		}
	}
	slices.SortStableFunc(files, func(x, y custompack.CFFileHit) int { return strings.Compare(y.FileDate, x.FileDate) })
	return files, nil
}

// versionDownloadURLs — впорядкований список адрес файлу версії.
func (a *App) versionDownloadURLs(source, projectID string, v *catalog.Version) []string {
	if source == "curseforge" {
		fid, err := strconv.Atoi(v.ID)
		if err != nil {
			return nil
		}
		name := v.FileName
		if name == "" {
			name = v.VersionNumber
		}
		first := v.FileURL
		if first == "" {
			first = v.DownloadURL
		}
		return custompack.CurseForgeFileURLs(first, fid, name)
	}
	if v.FileURL != "" {
		return []string{v.FileURL}
	}
	if v.DownloadURL != "" {
		return []string{v.DownloadURL}
	}
	return nil
}

// GetBrowserRecommendedVersion повертає «найкращу» сумісну версію проєкту під.
func (a *App) GetBrowserRecommendedVersion(source, projectID, projectType, mcVersion, loader string) (*catalog.Version, error) {
	versions, err := a.GetBrowserProjectVersions(source, projectID, projectType, mcVersion, loader)
	if err != nil {
		return nil, err
	}
	best := catalog.PickBest(versions)
	if best == nil && len(versions) > 0 {
		best = &versions[0]
	}
	return best, nil
}

// GetBrowserPackVersions — версії проєкту, які справді стануть у цю збірку чи на цей сервер.
func (a *App) GetBrowserPackVersions(packID, source, projectID, projectType, mcVersion, loader string) ([]catalog.Version, error) {
	versions, _, err := a.versionsForPack(packID, source, projectID, projectType, mcVersion, loader)
	return versions, err
}

// GetBrowserCatalogVersion resolves quick installs against both the target and the catalog filters.
func (a *App) GetBrowserCatalogVersion(source, projectID, projectType, packID, mcVersion, loader string, gameFilters, loaderFilters, excludedLoaders []string) (*catalog.Version, error) {
	versions, _, err := a.versionsForPack(packID, source, projectID, projectType, mcVersion, loader)
	if err != nil {
		return nil, err
	}
	matches := versions[:0]
	for _, version := range versions {
		if len(gameFilters) > 0 && !catalog.MatchesAny(version.GameVersions, gameFilters) {
			continue
		}
		if len(loaderFilters) > 0 && !catalog.MatchesAny(version.Loaders, loaderFilters) {
			continue
		}
		if catalog.MatchesAny(version.Loaders, excludedLoaders) {
			continue
		}
		matches = append(matches, version)
	}
	channel := ""
	if packID != "" {
		channel = a.cfg.GetInstanceConfig(packID).ContentInstallChannel
	}
	if channel == "" && a.cfg.GetSettings().AllowAlphaBetaModUpdates {
		channel = "alpha"
	}
	return catalog.PickInstallVersion(matches, channel), nil
}
