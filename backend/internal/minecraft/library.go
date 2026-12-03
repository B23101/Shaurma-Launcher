package minecraft

import (
	"strings"
)

// Library представляє бібліотеку Minecraft з version.json.
type Library struct {
	Name *GradleSpecifier

	RepositoryURL string

	AbsoluteURL string

	Filename string

	Hint string

	StoragePrefix string

	HasExcludes bool

	ExtractExcludes []string

	NativeClassifiers map[string]string

	Rules []Rule

	MojangDownloads *MojangLibraryDownloadInfo
}

// MojangLibraryDownloadInfo - інформація про завантаження бібліотеки.
type MojangLibraryDownloadInfo struct {
	Artifact *MojangDownloadInfo `json:"artifact,omitempty"`

	Classifiers map[string]*MojangDownloadInfo `json:"classifiers,omitempty"`
}

// MojangDownloadInfo - інформація про один файл для завантаження.
type MojangDownloadInfo struct {
	URL  string `json:"url"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
	Path string `json:"path,omitempty"`
}

// NewLibrary створює бібліотеку з Maven координат.
func NewLibrary(name string) *Library {
	return &Library{
		Name:              ParseGradleSpecifier(name),
		StoragePrefix:     "libraries/",
		NativeClassifiers: make(map[string]string),
	}
}

// IsActive перевіряє чи бібліотека активна для даного RuntimeContext.
func (lib *Library) IsActive(ctx *RuntimeContext) bool {
	result := ApplyRules(lib.Rules, ctx)
	if !result {
		return false
	}

	if lib.IsNative() {
		classifier := lib.GetCompatibleNative(ctx)
		if classifier == "" {
			return false
		}
	}

	return true
}

// IsNative перевіряє чи це нативна бібліотека.
func (lib *Library) IsNative() bool {
	return len(lib.NativeClassifiers) > 0
}

// IsLocal перевіряє чи бібліотека локальна (не завантажувати).
func (lib *Library) IsLocal() bool {
	return lib.Hint == "local"
}

// IsAlwaysStale перевіряє чи завжди перекачувати.
func (lib *Library) IsAlwaysStale() bool {
	return lib.Hint == "always-stale"
}

// GetCompatibleNative повертає classifier для поточної платформи.
func (lib *Library) GetCompatibleNative(ctx *RuntimeContext) string {
	classifier := ctx.GetClassifier()
	if native, ok := lib.NativeClassifiers[classifier]; ok {
		return native
	}

	if ctx.IsLegacyArch() {
		if native, ok := lib.NativeClassifiers[ctx.System]; ok {
			return native
		}
	}

	return ""
}

// StorageSuffix повертає шлях для збереження файлу.
func (lib *Library) StorageSuffix(ctx *RuntimeContext) string {
	if !lib.IsNative() {
		return lib.Name.ToPath(lib.Filename)
	}

	classifier := lib.GetCompatibleNative(ctx)
	if classifier == "" {
		spec := *lib.Name
		spec.SetClassifier("INVALID")
		return spec.ToPath(lib.Filename)
	}

	spec := *lib.Name
	spec.SetClassifier(classifier)
	return spec.ToPath(lib.Filename)
}

// GetFileName повертає ім'я файлу.
func (lib *Library) GetFileName(ctx *RuntimeContext) string {
	if lib.Filename != "" {
		return lib.Filename
	}

	if !lib.IsNative() {
		return lib.Name.GetFileName()
	}

	classifier := lib.GetCompatibleNative(ctx)
	spec := *lib.Name
	spec.SetClassifier(classifier)
	return spec.GetFileName()
}

// ActualPath повертає повний шлях до файлу.
func (lib *Library) ActualPath(ctx *RuntimeContext, basePath string) string {
	suffix := lib.StorageSuffix(ctx)
	return basePath + "/" + lib.StoragePrefix + suffix
}

// GetApplicableFiles повертає списки файлів для classpath.
func (lib *Library) GetApplicableFiles(
	ctx *RuntimeContext,
	basePath string,
) (jar, native, native32, native64 []string) {
	rawStorage := lib.StorageSuffix(ctx)

	if lib.IsNative() {
		if strings.Contains(rawStorage, "${arch}") {
			path32 := strings.ReplaceAll(rawStorage, "${arch}", "32")
			path64 := strings.ReplaceAll(rawStorage, "${arch}", "64")
			native32 = append(native32, lib.actualPathRaw(basePath, path32))
			native64 = append(native64, lib.actualPathRaw(basePath, path64))
		} else {
			native = append(native, lib.actualPathRaw(basePath, rawStorage))
		}
	} else {
		jar = append(jar, lib.actualPathRaw(basePath, rawStorage))
	}

	return
}

func (lib *Library) actualPathRaw(basePath, suffix string) string {
	return basePath + "/" + lib.StoragePrefix + suffix
}

// RawName повертає базову назву (group:artifact) для дедуплікації.
func (lib *Library) RawName() string {
	return lib.Name.GetArtifactBase()
}

// GetDownloadURL формує URL для завантаження.
func (lib *Library) GetDownloadURL(ctx *RuntimeContext) (url, sha1 string) {
	suffix := lib.StorageSuffix(ctx)

	if lib.MojangDownloads != nil {
		if lib.IsNative() {
			classifier := lib.GetCompatibleNative(ctx)
			if info, ok := lib.MojangDownloads.Classifiers[classifier]; ok {
				return info.URL, info.SHA1
			}
		} else {
			if lib.MojangDownloads.Artifact != nil {
				return lib.MojangDownloads.Artifact.URL, lib.MojangDownloads.Artifact.SHA1
			}
		}
	}

	if lib.AbsoluteURL != "" {
		return lib.AbsoluteURL, ""
	}

	if lib.RepositoryURL != "" {
		return strings.TrimSuffix(lib.RepositoryURL, "/") + "/" + suffix, ""
	}

	return "https://repo1.maven.org/maven2/" + suffix, ""
}

// String повертає текстове представлення.
func (lib *Library) String() string {
	if lib.Name != nil {
		return lib.Name.Serialize()
	}
	return "<invalid library>"
}

// LimitedCopy створює копію бібліотеки для дедуплікації.
func (lib *Library) LimitedCopy() *Library {
	copy := &Library{
		Name:              lib.Name,
		RepositoryURL:     lib.RepositoryURL,
		AbsoluteURL:       lib.AbsoluteURL,
		Filename:          lib.Filename,
		Hint:              lib.Hint,
		StoragePrefix:     lib.StoragePrefix,
		HasExcludes:       lib.HasExcludes,
		ExtractExcludes:   lib.ExtractExcludes,
		NativeClassifiers: make(map[string]string),
		Rules:             lib.Rules,
		MojangDownloads:   lib.MojangDownloads,
	}

	for k, v := range lib.NativeClassifiers {
		copy.NativeClassifiers[k] = v
	}

	return copy
}

// CompareVersion порівнює версії з іншою бібліотекою.
func (lib *Library) CompareVersion(other *Library) bool {
	return lib.Name.CompareVersion(other.Name) > 0
}
