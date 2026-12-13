package launchermigrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Інші лаунчери, з яких можна перенести збірки.
const (
	LauncherATLauncher LauncherKind = "atlauncher"
	LauncherFTB        LauncherKind = "ftb"
	LauncherTechnic    LauncherKind = "technic"
)

func userConfigDir() string {
	d, _ := os.UserConfigDir() // Windows: %APPDATA%, Linux: ~/.config, macOS: ~/Library/Application Support
	return d
}

func homeDir() string {
	d, _ := os.UserHomeDir()
	return d
}

// pathsFor — кандидати теки даних лаунчера для поточної ОС (порожні пропускаються).
func pathsFor(windows, linux, darwin []string) []string {
	var in []string
	switch runtime.GOOS {
	case "windows":
		in = windows
	case "darwin":
		in = darwin
	default:
		in = linux
	}
	var out []string
	for _, p := range in {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func join(base string, parts ...string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

// normalizeLoader зводить назву лоадера іншого лаунчера до нашої (forge/neoforge/fabric/quilt/vanilla).
func normalizeLoader(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(n, "neoforge"):
		return "neoforge"
	case strings.Contains(n, "forge"):
		return "forge"
	case strings.Contains(n, "quilt"):
		return "quilt"
	case strings.Contains(n, "fabric"):
		return "fabric"
	default:
		return "vanilla"
	}
}

// stripMCPrefix прибирає префікс «<версія гри>-» з версії лоадера (напр. 1.20.1-47.2.0 → 47.2.0).
func stripMCPrefix(v, mc string) string {
	v = strings.TrimSpace(v)
	if mc != "" {
		v = strings.TrimPrefix(v, mc+"-")
		v = strings.TrimSuffix(v, "-"+mc)
	}
	return v
}

func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

func firstExistingFile(dir string, names ...string) string {
	for _, n := range names {
		if p := filepath.Join(dir, n); fileExists(p) {
			return p
		}
	}
	return ""
}

func sortPacks(ps []Pack) {
	sort.SliceStable(ps, func(i, j int) bool { return strings.ToLower(ps[i].Name) < strings.ToLower(ps[j].Name) })
}

// ---------- ATLauncher ----------

type atlInstanceJSON struct {
	ID           string `json:"id"`
	InheritsFrom string `json:"inheritsFrom"`
	Launcher     struct {
		Name          string `json:"name"`
		Pack          string `json:"pack"`
		LoaderVersion *struct {
			Version    string `json:"version"`
			RawVersion string `json:"rawVersion"`
			Type       string `json:"type"`
		} `json:"loaderVersion"`
		MaximumMemory  *int   `json:"maximumMemory"`
		JavaArguments  string `json:"javaArguments"`
		JavaPath       string `json:"javaPath"`
		MinecraftVerID string `json:"minecraftVersion"`
	} `json:"launcher"`
}

func atlauncherRoots() []string {
	return pathsFor(
		[]string{join(userConfigDir(), "ATLauncher"), join(homeDir(), "ATLauncher")},
		[]string{
			join(homeDir(), ".local", "share", "ATLauncher"),
			join(homeDir(), ".var", "app", "com.atlauncher.ATLauncher", "data", "ATLauncher"),
			join(homeDir(), "ATLauncher"),
		},
		[]string{join(userConfigDir(), "ATLauncher")},
	)
}

var mcVersionRE = regexp.MustCompile(`^(?:\d+\.\d+(?:\.\d+)?(?:-(?:pre|rc)\d+)?|\d\dw\d\d[a-z])$`)

func readATLInstance(dir string) (Pack, bool) {
	var j atlInstanceJSON
	if !readJSON(filepath.Join(dir, "instance.json"), &j) {
		return Pack{}, false
	}
	mc := ""
	for _, c := range []string{j.Launcher.MinecraftVerID, j.ID, j.InheritsFrom} {
		if mcVersionRE.MatchString(strings.TrimSpace(c)) {
			mc = strings.TrimSpace(c)
			break
		}
	}
	if mc == "" {
		return Pack{}, false
	}
	p := Pack{
		Kind:      LauncherATLauncher,
		ID:        filepath.Base(dir),
		Name:      firstNonEmpty(j.Launcher.Name, j.Launcher.Pack, filepath.Base(dir)),
		MCVersion: mc,
		Loader:    "vanilla",
		GameDir:   dir, // в ATLauncher тека інстансу і є тека гри
		JvmArgs:   strings.TrimSpace(j.Launcher.JavaArguments),
		SizeBytes: dirSize(dir),
	}
	if lv := j.Launcher.LoaderVersion; lv != nil {
		p.Loader = normalizeLoader(lv.Type)
		p.LoaderVersion = stripMCPrefix(firstNonEmpty(lv.Version, lv.RawVersion), mc)
	}
	if j.Launcher.MaximumMemory != nil && *j.Launcher.MaximumMemory > 0 {
		p.MaxRAMMB = *j.Launcher.MaximumMemory
	}
	p.IconPath = firstExistingFile(dir, "instance.png", "icon.png")
	p.HasConfig = p.MaxRAMMB > 0 || p.JvmArgs != ""
	return p, true
}

func scanATLauncher() Launcher {
	l := Launcher{Kind: LauncherATLauncher, Name: LauncherATLauncher.DisplayName(), Packs: []Pack{}}
	for _, root := range atlauncherRoots() {
		inst := filepath.Join(root, "instances")
		entries, err := os.ReadDir(inst)
		if err != nil {
			continue
		}
		if l.DataDir == "" {
			l.DataDir = root
		}
		l.Found = true
		for _, e := range entries {
			if e.IsDir() {
				if p, ok := readATLInstance(filepath.Join(inst, e.Name())); ok {
					l.Packs = append(l.Packs, p)
				}
			}
		}
	}
	sortPacks(l.Packs)
	return l
}

// ---------- FTB App ----------

type ftbInstanceJSON struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	McVersion string `json:"mcVersion"`
	ModLoader string `json:"modLoader"`
	JvmArgs   string `json:"jvmArgs"`
	Memory    int    `json:"memory"`
	MinMemory int    `json:"minMemory"`
	JrePath   string `json:"jrePath"`
}

func ftbRoots() []string {
	local := os.Getenv("LOCALAPPDATA")
	return pathsFor(
		[]string{join(local, ".ftba"), join(homeDir(), ".ftba")},
		[]string{join(homeDir(), ".ftba"), join(homeDir(), ".var", "app", "com.feed_the_beast.FTBApp", "data", ".ftba")},
		[]string{join(userConfigDir(), ".ftba"), join(homeDir(), ".ftba")},
	)
}

var ftbInstanceLocationRE = regexp.MustCompile(`"instanceLocation"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// ftbInstanceDirs — стандартна тека instances і нестандартна, вказана в налаштуваннях FTB App.
func ftbInstanceDirs(root string) []string {
	dirs := []string{filepath.Join(root, "instances")}
	for _, f := range []string{filepath.Join(root, "storage", "settings.json"), filepath.Join(root, "bin", "settings.json")} {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if m := ftbInstanceLocationRE.FindSubmatch(data); m != nil {
			var s string
			if json.Unmarshal([]byte(`"`+string(m[1])+`"`), &s) == nil && s != "" {
				dirs = append(dirs, s)
			}
		}
	}
	return uniqueExistingDirs(dirs)
}

// parseFTBModLoader розбирає modLoader FTB App («1.20.1-forge-47.2.0», «neoforge-21.1.77», «fabric-loader-0.15.11-1.20.1»).
func parseFTBModLoader(s, mc string) (loader, version string) {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return "vanilla", ""
	}
	loader = normalizeLoader(low)
	if loader == "vanilla" {
		return loader, ""
	}
	i := strings.Index(low, loader)
	rest := strings.TrimPrefix(s[i+len(loader):], "-loader")
	rest = strings.TrimPrefix(rest, "-")
	return loader, stripMCPrefix(rest, mc)
}

func readFTBInstance(dir string) (Pack, bool) {
	var j ftbInstanceJSON
	if !readJSON(filepath.Join(dir, "instance.json"), &j) || strings.TrimSpace(j.McVersion) == "" {
		return Pack{}, false
	}
	loader, lv := parseFTBModLoader(j.ModLoader, j.McVersion)
	p := Pack{
		Kind:          LauncherFTB,
		ID:            firstNonEmpty(j.UUID, filepath.Base(dir)),
		Name:          firstNonEmpty(j.Name, filepath.Base(dir)),
		MCVersion:     strings.TrimSpace(j.McVersion),
		Loader:        loader,
		LoaderVersion: lv,
		GameDir:       dir,
		JvmArgs:       strings.TrimSpace(j.JvmArgs),
		SizeBytes:     dirSize(dir),
	}
	if j.Memory > 0 {
		p.MaxRAMMB = j.Memory
	}
	if j.MinMemory > 0 && j.MinMemory <= p.MaxRAMMB {
		p.MinRAMMB = j.MinMemory
	}
	p.IconPath = firstExistingFile(dir, "folder.png", "folder.jpg", "icon.png")
	p.HasConfig = p.MaxRAMMB > 0 || p.JvmArgs != ""
	return p, true
}

func scanFTB() Launcher {
	l := Launcher{Kind: LauncherFTB, Name: LauncherFTB.DisplayName(), Packs: []Pack{}}
	seen := map[string]bool{}
	for _, root := range ftbRoots() {
		for _, inst := range ftbInstanceDirs(root) {
			entries, err := os.ReadDir(inst)
			if err != nil {
				continue
			}
			if l.DataDir == "" {
				l.DataDir = root
			}
			l.Found = true
			for _, e := range entries {
				dir := filepath.Join(inst, e.Name())
				key := strings.ToLower(filepath.Clean(dir))
				if !e.IsDir() || seen[key] {
					continue
				}
				if p, ok := readFTBInstance(dir); ok {
					seen[key] = true
					l.Packs = append(l.Packs, p)
				}
			}
		}
	}
	sortPacks(l.Packs)
	return l
}

// ---------- Technic Launcher ----------

func technicRoots() []string {
	return pathsFor(
		[]string{join(userConfigDir(), ".technic")},
		[]string{join(homeDir(), ".technic"), join(homeDir(), ".var", "app", "net.technicpack.TechnicLauncher", "data", ".technic")},
		[]string{join(userConfigDir(), "technic"), join(homeDir(), ".technic")},
	)
}

type technicInstalled struct {
	InstalledPacks map[string]struct {
		Name      string `json:"name"`
		Directory string `json:"directory"`
	} `json:"installedPacks"`
}

// technicVersionJSON — bin/version.json збірки Technic (формат version.json Mojang/лоадера).
type technicVersionJSON struct {
	ID           string `json:"id"`
	InheritsFrom string `json:"inheritsFrom"`
	Libraries    []struct {
		Name string `json:"name"`
	} `json:"libraries"`
}

var technicMCInIDRE = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)

// technicLoaderFromVersion визначає версію гри й лоадер з bin/version.json.
func technicLoaderFromVersion(v technicVersionJSON) (mc, loader, lv string) {
	mc = strings.TrimSpace(v.InheritsFrom)
	if mc == "" {
		if m := technicMCInIDRE.FindString(v.ID); m != "" {
			mc = m
		}
	}
	loader = "vanilla"
	for _, lib := range v.Libraries {
		parts := strings.Split(lib.Name, ":")
		if len(parts) < 3 {
			continue
		}
		group, art, ver := parts[0], parts[1], parts[2]
		switch {
		case group == "net.neoforged" && (art == "neoforge" || art == "forge"):
			return mc, "neoforge", stripMCPrefix(ver, mc)
		case group == "net.minecraftforge" && (art == "forge" || art == "minecraftforge"):
			return mc, "forge", stripMCPrefix(ver, mc)
		case group == "net.fabricmc" && art == "fabric-loader":
			return mc, "fabric", ver
		case group == "org.quiltmc" && art == "quilt-loader":
			return mc, "quilt", ver
		}
	}
	if low := strings.ToLower(v.ID); low != "" && loader == "vanilla" {
		if l := normalizeLoader(low); l != "vanilla" {
			loader = l
		}
	}
	return mc, loader, lv
}

func technicPrettyName(slug string) string {
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	if len(words) == 0 {
		return slug
	}
	return strings.Join(words, " ")
}

func readTechnicPack(root, slug, dir string) (Pack, bool) {
	var v technicVersionJSON
	if !readJSON(filepath.Join(dir, "bin", "version.json"), &v) {
		return Pack{}, false
	}
	mc, loader, lv := technicLoaderFromVersion(v)
	if mc == "" {
		return Pack{}, false
	}
	p := Pack{
		Kind:          LauncherTechnic,
		ID:            slug,
		Name:          technicPrettyName(slug),
		MCVersion:     mc,
		Loader:        loader,
		LoaderVersion: lv,
		GameDir:       dir,
		SizeBytes:     dirSize(dir),
	}
	p.IconPath = firstExistingFile(filepath.Join(root, "assets", "packs", slug), "icon.png", "logo.png")
	return p, true
}

func scanTechnic() Launcher {
	l := Launcher{Kind: LauncherTechnic, Name: LauncherTechnic.DisplayName(), Packs: []Pack{}}
	for _, root := range technicRoots() {
		modpacks := filepath.Join(root, "modpacks")
		if !dirExists(modpacks) {
			continue
		}
		if l.DataDir == "" {
			l.DataDir = root
		}
		l.Found = true
		dirs := map[string]string{} // slug → тека гри
		var inst technicInstalled
		if readJSON(filepath.Join(root, "installedPacks"), &inst) {
			for slug, ip := range inst.InstalledPacks {
				d := strings.ReplaceAll(ip.Directory, "%MODPACKS%", modpacks)
				d = filepath.FromSlash(strings.ReplaceAll(d, `\`, "/"))
				if d != "" && dirExists(d) {
					dirs[slug] = d
				}
			}
		}
		if entries, err := os.ReadDir(modpacks); err == nil {
			for _, e := range entries {
				if _, ok := dirs[e.Name()]; e.IsDir() && !ok {
					dirs[e.Name()] = filepath.Join(modpacks, e.Name())
				}
			}
		}
		for slug, dir := range dirs {
			if p, ok := readTechnicPack(root, slug, dir); ok {
				l.Packs = append(l.Packs, p)
			}
		}
	}
	sortPacks(l.Packs)
	return l
}
