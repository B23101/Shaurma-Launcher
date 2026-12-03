// Package catalog — правила каталогу контенту без мережі: типи проєктів, лоадери, вибір версії.
package catalog

import (
	"strconv"
	"strings"
)

// Version — одна версія проєкту в каталозі (Modrinth або CurseForge).
type Version struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	VersionNumber string   `json:"versionNumber"`
	VersionType   string   `json:"versionType"`
	GameVersions  []string `json:"gameVersions"`
	Loaders       []string `json:"loaders"`
	Environment   string   `json:"environment,omitempty"`
	DatePublished string   `json:"datePublished"`
	Downloads     int64    `json:"downloads,omitempty"`
	Changelog     string   `json:"changelog"`
	FileName      string   `json:"fileName"`
	FileURL       string   `json:"fileUrl"`
	DownloadURL   string   `json:"downloadUrl"`
	FileSize      int64    `json:"fileSize"`
	SHA1          string   `json:"sha1"`
}

// PickInstallVersion обирає найновішу версію, дозволену каналом збірки (release, beta, alpha).
func PickInstallVersion(versions []Version, channel string) *Version {
	if channel != "release" && channel != "beta" && channel != "alpha" {
		return PickBest(versions)
	}
	var latest *Version
	for i := range versions {
		version := &versions[i]
		allowed := version.VersionType == "release" ||
			(version.VersionType == "beta" && channel != "release") ||
			(version.VersionType == "alpha" && channel == "alpha")
		if allowed && (latest == nil || version.DatePublished > latest.DatePublished) {
			latest = version
		}
	}
	return latest
}

// MatchesAny — чи збігається хоч одне значення з фільтром (без урахування регістру).
func MatchesAny(values, filters []string) bool {
	for _, value := range values {
		for _, filter := range filters {
			if strings.EqualFold(value, filter) {
				return true
			}
		}
	}
	return false
}

// PickBest обирає «найкращу» версію з відсортованого.
func PickBest(versions []Version) *Version {
	var beta, alpha *Version
	for i := range versions {
		switch versions[i].VersionType {
		case "release":
			return &versions[i]
		case "beta":
			if beta == nil {
				beta = &versions[i]
			}
		case "alpha":
			if alpha == nil {
				alpha = &versions[i]
			}
		}
	}
	if beta != nil {
		return beta
	}
	if alpha != nil {
		return alpha
	}
	if len(versions) > 0 {
		return &versions[0]
	}
	return nil
}

// EffectiveLoader — лоадер для фільтрації версій за типом контенту.
func EffectiveLoader(projectType, loader string) string {
	if !LoaderApplies(projectType) {
		return ""
	}
	if loader == "vanilla" || loader == "datapack" {
		return ""
	}
	return loader
}

// LoaderApplies — чи фільтрувати версії контенту за лоадером збірки.
func LoaderApplies(projectType string) bool {
	switch strings.ToLower(projectType) {
	case "mod", "modpack", "plugin":
		return true
	default:
		return false
	}
}

// ProjectTypeForDir повертає тип проєкту для теки контенту збірки.
func ProjectTypeForDir(contentDir string) string {
	switch contentDir {
	case "resourcepacks":
		return "resourcepack"
	case "shaderpacks":
		return "shader"
	case "datapacks":
		return "datapack"
	default:
		return "mod"
	}
}

// CurseForgeCategoryHeader — евристичний мапінг назви категорії CurseForge на header-групу Modrinth.
func CurseForgeCategoryHeader(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "optimiz"), strings.Contains(n, "performance"), strings.Contains(n, "lightweight"):
		return "performance-impact"
	case strings.Contains(n, "api"), strings.Contains(n, "library"), strings.Contains(n, "utility"),
		strings.Contains(n, "management"), strings.Contains(n, "server utility"),
		strings.Contains(n, "world gen"), strings.Contains(n, "worldgen"),
		strings.Contains(n, "storage"), strings.Contains(n, "food"), strings.Contains(n, "farming"):
		return "feature"
	case strings.Contains(n, "resolution"), strings.Contains(n, "8x"), strings.Contains(n, "16x"),
		strings.Contains(n, "32x"), strings.Contains(n, "64x"), strings.Contains(n, "128x"),
		strings.Contains(n, "256x"), strings.Contains(n, "512x"):
		return "resolutions"
	default:
		return "category"
	}
}

// CurseForgeLoaderSupported — чи шукати плагіни CurseForge для цього лоадера сервера.
func CurseForgeLoaderSupported(projectType, loader string) bool {
	if projectType != "plugin" {
		return true
	}
	switch strings.ToLower(loader) {
	case "", "bukkit", "spigot", "paper", "purpur":
		return true
	default:
		return false
	}
}

// ParseCategories розбирає кома-розділений список тегів-категорій («меблі,декор» → ["меблі", "декор"]).
func ParseCategories(categories string) []string {
	var cats []string
	for _, c := range strings.Split(categories, ",") {
		c = strings.TrimSpace(c)
		if c != "" {
			cats = append(cats, c)
		}
	}
	return cats
}

// ParseCategoryIDs розбирає кома-розділений список числових ID категорій CurseForge.
func ParseCategoryIDs(categoryIds string) []int {
	var ids []int
	for _, c := range strings.Split(categoryIds, ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if id, err := strconv.Atoi(c); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}
