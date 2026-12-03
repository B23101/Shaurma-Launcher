// detect.go — детекція ядра Minecraft-сервера за файловими маркерами.
package servers

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// reServerVersionLog — перший рядок логу: "Starting minecraft server version X.Y.Z".
var reServerVersionLog = regexp.MustCompile(`(?i)Starting minecraft server version\s+(\S+)`)

// DetectCore аналізує папку сервера за маркерами файлів і повертає результат.
func DetectCore(dir string) (CoreDetectResult, error) {
	result := CoreDetectResult{
		Messages: make([]string, 0),
		Port:     25565,
	}

	if fileExists(filepath.Join(dir, "velocity.toml")) && fileExists(filepath.Join(dir, "velocity.jar")) {
		result.Core = CoreVelocity
		result.JavaMajor = 25
		result.Confidence = "high"
		result.Messages = append(result.Messages, "знайдено velocity.toml + velocity.jar")
		result.ServerJar = "velocity.jar"
		result.Port = detectVelocityPort(dir)
		result.MCVersion = ""
		return result, nil
	}

	if fileExists(filepath.Join(dir, "purpur.yml")) {
		result.Core = CorePurpur
		result.Confidence = "high"
		result.Messages = append(result.Messages, "знайдено purpur.yml")
		result.ServerJar = "server.jar"
	}

	if result.Core == "" && (fileExists(filepath.Join(dir, "paper.yml")) ||
		fileExists(filepath.Join(dir, "config", "paper-global.yml"))) {
		result.Core = CorePaper
		result.Confidence = "high"
		result.Messages = append(result.Messages, "знайдено paper.yml")
		result.ServerJar = "server.jar"
	}

	if result.Core == "" {
		for _, name := range []string{"fabric-server-launch.jar", "fabric-server-launcher.jar"} {
			if fileExists(filepath.Join(dir, name)) {
				result.Core = CoreFabric
				result.Confidence = "high"
				result.Messages = append(result.Messages, "знайдено "+name)
				result.ServerJar = name
				break
			}
		}
	}

	if result.Core == "" && fileExists(filepath.Join(dir, "quilt-server-launch.jar")) {
		result.Core = CoreQuilt
		result.Confidence = "high"
		result.Messages = append(result.Messages, "знайдено quilt-server-launch.jar")
		result.ServerJar = "quilt-server-launch.jar"
	}

	if result.Core == "" && dirExists(filepath.Join(dir, "libraries", "net", "neoforged", "neoforge")) {
		result.Core = CoreNeoForge
		result.Confidence = "high"
		ver := detectForgeVersionFromDir(dir, "neoforged", "neoforge")
		result.LoaderVer = ver
		result.Messages = append(result.Messages, "знайдено NeoForge libraries, версія: "+ver)
		result.ServerJar = "server.jar"
	}

	if result.Core == "" && dirExists(filepath.Join(dir, "libraries", "net", "minecraftforge", "forge")) {
		result.Core = CoreForge
		result.Confidence = "high"
		ver := detectForgeVersionFromDir(dir, "minecraftforge", "forge")
		result.LoaderVer = ver
		result.Messages = append(result.Messages, "знайдено Forge libraries, версія: "+ver)
		result.ServerJar = detectForgeServerJar(dir, ver)
	}

	if result.Core == "" {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, "forge-") && strings.HasSuffix(name, "-installer.jar") {
				result.Core = CoreForge
				result.Confidence = "low"
				result.InstallerJar = name
				result.Messages = append(result.Messages, "знайдено неінстальований installer: "+name)
				return result, nil
			}
		}
	}

	if result.Core == "" && fileExists(filepath.Join(dir, "server.jar")) {
		result.Core = CoreVanilla
		result.Confidence = "medium"
		result.Messages = append(result.Messages, "знайдено server.jar (vanilla або невідоме ядро)")
		result.ServerJar = "server.jar"
	}

	if result.Core == "" {
		return result, fmt.Errorf("у папці не знайдено серверне ядро: %s", dir)
	}

	result.MCVersion = detectMCVersion(dir, result.Core)
	result.JavaMajor = JavaMajorForVersion(result.MCVersion)
	result.Port = detectPort(dir)

	if result.Core == CorePaper || result.Core == CorePurpur {
		result.LoaderVer = detectPaperBuildFromJar(filepath.Join(dir, result.ServerJar))
	}

	return result, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

