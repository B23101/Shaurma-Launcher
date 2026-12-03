package shaurmpack

const (
	FormatVersion = 1

	FileExtension = ".shaurmpack"

	ManifestFile = "manifest.json"

	OverridesDir = "overrides/"

	BundledDir = "bundled/"

	MetadataDir = "metadata/"
)

// Manifest — головний маніфест .shaurmpack файлу.
type Manifest struct {
	Version int `json:"version"`

	PackID      string   `json:"packId"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	VersionID   string   `json:"versionId"`
	Authors     []string `json:"authors,omitempty"`
	License     string   `json:"license,omitempty"`
	Changelog   string   `json:"changelog,omitempty"`
	ProjectURL  string   `json:"projectUrl,omitempty"`
	Icon        string   `json:"icon,omitempty"`

	GameVersion   string `json:"gameVersion"`
	Loader        string `json:"loader"`
	LoaderVersion string `json:"loaderVersion,omitempty"`

	Color string `json:"color,omitempty"`

	Files         []PackFile `json:"files"`
	OverrideCount int        `json:"overrideCount"`
	BundledCount  int        `json:"bundledCount"`
	ResolvedCount int        `json:"resolvedCount,omitempty"`

	Launcher  LauncherMeta `json:"launcher"`
	CreatedAt string       `json:"createdAt"`
}

// LauncherMeta — інформація про лаунчер що створив пак.
type LauncherMeta struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Build   int    `json:"build,omitempty"`
}

// PackFile — опис одного файлу в збірці.
type PackFile struct {
	Path string `json:"path"`

	Hash string `json:"hash"`

	Size int64 `json:"size"`

	CurseForge *CurseForgeSource `json:"curseforge,omitempty"`

	Modrinth *ModrinthSource `json:"modrinth,omitempty"`

	Bundled bool `json:"bundled,omitempty"`

	FileType FileType `json:"fileType"`
}

// FileType — тип файлу для правильного розпаковування.
type FileType string

const (
	FileTypeMod          FileType = "mod"
	FileTypeResourcePack FileType = "resourcepack"
	FileTypeShaderPack   FileType = "shaderpack"
	FileTypeConfig       FileType = "config"
	FileTypeOther        FileType = "other"
)

// CurseForgeSource — джерело файлу на CurseForge.
type CurseForgeSource struct {
	ProjectID   int    `json:"projectId"`
	FileID      int    `json:"fileId"`
	FileName    string `json:"fileName"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	Required    bool   `json:"required"`

	Blocked bool `json:"blocked,omitempty"`
}

// ModrinthSource — джерело файлу на Modrinth.
type ModrinthSource struct {
	ProjectID   string `json:"projectId"`
	VersionID   string `json:"versionId"`
	FileName    string `json:"fileName"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	Required    bool   `json:"required"`
}

// Personalization — налаштування персоналізації збірки.
type Personalization struct {
	WelcomeMessage string `json:"welcomeMessage,omitempty"`

	BannerURL string `json:"bannerUrl,omitempty"`

	Tags []string `json:"tags,omitempty"`

	MinLauncherVersion string `json:"minLauncherVersion,omitempty"`
}

// InstalledInfo — зберігається в instance.json для відстеження зв'язку між встановленою збіркою та .shaurmpack файлом.
type InstalledInfo struct {
	SourcePackID  string `json:"sourcePackId"`
	SourceVersion string `json:"sourceVersion"`
	InstalledAt   string `json:"installedAt"`
	SourceHash    string `json:"sourceHash"`
}
