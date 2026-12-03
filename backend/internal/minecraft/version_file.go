package minecraft

import (
	"time"
)

// VersionFile представляє version.json файл Minecraft.
type VersionFile struct {
	Order int

	Name string

	UID string

	Version string

	ID string `json:"id"`

	Type string `json:"type,omitempty"`

	MainClass string `json:"mainClass,omitempty"`

	AppletClass string `json:"appletClass,omitempty"`

	MinecraftArguments string `json:"minecraftArguments,omitempty"`

	Arguments *ArgumentsSection `json:"arguments,omitempty"`

	MinimumLauncherVersion int `json:"minimumLauncherVersion,omitempty"`

	ReleaseTime time.Time `json:"releaseTime,omitempty"`

	Time time.Time `json:"time,omitempty"`

	Assets string `json:"assets,omitempty"`

	AssetIndex *AssetIndexInfo `json:"assetIndex,omitempty"`

	JavaVersion *JavaVersionInfo `json:"javaVersion,omitempty"`

	CompatibleJavaMajors []int

	CompatibleJavaName string

	Downloads map[string]*MojangDownloadInfo `json:"downloads,omitempty"`

	Libraries []*Library `json:"libraries,omitempty"`

	NativeLibraries []*Library

	MavenFiles []*Library

	MainJar *Library

	JarMods []*Library

	InheritsFrom string `json:"inheritsFrom,omitempty"`

	Jar string `json:"jar,omitempty"`

	Traits []string

	Tweakers []string

	Agents []JavaAgent

	AddnJvmArguments []string

	Volatile bool

	Logging interface{} `json:"logging,omitempty"`
}

// ArgumentsSection - секція аргументів (новий формат MC >= 1.13).
type ArgumentsSection struct {
	Game []interface{} `json:"game,omitempty"`

	JVM []interface{} `json:"jvm,omitempty"`
}

// AssetIndexInfo - інформація про індекс ресурсів.
type AssetIndexInfo struct {
	ID        string `json:"id"`
	SHA1      string `json:"sha1"`
	Size      int64  `json:"size"`
	TotalSize int64  `json:"totalSize"`
	URL       string `json:"url"`
}

// JavaVersionInfo - інформація про необхідну Java.
type JavaVersionInfo struct {
	Component string `json:"component,omitempty"`

	MajorVersion int `json:"majorVersion,omitempty"`
}

// JavaAgent - Java агент (-javaagent:path=args).
type JavaAgent struct {
	Library  *Library
	Argument string
}

// NewVersionFile створює порожній VersionFile.
func NewVersionFile() *VersionFile {
	return &VersionFile{
		Downloads:            make(map[string]*MojangDownloadInfo),
		Libraries:            make([]*Library, 0),
		NativeLibraries:      make([]*Library, 0),
		MavenFiles:           make([]*Library, 0),
		JarMods:              make([]*Library, 0),
		Traits:               make([]string, 0),
		Tweakers:             make([]string, 0),
		Agents:               make([]JavaAgent, 0),
		AddnJvmArguments:     make([]string, 0),
		CompatibleJavaMajors: make([]int, 0),
	}
}

// GetMinecraftVersion повертає версію Minecraft.
func (vf *VersionFile) GetMinecraftVersion() string {
	if vf.Version != "" {
		return vf.Version
	}
	return vf.ID
}

// GetMainClass повертає головний клас для запуску.
func (vf *VersionFile) GetMainClass() string {
	return vf.MainClass
}

// GetMinecraftArguments повертає аргументи запуску.
func (vf *VersionFile) GetMinecraftArguments() string {
	return vf.MinecraftArguments
}

// HasInheritsFrom перевіряє чи є батьківська версія.
func (vf *VersionFile) HasInheritsFrom() bool {
	return vf.InheritsFrom != ""
}

// GetJarID повертає ID JAR файлу.
func (vf *VersionFile) GetJarID() string {
	if vf.Jar != "" {
		return vf.Jar
	}
	if vf.InheritsFrom != "" {
		return vf.InheritsFrom
	}
	return vf.ID
}

// IsMinecraftComponent перевіряє чи це vanilla Minecraft компонент.
func (vf *VersionFile) IsMinecraftComponent() bool {
	return vf.UID == "net.minecraft"
}

// GetCompatibleJavaMajors повертає список сумісних Java версій.
func (vf *VersionFile) GetCompatibleJavaMajors() []int {
	if vf.JavaVersion != nil && vf.JavaVersion.MajorVersion > 0 {
		return []int{vf.JavaVersion.MajorVersion}
	}

	return vf.CompatibleJavaMajors
}

// GetJavaVersionComponent повертає назву Java компонента.
func (vf *VersionFile) GetJavaVersionComponent() string {
	if vf.JavaVersion != nil {
		return vf.JavaVersion.Component
	}
	return ""
}

// AddLibrary додає бібліотеку до відповідного списку.
func (vf *VersionFile) AddLibrary(lib *Library) {
	if lib.IsNative() {
		vf.NativeLibraries = append(vf.NativeLibraries, lib)
	} else {
		vf.Libraries = append(vf.Libraries, lib)
	}
}

// AddTweaker додає tweaker клас (з дедуплікацією).
func (vf *VersionFile) AddTweaker(tweaker string) {
	for _, t := range vf.Tweakers {
		if t == tweaker {
			return
		}
	}
	vf.Tweakers = append(vf.Tweakers, tweaker)
}

// AddTrait додає trait (з дедуплікацією).
func (vf *VersionFile) AddTrait(trait string) {
	for _, t := range vf.Traits {
		if t == trait {
			return
		}
	}
	vf.Traits = append(vf.Traits, trait)
}

// HasTrait перевіряє наявність trait.
func (vf *VersionFile) HasTrait(trait string) bool {
	for _, t := range vf.Traits {
		if t == trait {
			return true
		}
	}
	return false
}
