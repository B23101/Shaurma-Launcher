package launchermigrate

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// mmcComponent — один компонент у mmc-pack.json (uid + version).
type mmcComponent struct {
	UID     string `json:"uid"`
	Version string `json:"version"`
}

type mmcPackJSON struct {
	FormatVersion int            `json:"formatVersion"`
	Components    []mmcComponent `json:"components"`
}

// prismInstanceCfg — розібраний instance.cfg (INI).
type prismInstanceCfg struct {
	Name          string
	IconKey       string
	JavaPath      string
	JvmArgs       string
	MaxMemAllocMB int
	MinMemAllocMB int
	WindowWidth   int
	WindowHeight  int
}

// parseINI — мінімалістичний INI-парсер (секції [..], key=value, коментарі # і ;).
func parseINI(data string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		out[strings.ToLower(key)] = val
	}
	return out
}

// parsePrismInstanceCfg розбирає instance.cfg інстансу Prism.
func parsePrismInstanceCfg(data string) prismInstanceCfg {
	kv := parseINI(data)
	var cfg prismInstanceCfg
	cfg.Name = kv["name"]
	cfg.IconKey = kv["iconkey"]
	cfg.JavaPath = kv["javapath"]
	cfg.JvmArgs = kv["jvmargs"]
	cfg.MaxMemAllocMB = atoiSafe(kv["maxmemalloc"])
	cfg.MinMemAllocMB = atoiSafe(kv["minmemalloc"])
	cfg.WindowWidth = atoiSafe(kv["windowwidth"])
	cfg.WindowHeight = atoiSafe(kv["windowheight"])
	return cfg
}

func atoiSafe(s string) int {
	if s == "" {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// prismDataDir визначає теку даних Prism Launcher так само.
func prismDataDir() string {
	if env := os.Getenv("PRISMLAUNCHER_DATA_DIR"); env != "" {
		return env
	}
	if dir := prismPortableDataDir(); dir != "" {
		return dir
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		return filepath.Join(appdata, "PrismLauncher")
	}
	return ""
}

// prismPortableDataDir шукає portable-установку Prism.
func prismPortableDataDir() string {
	exeDirs := map[string]bool{}
	for _, dir := range knownShortcutDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".lnk") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil || len(data) > 1<<20 {
				continue
			}
			s := strings.ToLower(string(data))
			idx := strings.Index(s, "prismlauncher.exe")
			if idx < 0 {
				continue
			}
			start := idx
			for start > 0 {
				if start >= 2 && s[start-1] == ':' && s[start] == '\\' {
					if (s[start-2] >= 'a' && s[start-2] <= 'z') || (s[start-2] >= '0' && s[start-2] <= '9') {
						start -= 2
						break
					}
				}
				if s[start-1] < 0x20 || s[start-1] == 0x7f {
					break
				}
				start--
			}
			exePath := string(data[start : idx+len("PrismLauncher.exe")])
			if strings.ContainsAny(exePath, ":\\/") {
				exeDirs[filepath.Dir(exePath)] = true
			}
		}
	}
	for exeDir := range exeDirs {
		if dirExists(filepath.Join(exeDir, "UserData")) {
			return filepath.Join(exeDir, "UserData")
		}
		if fileExists(filepath.Join(exeDir, "portable.txt")) {
			return exeDir
		}
	}
	return ""
}

// knownShortcutDirs — стандартні теки Windows з ярликами (Робочий стіл + меню «Пуск» користувача).
func knownShortcutDirs() []string {
	var out []string
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		out = append(out, filepath.Join(appdata, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	if userprofile := os.Getenv("USERPROFILE"); userprofile != "" {
		out = append(out, filepath.Join(userprofile, "Desktop"))
		out = append(out, filepath.Join(userprofile, "OneDrive", "Desktop"))
	}
	return out
}

// scanPrism сканує Prism Launcher у стандартній теці даних.
func scanPrism() Launcher {
	l := Launcher{Kind: LauncherPrism, Name: "Prism Launcher", Packs: []Pack{}}
	dir := prismDataDir()
	if dir == "" || !dirExists(dir) {
		l.DataDir = dir
		return l
	}
	l.DataDir = dir
	l.Found = true

	instancesDir := filepath.Join(dir, "instances")
	entries, err := os.ReadDir(instancesDir)
	if err != nil {
		return l
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		instDir := filepath.Join(instancesDir, e.Name())
		packPath := filepath.Join(instDir, "mmc-pack.json")
		cfgPath := filepath.Join(instDir, "instance.cfg")
		packData, err := os.ReadFile(packPath)
		if err != nil {
			continue
		}
		cfgData, err := os.ReadFile(cfgPath)
		if err != nil {
			continue
		}
		var mj mmcPackJSON
		if json.Unmarshal(packData, &mj) != nil || len(mj.Components) == 0 {
			continue
		}
		cfg := parsePrismInstanceCfg(string(cfgData))

		gameDir := filepath.Join(instDir, ".minecraft")
		if !dirExists(gameDir) {
			alt := filepath.Join(instDir, "minecraft")
			if dirExists(alt) {
				gameDir = alt
			} else {
				continue
			}
		}

		p := Pack{
			Kind:      LauncherPrism,
			ID:        e.Name(),
			Name:      firstNonEmpty(cfg.Name, e.Name()),
			GameDir:   gameDir,
			JavaPath:  cfg.JavaPath,
			JvmArgs:   cfg.JvmArgs,
			MaxRAMMB:  cfg.MaxMemAllocMB,
			MinRAMMB:  cfg.MinMemAllocMB,
			HasConfig: cfg.JavaPath != "" || cfg.JvmArgs != "" || cfg.MaxMemAllocMB > 0 || cfg.MinMemAllocMB > 0,
			SizeBytes: dirSize(gameDir),
			Loader:    "vanilla",
			MCVersion: "",
			IconPath:  "",
		}
		for _, c := range mj.Components {
			switch c.UID {
			case "net.minecraft":
				p.MCVersion = c.Version
			case "net.fabricmc.fabric-loader":
				p.Loader, p.LoaderVersion = "fabric", c.Version
			case "net.minecraftforge":
				p.Loader, p.LoaderVersion = "forge", c.Version
			case "net.neoforged":
				p.Loader, p.LoaderVersion = "neoforge", c.Version
			case "org.quiltmc.quilt-loader":
				p.Loader, p.LoaderVersion = "quilt", c.Version
			}
		}
		if cfg.IconKey != "" {
			if icon := findPrismIcon(dir, cfg.IconKey); icon != "" {
				p.IconPath = icon
			}
		}
		l.Packs = append(l.Packs, p)
	}
	return l
}

// findPrismIcon шукає файл іконки за iconKey у теці icons/ даних Prism.
func findPrismIcon(dataDir, iconKey string) string {
	if iconKey == "" {
		return ""
	}
	iconsDir := filepath.Join(dataDir, "icons")
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp"} {
		cand := filepath.Join(iconsDir, iconKey+ext)
		if fileExists(cand) {
			return cand
		}
	}
	if strings.Contains(iconKey, ".") {
		cand := filepath.Join(iconsDir, iconKey)
		if fileExists(cand) && strings.HasPrefix(strings.ToLower(cand), strings.ToLower(filepath.Join(iconsDir, iconKey))) {
			return cand
		}
	}
	return ""
}
