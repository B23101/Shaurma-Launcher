package launchermigrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Збірки з mmc-pack.json та instance.cfg.
const LauncherMultiMC LauncherKind = "multimc"

// readMMCInstance читає збірку з mmc-pack.json та instance.cfg. iconsRoot — тека, де лежить icons/.
func readMMCInstance(kind LauncherKind, iconsRoot, instDir string) (Pack, bool) {
	cfgData, err := os.ReadFile(filepath.Join(instDir, "instance.cfg"))
	if err != nil {
		return Pack{}, false
	}
	cfg := parsePrismInstanceCfg(string(cfgData))
	id := filepath.Base(instDir)
	p := Pack{Kind: kind, ID: id, Name: firstNonEmpty(cfg.Name, id), Loader: "vanilla",
		JavaPath: cfg.JavaPath, JvmArgs: cfg.JvmArgs, MaxRAMMB: cfg.MaxMemAllocMB, MinRAMMB: cfg.MinMemAllocMB,
		HasConfig: cfg.JavaPath != "" || cfg.JvmArgs != "" || cfg.MaxMemAllocMB > 0 || cfg.MinMemAllocMB > 0}

	var mj mmcPackJSON
	if data, err := os.ReadFile(filepath.Join(instDir, "mmc-pack.json")); err == nil {
		if json.Unmarshal(data, &mj) != nil || len(mj.Components) == 0 {
			return Pack{}, false
		}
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
	if len(mj.Components) == 0 { // немає mmc-pack.json: версії записані в instance.cfg
		kv := parseINI(string(cfgData))
		p.MCVersion = kv["intendedversion"]
		if fv := kv["forgeversion"]; fv != "" {
			p.Loader, p.LoaderVersion = "forge", stripMCPrefix(fv, p.MCVersion)
		}
		if p.MCVersion == "" {
			return Pack{}, false
		}
	}

	p.GameDir = filepath.Join(instDir, ".minecraft")
	if !dirExists(p.GameDir) {
		if p.GameDir = filepath.Join(instDir, "minecraft"); !dirExists(p.GameDir) {
			return Pack{}, false
		}
	}
	p.SizeBytes = dirSize(p.GameDir)
	if iconsRoot != "" {
		p.IconPath = findPrismIcon(iconsRoot, cfg.IconKey)
	}
	return p, true
}

func scanMMCInstances(kind LauncherKind, iconsRoot, instancesDir string) []Pack {
	packs := []Pack{}
	entries, err := os.ReadDir(instancesDir)
	if err != nil {
		return packs
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if p, ok := readMMCInstance(kind, iconsRoot, filepath.Join(instancesDir, e.Name())); ok {
			packs = append(packs, p)
		}
	}
	return packs
}

// mmcInstancesDir — тека збірок: стандартна або вказана в налаштуваннях лаунчера (InstanceDir).
func mmcInstancesDir(dataDir, cfgName string) string {
	dir := "instances"
	if data, err := os.ReadFile(filepath.Join(dataDir, cfgName)); err == nil {
		if v := strings.Trim(parseINI(string(data))["instancedir"], `"`); v != "" {
			dir = filepath.FromSlash(strings.ReplaceAll(v, `\\`, `\`))
		}
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(dataDir, dir)
}

// multimcRoots — теки даних портативних установок: спершу за ярликами, потім у звичних місцях.
func multimcRoots() []string {
	var out []string
	for dir := range exeDirsFromShortcuts("multimc.exe") {
		out = append(out, dir)
	}
	home := homeDir()
	if runtime.GOOS != "windows" {
		return append(out, join(home, ".local", "share", "multimc"), join(home, ".local", "share", "MultiMC"), join(home, "MultiMC"))
	}
	for _, base := range []string{home, join(home, "Desktop"), join(home, "OneDrive", "Desktop"), join(home, "Downloads"), join(home, "Documents"),
		os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA"), os.Getenv("SystemDrive") + `\`} {
		if base != "" && base != `\` {
			out = append(out, join(base, "MultiMC"))
		}
	}
	return out
}

func scanMultiMC() Launcher {
	l := Launcher{Kind: LauncherMultiMC, Name: "MultiMC", Packs: []Pack{}}
	for _, root := range multimcRoots() {
		if root != "" && fileExists(filepath.Join(root, "multimc.cfg")) {
			l.Found, l.DataDir = true, root
			l.Packs = scanMMCInstances(LauncherMultiMC, root, mmcInstancesDir(root, "multimc.cfg"))
			sortPacks(l.Packs)
			break
		}
	}
	return l
}
