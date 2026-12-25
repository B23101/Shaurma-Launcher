// Package launchermigrate.
package launchermigrate

// LauncherKind — тип виявленого лаунчера.
type LauncherKind string

const (
	LauncherPrism      LauncherKind = "prism"
	LauncherModrinth   LauncherKind = "modrinth"
	LauncherCurseForge LauncherKind = "curseforge"
)

// DisplayName — людська назва лаунчера для UI.
func (k LauncherKind) DisplayName() string {
	switch k {
	case LauncherPrism:
		return "Prism Launcher"
	case LauncherModrinth:
		return "Modrinth App"
	case LauncherCurseForge:
		return "CurseForge"
	case LauncherMultiMC:
		return "MultiMC"
	case LauncherGDLauncher:
		return "GDLauncher"
	case LauncherATLauncher:
		return "ATLauncher"
	case LauncherFTB:
		return "FTB App"
	case LauncherTechnic:
		return "Technic Launcher"
	default:
		return string(k)
	}
}

// Pack — одна збірка, знайдена при скануванні.
type Pack struct {
	Kind            LauncherKind `json:"kind"`
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	MCVersion       string       `json:"mcVersion"`
	Loader          string       `json:"loader"`
	LoaderVersion   string       `json:"loaderVersion"`
	IconPath        string       `json:"iconPath,omitempty"`
	AlreadyImported bool         `json:"alreadyImported,omitempty"`
	GameDir         string       `json:"gameDir"`
	SizeBytes       int64        `json:"sizeBytes"`
	MaxRAMMB        int          `json:"maxRamMb,omitempty"`
	MinRAMMB        int          `json:"minRamMb,omitempty"`
	JavaPath        string       `json:"javaPath,omitempty"`
	JvmArgs         string       `json:"jvmArgs,omitempty"`
	HasConfig       bool         `json:"hasConfig"`
}

// Launcher — знайдений лаунчер зі списком його збірок.
type Launcher struct {
	Kind    LauncherKind `json:"kind"`
	Name    string       `json:"name"`
	DataDir string       `json:"dataDir"`
	Found   bool         `json:"found"`
	Packs   []Pack       `json:"packs"`
}

// ScanResult — результат сканування (для UI: перемикачі між лаунчерами).
type ScanResult struct {
	Launchers      []Launcher `json:"launchers"`
	FoundLaunchers int        `json:"foundLaunchers"`
}
