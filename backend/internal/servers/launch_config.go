// launch_config.go.
package servers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
)

// LaunchConfig — те, ЩО саме запускати для сервера з модовим лоадером.
type LaunchConfig struct {
	ArgsFile  string `json:"argsFile,omitempty"`
	JarPath   string `json:"jarPath,omitempty"`
	MainClass string `json:"mainClass,omitempty"`
}

// vanillaLaunchConfig — конфіг без особливого запуску: усі поля порожні.
func vanillaLaunchConfig() LaunchConfig { return LaunchConfig{} }

// namesSomethingToLaunch — LaunchConfig, у якого ArgsFile, JarPath чи MainClass непорожні.
func (c LaunchConfig) namesSomethingToLaunch() bool {
	return c.ArgsFile != "" || c.JarPath != "" || c.MainClass != ""
}

// launchConfigPath повертає шлях до launch_config.json у папці сервера.
func launchConfigPath(serverDir string) string {
	return filepath.Join(serverDir, ".shaurma", "launch_config.json")
}

// getLaunchConfig читає launch_config.json.
func getLaunchConfig(serverDir string) (LaunchConfig, error) {
	path := launchConfigPath(serverDir)
	if !fileExists(path) {
		return vanillaLaunchConfig(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return LaunchConfig{}, fmt.Errorf("читання launch_config.json: %w", err)
	}
	var cfg LaunchConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return LaunchConfig{}, fmt.Errorf("парсинг launch_config.json: %w", err)
	}
	return cfg, nil
}

// saveLaunchConfig зберігає LaunchConfig у launch_config.json.
func saveLaunchConfig(serverDir string, cfg LaunchConfig) error {
	return atomicfile.WriteJSONAtomic(launchConfigPath(serverDir), cfg)
}

// resolveLaunchConfig читає launch_config.json, а якщо в ньому немає що запускати — визначає це за файлами сервера.
func resolveLaunchConfig(serverDir, core, loaderVer string) (LaunchConfig, error) {
	stored, err := getLaunchConfig(serverDir)
	if err != nil {
		return LaunchConfig{}, err
	}
	if stored.namesSomethingToLaunch() {
		return stored, nil
	}
	if core == "" {
		return stored, nil
	}

	derived, ok := existingInstallLaunchConfig(serverDir, core, loaderVer)
	if !ok {
		return stored, nil
	}

	if err := saveLaunchConfig(serverDir, derived); err != nil {
		return LaunchConfig{}, fmt.Errorf("збереження пересканованого launch_config.json: %w", err)
	}
	return derived, nil
}

// existingInstallLaunchConfig будує LaunchConfig за тим.
func existingInstallLaunchConfig(serverDir, core, loaderVer string) (LaunchConfig, bool) {
	switch core {
	case CoreNeoForge:
		if argsFile, ok := findLoaderArgsFile(serverDir, filepath.Join("net", "neoforged", "neoforge"), loaderVer); ok {
			return LaunchConfig{ArgsFile: argsFile}, true
		}
		return LaunchConfig{}, false

	case CoreForge:
		if jar, ok := findForgeLauncherJar(serverDir); ok {
			return LaunchConfig{JarPath: jar}, true
		}
		if argsFile, ok := findLoaderArgsFile(serverDir, filepath.Join("net", "minecraftforge", "forge"), loaderVer); ok {
			return LaunchConfig{ArgsFile: argsFile}, true
		}
		return LaunchConfig{}, false

	case CoreFabric, CoreQuilt:
		jar := core + "-server-launch.jar"
		if fileExists(filepath.Join(serverDir, jar)) {
			return LaunchConfig{JarPath: jar}, true
		}
		return LaunchConfig{}, false

	default:
		return LaunchConfig{}, false
	}
}

// findForgeLauncherJar шукає самодостатній launcher-jar Forge.
func findForgeLauncherJar(serverDir string) (string, bool) {
	entries, err := os.ReadDir(serverDir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "forge-") && strings.HasSuffix(name, ".jar") && !strings.Contains(name, "installer") {
			return name, true
		}
	}
	return "", false
}

// argsFileName повертає ім'я аргумент-файлу для поточної платформи.
func argsFileName() string {
	if runtime.GOOS == "windows" {
		return "win_args.txt"
	}
	return "unix_args.txt"
}

// findLoaderArgsFile шукає аргумент-файл Forge/NeoForge.
func findLoaderArgsFile(serverDir, vendorPath, preferredVersion string) (string, bool) {
	fileName := argsFileName()
	vendorDir := filepath.Join(serverDir, "libraries", vendorPath)

	var versions []string
	if entries, err := os.ReadDir(vendorDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if fileExists(filepath.Join(vendorDir, name, fileName)) {
				versions = append(versions, name)
			}
		}
	}

	var chosen string
	preferredFound := false
	if preferredVersion != "" {
		for _, v := range versions {
			if v == preferredVersion {
				preferredFound = true
				break
			}
		}
	}
	if preferredFound {
		chosen = preferredVersion
	} else if len(versions) > 0 {
		sort.Strings(versions)
		chosen = versions[len(versions)-1]
	}

	if chosen != "" {
		rel := filepath.Join("libraries", vendorPath, chosen, fileName)
		return filepath.ToSlash(rel), true
	}

	if fileExists(filepath.Join(serverDir, fileName)) {
		return fileName, true
	}

	return "", false
}
