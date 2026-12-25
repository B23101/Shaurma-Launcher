package launchermigrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// cfInstanceFile — файл опису збірки у її теці.
const cfInstanceFile = "minecraftinstance.json"

// cfInstanceJSON — потрібні поля minecraftinstance.json. Решта (список модів, маніфест) не потрібна:
// моди лежать у mods/ як звичайні jar і копіюються разом з рештою теки.
type cfInstanceJSON struct {
	Name        string `json:"name"`
	GameVersion string `json:"gameVersion"`
	BaseLoader  struct {
		Name             string `json:"name"`
		MinecraftVersion string `json:"minecraftVersion"`
		ForgeVersion     string `json:"forgeVersion"`
	} `json:"baseModLoader"`
	AllocatedMemory   int    `json:"allocatedMemory"`
	IsMemoryOverride  bool   `json:"isMemoryOverride"`
	JavaArgsOverride  string `json:"javaArgsOverride"`
	JavaPathOverride  string `json:"javaPathOverride"`
	ProfileImagePath  string `json:"profileImagePath"`
	IsVanilla         bool   `json:"isVanilla"`
	GameVersionNumber string `json:"gameVersionFlavor"`
}

// cfLoaderFromName розбирає baseModLoader.name: forge-47.2.0, fabric-0.15.7-1.20.1, neoforge-21.1.77, quilt-0.26.0-1.20.1.
func cfLoaderFromName(name, mc string) (loader, version string) {
	dash := strings.IndexByte(name, '-')
	if dash <= 0 {
		return "vanilla", ""
	}
	kind := strings.ToLower(name[:dash])
	version = name[dash+1:]
	switch kind {
	case "forge", "fabric", "quilt", "neoforge":
	default:
		return "vanilla", ""
	}
	// Fabric і Quilt дописують версію гри в кінець: 0.15.7-1.20.1 → 0.15.7
	if kind != "forge" && mc != "" && strings.HasSuffix(version, "-"+mc) {
		version = strings.TrimSuffix(version, "-"+mc)
	}
	// Старі Forge: 1.12.2-14.23.5.2860 → 14.23.5.2860
	if kind == "forge" && mc != "" && strings.HasPrefix(version, mc+"-") {
		version = strings.TrimPrefix(version, mc+"-")
	}
	return kind, version
}

// readCFInstance читає тека/minecraftinstance.json; ok=false, якщо це не збірка CurseForge або файл зіпсований.
func readCFInstance(dir string) (Pack, bool) {
	data, err := os.ReadFile(filepath.Join(dir, cfInstanceFile))
	if err != nil {
		return Pack{}, false
	}
	var j cfInstanceJSON
	if json.Unmarshal(data, &j) != nil {
		return Pack{}, false
	}
	mc := firstNonEmpty(j.BaseLoader.MinecraftVersion, j.GameVersion)
	loader, lv := cfLoaderFromName(j.BaseLoader.Name, mc)
	if loader == "forge" && lv == "" {
		lv = j.BaseLoader.ForgeVersion
	}
	id := filepath.Base(dir)
	p := Pack{
		Kind:          LauncherCurseForge,
		ID:            id,
		Name:          firstNonEmpty(j.Name, id),
		MCVersion:     mc,
		Loader:        loader,
		LoaderVersion: lv,
		GameDir:       dir, // збірка CurseForge: тека інстансу і є тека гри
		JvmArgs:       strings.TrimSpace(j.JavaArgsOverride),
		SizeBytes:     dirSize(dir),
	}
	if j.AllocatedMemory > 0 && (j.IsMemoryOverride || j.AllocatedMemory != 4096) {
		// 4096 — значення за замовчуванням самої програми, не вибір гравця
		p.MaxRAMMB = j.AllocatedMemory
	}
	if jp := strings.TrimSpace(j.JavaPathOverride); jp != "" && fileExists(jp) {
		p.JavaPath = filepath.Dir(filepath.Dir(jp))
		if !dirExists(p.JavaPath) {
			p.JavaPath = ""
		}
	}
	p.IconPath = findCFIcon(dir, j.ProfileImagePath)
	p.HasConfig = p.MaxRAMMB > 0 || p.JvmArgs != "" || p.JavaPath != ""
	return p, true
}

// findCFIcon шукає картинку збірки: profileImagePath з файлу, потім типові файли в теці.
func findCFIcon(dir, profileImagePath string) string {
	var cands []string
	if profileImagePath != "" {
		cands = append(cands, profileImagePath)
		cands = append(cands, filepath.Join(dir, filepath.Base(strings.ReplaceAll(profileImagePath, "\\", "/"))))
	}
	for _, n := range []string{"profile.png", "icon.png", "profileImage.png", "profileImage.jpg"} {
		cands = append(cands, filepath.Join(dir, n))
	}
	for _, c := range cands {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// scanCFInstancesDir додає всі збірки з теки Instances (кожна підтека з minecraftinstance.json).
func scanCFInstancesDir(root string) []Pack {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Pack
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if p, ok := readCFInstance(filepath.Join(root, e.Name())); ok {
			out = append(out, p)
		}
	}
	return out
}

var cfInstancesPathRE = regexp.MustCompile(`"((?:[A-Za-z]:)?[\\/][^"]*?[Ii]nstances)"`)

// cfInstanceRoots — теки зі збірками: стандартні теки, змінна середовища та
// нестандартна тека, яку гравець міг вказати в налаштуваннях програми (шукається у її файлах конфігу).
func cfInstanceRoots() []string {
	var roots []string
	if env := os.Getenv("CURSEFORGE_INSTANCES_DIR"); env != "" {
		roots = append(roots, env)
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		for _, rel := range []string{
			"curseforge/minecraft/Instances",
			"Documents/curseforge/minecraft/Instances",
			"OneDrive/Documents/curseforge/minecraft/Instances",
			"Documents/Curse/Minecraft/Instances", // старий Twitch / Overwolf
			".local/share/curseforge/minecraft/Instances",
		} {
			roots = append(roots, filepath.Join(home, filepath.FromSlash(rel)))
		}
		roots = append(roots, cfConfiguredRoots(filepath.Join(home, "curseforge", "minecraft", "Install"))...)
	}
	for _, base := range []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")} {
		if base != "" {
			for _, n := range []string{"CurseForge", "curseforge"} {
				roots = append(roots, cfConfiguredRoots(filepath.Join(base, n))...)
			}
		}
	}
	if runtime.GOOS == "darwin" && home != "" {
		roots = append(roots, filepath.Join(home, "Library", "Application Support", "curseforge", "minecraft", "Instances"))
	}
	return uniqueExistingDirs(roots)
}

