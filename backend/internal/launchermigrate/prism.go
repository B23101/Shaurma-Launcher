package launchermigrate

import (
	"bufio"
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

// Розібраний instance.cfg (INI).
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

// Розбирає instance.cfg збірки.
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

// Визначає теку даних: змінна середовища, портативна установка, стандартні місця.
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

// exeDirsFromShortcuts — теки програми exeName (малими літерами), на які ведуть ярлики стільниці й меню «Пуск».
func exeDirsFromShortcuts(exeName string) map[string]bool {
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
			idx := strings.Index(s, exeName)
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
			exePath := string(data[start : idx+len(exeName)])
			if strings.ContainsAny(exePath, ":\\/") {
				exeDirs[filepath.Dir(exePath)] = true
			}
		}
	}
	return exeDirs
}

// Шукає портативну установку за ярликами.
func prismPortableDataDir() string {
	exeDirs := exeDirsFromShortcuts("prismlauncher.exe")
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

// Сканує збірки в теці даних.
func scanPrism() Launcher {
	l := Launcher{Kind: LauncherPrism, Name: "Prism Launcher", Packs: []Pack{}}
	dir := prismDataDir()
	if dir == "" || !dirExists(dir) {
		l.DataDir = dir
		return l
	}
	l.DataDir = dir
	l.Found = true

	l.Packs = scanMMCInstances(LauncherPrism, dir, mmcInstancesDir(dir, "prismlauncher.cfg"))
	return l
}

// Шукає файл іконки за iconKey у теці icons/.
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
