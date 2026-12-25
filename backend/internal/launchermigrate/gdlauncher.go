package launchermigrate

import (
	"os"
	"path/filepath"
	"strings"
)

// Збірки двох форматів: з config.json і з instance.json.
const LauncherGDLauncher LauncherKind = "gdlauncher"

// gdlLegacyConfig — config.json збірки; тека збірки і є текою гри.
type gdlLegacyConfig struct {
	Loader struct {
		LoaderType    string `json:"loaderType"`
		LoaderVersion string `json:"loaderVersion"`
		MCVersion     string `json:"mcVersion"`
		SourceName    string `json:"sourceName"`
	} `json:"loader"`
	JavaMemory int    `json:"javaMemory"`
	JavaArgs   string `json:"javaArgs"`
	Background string `json:"background"`
}

// gdlCarbonConfig — instance.json збірки; гра лежить у підтеці instance.
type gdlCarbonConfig struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
	Game struct {
		Version struct {
			Release    string `json:"release"`
			Modloaders []struct {
				Type    string `json:"type"`
				Version string `json:"version"`
			} `json:"modloaders"`
		} `json:"version"`
		ExtraJavaArgs string `json:"extra_java_args"`
		Memory        *struct {
			Min int `json:"min_mb"`
			Max int `json:"max_mb"`
		} `json:"memory"`
	} `json:"game_configuration"`
}

func readGDLInstance(dir string) (Pack, bool) {
	id := filepath.Base(dir)
	p := Pack{Kind: LauncherGDLauncher, ID: id, Loader: "vanilla"}
	var carbon gdlCarbonConfig
	var legacy gdlLegacyConfig
	switch {
	case readJSON(filepath.Join(dir, "instance.json"), &carbon) && carbon.Game.Version.Release != "":
		p.Name = firstNonEmpty(carbon.Name, id)
		p.MCVersion = carbon.Game.Version.Release
		if ml := carbon.Game.Version.Modloaders; len(ml) > 0 {
			p.Loader = normalizeLoader(ml[0].Type)
			p.LoaderVersion = stripMCPrefix(ml[0].Version, p.MCVersion)
		}
		p.JvmArgs = carbon.Game.ExtraJavaArgs
		if m := carbon.Game.Memory; m != nil {
			p.MinRAMMB, p.MaxRAMMB = m.Min, m.Max
		}
		p.GameDir = filepath.Join(dir, "instance")
		if carbon.Icon != "" && filepath.Base(carbon.Icon) == carbon.Icon {
			p.IconPath = firstExistingFile(dir, carbon.Icon)
		}
	case readJSON(filepath.Join(dir, "config.json"), &legacy) && legacy.Loader.MCVersion != "":
		p.Name = firstNonEmpty(legacy.Loader.SourceName, id)
		p.MCVersion = legacy.Loader.MCVersion
		p.Loader = normalizeLoader(legacy.Loader.LoaderType)
		p.LoaderVersion = stripMCPrefix(legacy.Loader.LoaderVersion, p.MCVersion)
		p.JvmArgs, p.MaxRAMMB = legacy.JavaArgs, legacy.JavaMemory
		p.GameDir = dir
		if legacy.Background != "" && filepath.Base(legacy.Background) == legacy.Background {
			p.IconPath = firstExistingFile(dir, legacy.Background)
		}
	default:
		return Pack{}, false
	}
	if p.Loader == "vanilla" {
		p.LoaderVersion = ""
	}
	if !dirExists(p.GameDir) {
		return Pack{}, false
	}
	p.HasConfig = p.JvmArgs != "" || p.MaxRAMMB > 0 || p.MinRAMMB > 0
	p.SizeBytes = dirSize(p.GameDir)
	return p, true
}

func scanGDLInstances(instancesDir string) []Pack {
	packs := []Pack{}
	entries, err := os.ReadDir(instancesDir)
	if err != nil {
		return packs
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if p, ok := readGDLInstance(filepath.Join(instancesDir, e.Name())); ok {
			packs = append(packs, p)
		}
	}
	return packs
}

// gdlInstanceDirs — теки збірок обох форматів, зокрема перенесені користувачем.
func gdlInstanceDirs() []string {
	local := join(homeDir(), ".local", "share")
	carbon := pathsFor([]string{join(userConfigDir(), "gdlauncher_carbon")}, []string{join(local, "gdlauncher_carbon"), join(userConfigDir(), "gdlauncher_carbon")},
		[]string{join(userConfigDir(), "gdlauncher_carbon")})
	legacy := pathsFor([]string{join(userConfigDir(), "gdlauncher_next")}, []string{join(userConfigDir(), "gdlauncher_next"), join(local, "gdlauncher_next")},
		[]string{join(userConfigDir(), "gdlauncher_next")})
	var out []string
	for _, root := range carbon {
		out = append(out, filepath.Join(root, "data", "instances"))
		if data, err := os.ReadFile(filepath.Join(root, "runtime_path_override")); err == nil {
			if dir := strings.TrimSpace(string(data)); filepath.IsAbs(dir) {
				out = append(out, filepath.Join(dir, "instances"))
			}
		}
	}
	for _, root := range legacy {
		out = append(out, filepath.Join(root, "instances"))
		if data, err := os.ReadFile(filepath.Join(root, "override.data")); err == nil {
			if dir := strings.TrimSpace(string(data)); filepath.IsAbs(dir) {
				out = append(out, filepath.Join(dir, "instances"))
			}
		}
	}
	return uniqueExistingDirs(out)
}

func scanGDLauncher() Launcher {
	l := Launcher{Kind: LauncherGDLauncher, Name: "GDLauncher", Packs: []Pack{}}
	for _, dir := range gdlInstanceDirs() {
		if !l.Found {
			l.Found, l.DataDir = true, filepath.Dir(dir)
		}
		addPacks(&l, scanGDLInstances(dir))
	}
	sortPacks(l.Packs)
	return l
}

// scanFolderFor шукає збірки в теці, яку вибрав гравець: сама збірка, тека збірок або тека лаунчера.
func scanFolderFor(kind LauncherKind, name, dir string, one func(string) (Pack, bool), many func(string) []Pack, subdirs ...string) Launcher {
	l := Launcher{Kind: kind, Name: name, DataDir: dir, Packs: []Pack{}}
	if dir == "" || !dirExists(dir) {
		return l
	}
	if p, ok := one(dir); ok {
		l.Packs = append(l.Packs, p)
	} else {
		for _, d := range append([]string{dir}, subdirs...) {
			if l.Packs = many(d); len(l.Packs) > 0 {
				break
			}
		}
	}
	l.Found = len(l.Packs) > 0
	return l
}

// addPacks додає збірки до лаунчера: та сама тека гри не дублюється, однакові ID розводяться.
func addPacks(l *Launcher, extra []Pack) {
	ids, dirs := map[string]bool{}, map[string]bool{}
	key := func(p Pack) string { return strings.ToLower(filepath.Clean(p.GameDir)) }
	for _, p := range l.Packs {
		ids[p.ID], dirs[key(p)] = true, true
	}
	for _, p := range extra {
		if dirs[key(p)] {
			continue
		}
		dirs[key(p)] = true
		p.ID = uniquePackID(p.ID, ids)
		ids[p.ID] = true
		l.Packs = append(l.Packs, p)
	}
}
