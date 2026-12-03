package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/model"
)

type mrDepSearchResult struct {
	Hits []mrDepHit `json:"hits"`
}

// mrDepHit — елемент результатів пошуку Modrinth для резолвера залежностей.
type mrDepHit struct {
	ProjectID  string   `json:"project_id"`
	Slug       string   `json:"slug"`
	Title      string   `json:"title"`
	Author     string   `json:"author"`
	IconURL    string   `json:"icon_url"`
	Categories []string `json:"categories"`
	Versions   []string `json:"versions"`
}

// mrVersion — версія проєкту Modrinth.
type mrVersion struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	VersionNumber string   `json:"version_number"`
	VersionType   string   `json:"version_type"`
	Changelog     string   `json:"changelog"`
	GameVersions  []string `json:"game_versions"`
	Loaders       []string `json:"loaders"`
	Environment   string   `json:"environment"`
	ProjectID     string   `json:"project_id"`
	DatePublished string   `json:"date_published"`
	Downloads     int64    `json:"downloads"`
	Files         []struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Size     int64  `json:"size"`
		Primary  bool   `json:"primary"`
		FileType string `json:"file_type"`
		Hashes   struct {
			Sha1   string `json:"sha1"`
			Sha512 string `json:"sha512"`
		} `json:"hashes"`
	} `json:"files"`
	Dependencies []struct {
		VersionID      string `json:"version_id"`
		ProjectID      string `json:"project_id"`
		FileName       string `json:"file_name"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
}

func (v mrVersion) PrimaryFileIndex() int {
	for i := range v.Files {
		if v.Files[i].Primary {
			return i
		}
	}
	return 0
}

// SearchMods шукає моди на Modrinth за назвою + версією гри + лоадером.
func (c *ModrinthClient) SearchMods(query, gameVersion, loader string, limit, offset int) ([]mrDepHit, error) {
	params := map[string]string{
		"query":  query,
		"limit":  fmt.Sprintf("%d", limit),
		"offset": fmt.Sprintf("%d", offset),
	}
	var facets [][]string
	if gameVersion != "" {
		facets = append(facets, []string{"versions:" + gameVersion})
	}
	if loader != "" {
		facets = append(facets, []string{"categories:" + strings.ToLower(loader)})
	}
	if len(facets) > 0 {
		fj, _ := json.Marshal(facets)
		params["facets"] = string(fj)
	}
	data, err := c.fetch("/search", params)
	if err != nil {
		return nil, err
	}
	var res mrDepSearchResult
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	return res.Hits, nil
}

// GetLatestVersion повертає найсвіжішу версію проєкту під конкретну версію гри та лоадер.
func (c *ModrinthClient) GetLatestVersion(projectID, gameVersion, loader string) (*mrVersion, error) {
	path := "/project/" + url.PathEscape(projectID) + "/version"
	params := map[string]string{}
	if gameVersion != "" {
		gv, _ := json.Marshal([]string{gameVersion})
		params["game_versions"] = string(gv)
	}
	if loader != "" {
		lj, _ := json.Marshal([]string{strings.ToLower(loader)})
		params["loaders"] = string(lj)
	}
	data, err := c.fetch(path, params)
	if err != nil {
		return nil, err
	}
	var versions []mrVersion
	if err := json.Unmarshal(data, &versions); err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("немає версій для %s (%s, %s)", projectID, gameVersion, loader)
	}
	return &versions[0], nil
}

// FullVersion — повна версія проєкту Modrinth з усіма файлами і залежностями.
type FullVersion struct {
	ID            string
	Name          string
	VersionNumber string
	VersionType   string
	DatePublished string
	Changelog     string
	Downloads     int64
	GameVersions  []string
	Loaders       []string
	Environment   string
	ProjectID     string
	Files         []FullVersionFile
	Dependencies  []FullVersionDependency
}

// FullVersionFile — файл версії для встановлення (URL + ім'я + file_type).
type FullVersionFile struct {
	URL      string
	Filename string
	Size     int64
	Primary  bool
	FileType string
	Sha1     string
	Sha512   string
}

// FullVersionDependency — залежність версії (порт Labrinth Dependency).
type FullVersionDependency struct {
	VersionID string
	ProjectID string
	FileName  string
	Type      string
}

// GetVersionFull повертає повну версію проєкту за її ID — те, що Modrinth app отримує запитом GET /version/{id}.
func (c *ModrinthClient) GetVersionFull(versionID string) (*FullVersion, error) {
	return c.getVersionFull("/version/" + url.PathEscape(versionID))
}

func (c *ModrinthClient) GetProjectVersionFull(projectID, version string) (*FullVersion, error) {
	path := "/project/" + url.PathEscape(projectID) + "/version/" + url.PathEscape(version)
	if data, err := c.fetchV3(path, nil); err == nil {
		var v catalogVersion
		if json.Unmarshal(data, &v) == nil && v.ID != "" {
			version := v.normalized()
			return versionToFull(&version), nil
		}
	}
	return c.getVersionFull(path)
}

func (c *ModrinthClient) getVersionFull(path string) (*FullVersion, error) {
	data, err := c.fetch(path, nil)
	if err != nil {
		return nil, err
	}
	var v mrVersion
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return versionToFull(&v), nil
}

// versionToFull конвертує внутрішній mrVersion у експортований FullVersion.
func versionToFull(v *mrVersion) *FullVersion {
	if v == nil {
		return nil
	}
	out := &FullVersion{
		ID: v.ID, Name: v.Name, VersionNumber: v.VersionNumber, VersionType: v.VersionType,
		DatePublished: v.DatePublished, Changelog: v.Changelog, Downloads: v.Downloads,
		GameVersions: v.GameVersions, Loaders: v.Loaders, ProjectID: v.ProjectID, Environment: v.Environment,
	}
	for _, f := range v.Files {
		out.Files = append(out.Files, FullVersionFile{
			URL: f.URL, Filename: f.Filename, Size: f.Size, Primary: f.Primary,
			FileType: f.FileType, Sha1: f.Hashes.Sha1, Sha512: f.Hashes.Sha512,
		})
	}
	for _, d := range v.Dependencies {
		out.Dependencies = append(out.Dependencies, FullVersionDependency{
			VersionID: d.VersionID, ProjectID: d.ProjectID, FileName: d.FileName, Type: d.DependencyType,
		})
	}
	return out
}

// DownloadFile завантажує файл за URL у dest (без ключа, як у старого).
func (c *ModrinthClient) DownloadFile(fileURL, dest string) (string, error) {
	req, err := http.NewRequest("GET", fileURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Modrinth download error: %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return "", err
	}
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer out.Close()
	if _, err := io.Copy(out, resp.Body); err != nil {
		os.Remove(dest)
		return "", err
	}
	return dest, nil
}

func (c *ModrinthClient) ResolveDependency(depName, gameVersion, loader, modsDir string) model.DependencyResult {
	hits, err := c.SearchMods(depName, gameVersion, loader, 5, 0)
	if err != nil {
		return c.tryCurseForge(depName, gameVersion, loader, modsDir, err)
	}
	best := pickBestModrinthMatch(hits, depName)
	if best == nil {
		return c.tryCurseForge(depName, gameVersion, loader, modsDir, fmt.Errorf("не знайдено на Modrinth"))
	}
	v, err := c.GetLatestVersion(best.ProjectID, gameVersion, loader)
	if err != nil || v == nil || len(v.Files) == 0 || v.Files[v.PrimaryFileIndex()].URL == "" {
		return c.tryCurseForge(depName, gameVersion, loader, modsDir, fmt.Errorf("немає файлу для завантаження"))
	}
	file := v.Files[v.PrimaryFileIndex()]
	filename := filepath.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	if filename == "" || filename == "." || filename == ".." {
		filename = best.Slug + ".jar"
	}
	dest := filepath.Join(modsDir, filename)
	if _, err := c.DownloadFile(file.URL, dest); err != nil {
		return model.DependencyResult{
			Success:    false,
			Source:     "modrinth",
			Message:    "Не вдалось завантажити \"" + best.Title + "\": " + rootMessage(err),
			ProjectURL: "https://modrinth.com/mod/" + best.Slug,
		}
	}
	return model.DependencyResult{
		Success:     true,
		Source:      "modrinth",
		Message:     "Залежність \"" + best.Title + "\" завантажено в папку модів.",
		InstalledTo: dest,
	}
}

// tryCurseForge — фолбек-гілка (як у Java: потребує API-ключ).
func (c *ModrinthClient) tryCurseForge(depName, gameVersion, loader, modsDir string, cause error) model.DependencyResult {
	return model.DependencyResult{
		Success: false,
		Message: "Залежність \"" + depName + "\" не знайдено на Modrinth: " + rootMessage(cause) +
			". Пошукайте її вручну на Modrinth чи CurseForge.",
		ProjectURL: "https://modrinth.com/search?q=" + url.QueryEscape(depName),
	}
}

func BestModrinthMatch(hits []mrDepHit, depName string) *mrDepHit {
	return pickBestModrinthMatch(hits, depName)
}

// pickBestModrinthMatch — вибір найкращого збігу (порт Java-версії).
func pickBestModrinthMatch(hits []mrDepHit, depName string) *mrDepHit {
	if len(hits) == 0 {
		return nil
	}
	needle := normalizeDep(depName)
	if needle == "" {
		return nil
	}
	for i := range hits {
		if normalizeDep(hits[i].Slug) == needle || normalizeDep(hits[i].Title) == needle {
			return &hits[i]
		}
	}
	for i := range hits {
		if strings.HasPrefix(normalizeDep(hits[i].Slug), needle) || strings.HasPrefix(normalizeDep(hits[i].Title), needle) {
			return &hits[i]
		}
	}
	return nil
}

func normalizeDep(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// ResolvedModInfo — короткі дані про мод.
type ResolvedModInfo struct {
	ProjectID string
	Slug      string
	Title     string
	IconURL   string
}

// ResolveModInfo шукає мод на Modrinth за depName.
func (c *ModrinthClient) ResolveModInfo(depName, gameVersion, loader string) *ResolvedModInfo {
	hits, err := c.SearchMods(depName, gameVersion, loader, 5, 0)
	if err != nil {
		return nil
	}
	best := pickBestModrinthMatch(hits, depName)
	if best == nil {
		return nil
	}
	return &ResolvedModInfo{ProjectID: best.ProjectID, Slug: best.Slug, Title: best.Title, IconURL: best.IconURL}
}

func rootMessage(err error) string {
	if err == nil {
		return "невідома помилка"
	}
	msg := err.Error()
	if strings.Contains(msg, "HTTP 4") || strings.Contains(msg, "HTTP 5") {
		return msg
	}
	return msg
}

// PrimaryFile повертає основний файл версії, інакше перший, або nil.
func (fv *FullVersion) PrimaryFile() *FullVersionFile {
	if fv == nil || len(fv.Files) == 0 {
		return nil
	}
	for i := range fv.Files {
		if fv.Files[i].Primary {
			return &fv.Files[i]
		}
	}
	return &fv.Files[0]
}