// cfConfiguredRoots шукає у json-файлах теки конфігу CurseForge шлях, що закінчується на Instances.
func cfConfiguredRoots(configDir string) []string {
	if !dirExists(configDir) {
		return nil
	}
	var out []string
	filepath.WalkDir(configDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel, _ := filepath.Rel(configDir, path); strings.Count(filepath.ToSlash(rel), "/") >= 2 {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > 1<<20 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, m := range cfInstancesPathRE.FindAllStringSubmatch(string(data), -1) {
			var s string
			if json.Unmarshal([]byte(`"`+m[1]+`"`), &s) == nil && s != "" {
				out = append(out, s)
			}
		}
		return nil
	})
	return out
}

func uniqueExistingDirs(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range in {
		if d == "" || !dirExists(d) {
			continue
		}
		key := strings.ToLower(filepath.Clean(d))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

// scanCurseForge сканує збірки у стандартних (і налаштованих гравцем) теках.
func scanCurseForge() Launcher {
	l := Launcher{Kind: LauncherCurseForge, Name: "CurseForge", Packs: []Pack{}}
	roots := cfInstanceRoots()
	if len(roots) == 0 {
		return l
	}
	l.DataDir = roots[0]
	l.Found = true
	seen := map[string]bool{}
	for _, r := range roots {
		for _, p := range scanCFInstancesDir(r) {
			key := strings.ToLower(filepath.Clean(p.GameDir))
			if seen[key] {
				continue
			}
			seen[key] = true
			l.Packs = append(l.Packs, p)
		}
	}
	return l
}

// ScanFolder розпізнає збірки CurseForge у теці, яку вибрав гравець: це може бути сам інстанс,
// тека Instances з кількома збірками або тека curseforge/minecraft, що її містить.
func ScanFolder(dir string) Launcher {
	l := Launcher{Kind: LauncherCurseForge, Name: "CurseForge", DataDir: dir, Packs: []Pack{}}
	if dir == "" || !dirExists(dir) {
		return l
	}
	if p, ok := readCFInstance(dir); ok {
		l.Packs = append(l.Packs, p)
	} else {
		l.Packs = scanCFInstancesDir(dir)
		if len(l.Packs) == 0 {
			l.Packs = scanCFInstancesDir(filepath.Join(dir, "Instances"))
		}
		if len(l.Packs) == 0 {
			l.Packs = scanCFInstancesDir(filepath.Join(dir, "minecraft", "Instances"))
		}
	}
	l.Found = len(l.Packs) > 0
	if l.Packs == nil {
		l.Packs = []Pack{}
	}
	return l
}

// MergeFolder додає до результату сканування збірки з теки, яку вибрав гравець; формат визначається за її файлами.
// Збірки, що вже знайдені стандартним скануванням (та сама тека гри), не дублюються.
func MergeFolder(res *ScanResult, dir string) {
	mmcOne := func(d string) (Pack, bool) { return readMMCInstance(LauncherMultiMC, filepath.Dir(filepath.Dir(d)), d) }
	mmcMany := func(d string) []Pack { return scanMMCInstances(LauncherMultiMC, filepath.Dir(d), d) }
	found := []Launcher{
		ScanFolder(dir),
		scanFolderFor(LauncherMultiMC, "MultiMC", dir, mmcOne, mmcMany, mmcInstancesDir(dir, "multimc.cfg")),
		scanFolderFor(LauncherGDLauncher, "GDLauncher", dir, readGDLInstance, scanGDLInstances,
			filepath.Join(dir, "instances"), filepath.Join(dir, "data", "instances")),
	}
	for _, extra := range found {
		at := -1
		for i := range res.Launchers {
			if res.Launchers[i].Kind == extra.Kind {
				at = i
				break
			}
		}
		if at < 0 {
			res.Launchers = append(res.Launchers, Launcher{Kind: extra.Kind, Name: extra.Name, Packs: []Pack{}})
			at = len(res.Launchers) - 1
		}
		if !extra.Found {
			continue
		}
		l := &res.Launchers[at]
		if !l.Found {
			l.Found, l.DataDir = true, dir
		}
		addPacks(l, extra.Packs)
	}
	res.FoundLaunchers = 0
	for _, l := range res.Launchers {
		if l.Found {
			res.FoundLaunchers++
		}
	}
}

// uniquePackID розводить однакові назви тек у різних місцях.
func uniquePackID(id string, taken map[string]bool) string {
	base := id
	for n := 2; taken[id]; n++ {
		id = base + "~" + strconv.Itoa(n)
	}
	return id
}