var reVersionHistoryMC = regexp.MustCompile(`\(MC: ([0-9][^)]*)\)`)

// detectMCVersion визначає MC-версію за пріоритетом.
func detectMCVersion(dir, core string) string {
	if data, err := os.ReadFile(filepath.Join(dir, "version_history.json")); err == nil {
		var vh struct {
			CurrentVersion string `json:"currentVersion"`
		}
		if json.Unmarshal(data, &vh) == nil {
			if m := reVersionHistoryMC.FindStringSubmatch(vh.CurrentVersion); m != nil {
				return m[1]
			}
		}
	}

	logPath := filepath.Join(dir, "logs", "latest.log")
	if data, err := os.ReadFile(logPath); err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			line := scanner.Text()
			if m := reServerVersionLog.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}

	jar := "server.jar"
	if core == CoreVelocity {
		jar = "velocity.jar"
	}
	if ver := extractVersionJSONFromJar(filepath.Join(dir, jar)); ver != "" {
		return ver
	}

	return ""
}

// extractVersionJSONFromJar читає version.json зсередини jar-файлу.
func extractVersionJSONFromJar(jarPath string) string {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "version.json" || f.Name == "META-INF/version.json" {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			var v struct {
				ID string `json:"id"`
			}
			if err := json.NewDecoder(rc).Decode(&v); err == nil && v.ID != "" {
				rc.Close()
				return v.ID
			}
			rc.Close()
		}
	}
	return ""
}

// detectPort читає server-port з server.properties.
func detectPort(dir string) int {
	props := parsePropertiesFile(filepath.Join(dir, "server.properties"))
	if v, ok := props["server-port"]; ok {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return 25565
}

// detectVelocityPort читає bind з velocity.toml ( simplicity: шукаємо :PORT ).
func detectVelocityPort(dir string) int {
	data, err := os.ReadFile(filepath.Join(dir, "velocity.toml"))
	if err != nil {
		return 25565
	}
	re := regexp.MustCompile(`bind\s*=\s*"[^"]*:(\d+)"`)
	if m := re.FindSubmatch(data); m != nil {
		if p, err := strconv.Atoi(string(m[1])); err == nil {
			return p
		}
	}
	return 25565
}

// detectForgeVersionFromDir знаходить версію Forge/NeoForge зі шляху бібліотек.
func detectForgeVersionFromDir(dir, org, project string) string {
	libDir := filepath.Join(dir, "libraries", "net", org, project)
	entries, err := os.ReadDir(libDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			return e.Name()
		}
	}
	return ""
}

// detectForgeServerJar визначає головний jar для Forge.
func detectForgeServerJar(dir, forgeVer string) string {
	argsName := "win_args.txt"
	if runtime.GOOS != "windows" {
		argsName = "unix_args.txt"
	}
	argsPath := filepath.Join(dir, "libraries", "net", "minecraftforge", "forge", forgeVer, argsName)
	if fileExists(argsPath) {
		return ""
	}
	universal := filepath.Join(dir, fmt.Sprintf("forge-%s-universal.jar", forgeVer))
	if fileExists(universal) {
		return filepath.Base(universal)
	}
	return "server.jar"
}

// detectPaperBuildFromJar намагається витягти build number з jar-імені.
func detectPaperBuildFromJar(jarPath string) string {
	base := filepath.Base(jarPath)
	re := regexp.MustCompile(`paper-\d+\.\d+(?:\.\d+)?-(\d+)\.jar`)
	if m := re.FindStringSubmatch(base); m != nil {
		return m[1]
	}
	re2 := regexp.MustCompile(`purpur-\d+\.\d+(?:\.\d+)?-(\d+)\.jar`)
	if m := re2.FindStringSubmatch(base); m != nil {
		return m[1]
	}
	return ""
}

// parsePropertiesFile читає Java properties файл (ключ=значення).
func parsePropertiesFile(path string) map[string]string {
	out := make(map[string]string)
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		if idx := strings.IndexByte(line, '='); idx > 0 {
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])
			out[key] = val
		}
	}
	return out
}
