package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/mods"
	"strconv"

	"shaurma-launcher-backend/internal/custompack"
)

type BrowserVersionDetail struct {
	catalog.Version
	Files        []BrowserVersionFile       `json:"files"`
	Dependencies []BrowserVersionDependency `json:"dependencies"`
}

type BrowserVersionFile struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Size    int64  `json:"size"`
	SHA1    string `json:"sha1"`
	Primary bool   `json:"primary"`
	Type    string `json:"type,omitempty"`
}

type BrowserVersionDependency struct {
	ProjectID string `json:"projectId"`
	VersionID string `json:"versionId,omitempty"`
	Name      string `json:"name"`
	IconURL   string `json:"iconUrl,omitempty"`
	Relation  string `json:"relation"`
}

func (a *App) ResolveBrowserCurseForgeProject(projectType, slug string) (string, error) {
	if !custompack.CurseForgeAvailable() {
		return "", fmt.Errorf("CurseForge API unavailable")
	}
	id, err := a.cfClient().ResolveCatalogSlug(projectType, slug)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(id), nil
}

func (a *App) GetBrowserVersionDetail(source, projectID, versionID string) (*BrowserVersionDetail, error) {
	switch source {
	case "modrinth":
		v, err := a.modrinth.GetProjectVersionFull(projectID, versionID)
		if err != nil {
			return nil, err
		}
		if v.ProjectID != projectID {
			return nil, fmt.Errorf("Modrinth version %s does not belong to project %s", versionID, projectID)
		}
		out := &BrowserVersionDetail{Version: catalog.Version{
			ID: v.ID, Name: v.Name, VersionNumber: v.VersionNumber, VersionType: v.VersionType,
			GameVersions: v.GameVersions, Loaders: v.Loaders, DatePublished: v.DatePublished,
			Changelog: v.Changelog, Downloads: v.Downloads, Environment: v.Environment,
		}}
		for _, f := range v.Files {
			out.Files = append(out.Files, BrowserVersionFile{
				Name: f.Filename, URL: f.URL, Size: f.Size, SHA1: f.Sha1, Primary: f.Primary, Type: f.FileType,
			})
		}
		ids := make([]string, 0, len(v.Dependencies))
		for _, dep := range v.Dependencies {
			pid := dep.ProjectID
			if pid == "" && dep.VersionID != "" {
				if version, err := a.modrinth.GetVersionFull(dep.VersionID); err == nil {
					pid = version.ProjectID
				}
			}
			if pid != "" {
				ids = append(ids, pid)
			}
			name := dep.FileName
			if name == "" {
				name = pid
			}
			if name == "" {
				name = dep.VersionID
			}
			out.Dependencies = append(out.Dependencies, BrowserVersionDependency{
				ProjectID: pid, VersionID: dep.VersionID, Name: name, Relation: dep.Type,
			})
		}
		projects, _ := a.modrinth.GetProjectsBatch(ids)
		for i, dep := range out.Dependencies {
			if p := projects[dep.ProjectID]; p != nil {
				out.Dependencies[i].Name = p.Title
				out.Dependencies[i].IconURL = p.IconURL
			}
		}
		return out, nil

	case "curseforge":
		pid, perr := strconv.Atoi(projectID)
		fid, ferr := strconv.Atoi(versionID)
		if perr != nil || ferr != nil || pid <= 0 || fid <= 0 {
			return nil, fmt.Errorf("invalid CurseForge project or file ID")
		}
		if !custompack.CurseForgeAvailable() {
			return nil, fmt.Errorf("CurseForge API unavailable")
		}
		cf := a.cfClient()
		f, err := cf.GetCatalogFile(pid, fid)
		if err != nil {
			return nil, err
		}
		out := &BrowserVersionDetail{Version: catalog.Version{
			ID: versionID, Name: f.DisplayName, VersionNumber: f.FileName, VersionType: custompack.CFReleaseTypeName(f.ReleaseType),
			GameVersions: custompack.CFVersionsOnly(f.GameVersions), Loaders: f.ModLoaders, DatePublished: f.FileDate,
			Downloads: f.Downloads, FileName: f.FileName, FileSize: f.FileLength, SHA1: f.SHA1(),
		}, Files: []BrowserVersionFile{{Name: f.FileName, URL: f.DownloadURL, Size: f.FileLength, SHA1: f.SHA1(), Primary: true}}}
		ids := make([]int, 0, len(f.Dependencies))
		for _, dep := range f.Dependencies {
			ids = append(ids, dep.ModID)
		}
		projects, _ := cf.GetProjectsByIDs(ids)
		relations := [...]string{"", "embedded", "optional", "required", "tool", "incompatible", "included"}
		for _, dep := range f.Dependencies {
			if dep.ModID <= 0 {
				continue
			}
			item := BrowserVersionDependency{ProjectID: strconv.Itoa(dep.ModID), Name: "#" + strconv.Itoa(dep.ModID)}
			if p, ok := projects[dep.ModID]; ok {
				item.Name, item.IconURL = p.Name, p.CFLogoURL()
			}
			if dep.RelationType > 0 && dep.RelationType < len(relations) {
				item.Relation = relations[dep.RelationType]
			}
			out.Dependencies = append(out.Dependencies, item)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unknown content source %q", source)
	}
}

func (a *App) GetBrowserVersionChangelog(source, projectID, versionID string) (string, error) {
	if source == "modrinth" {
		version, err := a.modrinth.GetProjectVersionFull(projectID, versionID)
		if err != nil {
			return "", err
		}
		if version.ProjectID != projectID {
			return "", fmt.Errorf("Modrinth version %s does not belong to project %s", versionID, projectID)
		}
		return version.Changelog, nil
	}
	if source != "curseforge" {
		return "", fmt.Errorf("unknown content source %q", source)
	}
	pid, perr := strconv.Atoi(projectID)
	fid, ferr := strconv.Atoi(versionID)
	if perr != nil || ferr != nil || pid <= 0 || fid <= 0 {
		return "", fmt.Errorf("invalid CurseForge project or file ID")
	}
	if !custompack.CurseForgeAvailable() {
		return "", fmt.Errorf("CurseForge API unavailable")
	}
	return a.cfClient().GetFileChangelog(pid, fid)
}

func (a *App) installCurseForgeBrowserDependencies(targetID, destDir, projectID, versionID, projectType, mcVersion, loader string) ([]string, error) {
	if projectType != "mod" && projectType != "plugin" {
		return nil, nil
	}
	cf := a.cfClient()
	const requiredDependency = 3
	seen := map[string]bool{projectID: true}
	var installed []string
	var errs []error

	var walk func(string, string)
	walk = func(pid, vid string) {
		file, err := cf.GetCatalogFile(atoiOr0(pid), atoiOr0(vid))
		if err != nil {
			errs = append(errs, err)
			return
		}
		for _, dep := range file.Dependencies {
			if dep.ModID <= 0 || dep.RelationType != requiredDependency {
				continue
			}
			depID := strconv.Itoa(dep.ModID)
			if seen[depID] {
				continue
			}
			seen[depID] = true
			versions, err := a.GetBrowserVersionSummaries("curseforge", depID, projectType, mcVersion, loader)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			v := catalog.PickBest(versions)
			if v == nil {
				errs = append(errs, fmt.Errorf("no compatible CurseForge file for required project %s", depID))
				continue
			}
			existing := ""
			for _, candidate := range versions {
				name := mods.SafeFileNameOr(candidate.FileName, candidate.ID+".jar")
				if info, err := os.Stat(filepath.Join(destDir, name)); err == nil && info.Mode().IsRegular() {
					existing = candidate.ID
					break
				}
			}
			if existing != "" {
				walk(depID, existing)
				continue
			}
			name := mods.SafeFileNameOr(v.FileName, v.ID+".jar")
			urls := a.versionDownloadURLs("curseforge", depID, v)
			if err := a.downloadContentFileAny(urls, filepath.Join(destDir, name), v.SHA1, depID, targetID, name); err != nil {
				errs = append(errs, fmt.Errorf("CurseForge dependency %s: %w", depID, err))
				continue
			}
			if a.dropIfPresent(destDir, name) {
				continue
			}
			installed = append(installed, name)
			walk(depID, v.ID)
		}
	}
	walk(projectID, versionID)
	return installed, errors.Join(errs...)
}
