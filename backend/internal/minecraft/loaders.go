package minecraft

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/prismmeta"
	"shaurma-launcher-backend/internal/versions"
)

// Fallback URLs для кожного лоадера (пробуємо по черзі при помилках).
var (
	fabricMetaURLs = []string{
		"https://meta.fabricmc.net/v2/versions/loader/",
		"https://meta.fabricmc.net/v1/versions/loader/",
	}
	quiltMetaURLs = []string{
		"https://meta.quiltmc.org/v3/versions/loader/",
		"https://meta.quiltmc.org/v2/versions/loader/",
	}
	forgeMavenURLs = []string{
		"https://maven.minecraftforge.net/net/minecraftforge/forge/",
		"https://files.minecraftforge.net/maven/net/minecraftforge/forge/",
	}
)

const (
	forgeMaven    = "https://maven.minecraftforge.net/net/minecraftforge/forge/"
	neoMaven      = "https://maven.neoforged.net/releases/net/neoforged/neoforge/"
	neoMavenForge = "https://maven.neoforged.net/releases/net/neoforged/forge/"
	fabricMeta    = "https://meta.fabricmc.net/v2/versions/loader/"
	quiltMeta     = "https://meta.quiltmc.org/v3/versions/loader/"

	fabricMetaVersions = fabricMeta
	quiltMetaVersions  = quiltMeta
)

// LoaderVersionID повертає ID версії-профілю лоадера у спільній базі (versions/<id>.json).
func LoaderVersionID(loader, mcVersion, loaderVersion string) string {
	switch strings.ToLower(loader) {
	case "fabric":
		if loaderVersion == "" {
			return "fabric-loader-" + mcVersion
		}
		return fmt.Sprintf("fabric-loader-%s-%s", loaderVersion, mcVersion)
	case "quilt":
		if loaderVersion == "" {
			return "quilt-loader-" + mcVersion
		}
		return fmt.Sprintf("quilt-loader-%s-%s", loaderVersion, mcVersion)
	case "neoforge":
		if neoforgeUsesForgeArtifact(mcVersion, loaderVersion) {
			return mcVersion + "-forge-" + loaderVersion
		}
		return "neoforge-" + loaderVersion
	case "forge":
		return mcVersion + "-forge-" + loaderVersion
	default:
		return mcVersion
	}
}

// neoforgeUsesForgeArtifact визначає.
func neoforgeUsesForgeArtifact(mcVersion, loaderVersion string) bool {
	if strings.HasPrefix(strings.TrimSpace(loaderVersion), "47.") {
		return true
	}
	return mcVersion == "1.20.1"
}

// EnsureLoader встановлює лоадер для збірки і повертає ID версії-профілю.
func (inst *Installer) EnsureLoader(loader, mcVersion, loaderVersion string) (string, error) {
	unlock, err := inst.lockRun()
	if err != nil {
		return "", err
	}
	defer unlock()
	inst.lastPctMu.Lock()
	if !inst.holdPct {
		inst.lastPct = 0
	}
	inst.lastPctMu.Unlock()
	if !inst.loaderProfileInstalled(loader, mcVersion, loaderVersion) {
		if err := inst.validator.ValidateLoaderVersion(loader, mcVersion, loaderVersion); err != nil {
			return "", fmt.Errorf("валідація версії лоадера: %w", err)
		}
	}

	switch strings.ToLower(loader) {
	case "vanilla", "":
		return mcVersion, nil
	case "fabric":
		loaderVersion = inst.resolveRecommendedLoaderVersion(fabricMetaVersions, "fabric", mcVersion, loaderVersion)
		return inst.installMetaLoader(fabricMeta, "fabric", mcVersion, loaderVersion)
	case "quilt":
		loaderVersion = inst.resolveRecommendedLoaderVersion(quiltMetaVersions, "quilt", mcVersion, loaderVersion)
		return inst.installMetaLoader(quiltMeta, "quilt", mcVersion, loaderVersion)
	case "forge":
		return inst.installForge(mcVersion, loaderVersion, false)
	case "neoforge":
		return inst.installForge(mcVersion, loaderVersion, true)
	default:
		return "", fmt.Errorf("непідтримуваний лоадер: %s", loader)
	}
}

// loaderProfileInstalled повертає true.
func (inst *Installer) loaderProfileInstalled(loader, mcVersion, loaderVersion string) bool {
	switch strings.ToLower(loader) {
	case "vanilla", "":
		return false
	case "fabric", "quilt":
		id := LoaderVersionID(loader, mcVersion, loaderVersion)
		if id == "" {
			return false
		}
		_, err := os.Stat(filepath.Join(inst.baseDir, "versions", id, id+".json"))
		return err == nil
	case "forge", "neoforge":
		_, ok := inst.checkForgeInstalled(mcVersion, loaderVersion, loader == "neoforge")
		return ok
	}
	return false
}

// resolveRecommendedLoaderVersion повертає версію лоадера, яку справді слід встановити.
func (inst *Installer) resolveRecommendedLoaderVersion(metaVersionsBase, loaderName, mcVersion, loaderVersion string) string {
	concrete := strings.TrimSpace(loaderVersion)
	if concrete != "" && concrete != "recommended" && concrete != "latest" {
		return concrete
	}

	var urls []string
	switch loaderName {
	case "fabric":
		urls = fabricMetaURLs
	case "quilt":
		urls = quiltMetaURLs
	default:
		urls = []string{metaVersionsBase}
	}

	body, err := inst.fetchURLWithFallback(urls, mcVersion, 3)
	if err != nil {
		inst.log(fmt.Sprintf("Не вдалось отримати версії %s для %s (%v) — використовую задану: %q", loaderName, mcVersion, err, concrete))
		return concrete
	}

	var entries []struct {
		Loader struct {
			Version string `json:"version"`
		} `json:"loader"`
	}
	if err := json.Unmarshal(body, &entries); err != nil || len(entries) == 0 {
		inst.log(fmt.Sprintf("Порожній/невалідний список версій %s для %s — використовую задану: %q", loaderName, mcVersion, concrete))
		return concrete
	}

	best, bestStable := "", false
	for _, e := range entries {
		v := e.Loader.Version
		if v == "" {
			continue
		}
		stable := prismmeta.IsStableVersion(v)
		if best == "" {
			best, bestStable = v, stable
			continue
		}
		if stable == bestStable {
			if versions.Compare(v, best) > 0 {
				best = v
			}
		} else if stable {
			best, bestStable = v, true
		}
	}
	if best == "" {
		return concrete
	}
	inst.log(fmt.Sprintf("Версію %s для %s не задано — обрано: %s", loaderName, mcVersion, best))
	return best
}

// installMetaLoader — спільний шлях для Fabric/Quilt.
func (inst *Installer) installMetaLoader(metaBase, loader, mcVersion, loaderVersion string) (string, error) {
	profileID := LoaderVersionID(loader, mcVersion, loaderVersion)
	profilePath := filepath.Join(inst.baseDir, "versions", profileID, profileID+".json")
	if _, err := os.Stat(profilePath); err == nil {
		inst.log(fmt.Sprintf("%s %s вже встановлено (профіль %s), пропускаю завантаження профілю.", loader, loaderVersion, profileID))
		if _, err := inst.ensureVersionStart(profileID); err != nil {
			return "", fmt.Errorf("ensure %s %s: %w", loader, profileID, err)
		}
		return profileID, nil
	}

	var urls []string
	switch loader {
	case "fabric":
		urls = fabricMetaURLs
	case "quilt":
		urls = quiltMetaURLs
	default:
		urls = []string{metaBase}
	}

	suffix := mcVersion + "/" + loaderVersion + "/profile/json"
	inst.log(fmt.Sprintf("Завантаження %s-профілю %s для Minecraft %s...", loader, loaderVersion, mcVersion))
	inst.reportInstallProgress("loader", 3, fmt.Sprintf("Завантаження %s-профілю %s...", loader, loaderVersion))

	body, err := inst.fetchURLWithFallback(urls, suffix, 3)
	if err != nil {
		return "", fmt.Errorf("%s profile: %w", loader, err)
	}
	inst.reportInstallProgress("loader", 5, fmt.Sprintf("%s-профіль отримано, встановлення Minecraft...", loader))

	var profile VersionJSON
	if err := json.Unmarshal(body, &profile); err != nil {
		return "", fmt.Errorf("парсинг %s профілю: %w", loader, err)
	}
	if profile.ID == "" {
		return "", fmt.Errorf("%s профіль без id", loader)
	}

	vDir := filepath.Join(inst.baseDir, "versions", profile.ID)
	if err := os.MkdirAll(vDir, 0755); err != nil {
		return "", err
	}
	data, _ := json.MarshalIndent(profile, "", "  ")
	if err := os.WriteFile(filepath.Join(vDir, profile.ID+".json"), data, 0644); err != nil {
		return "", err
	}

	if _, err := inst.ensureVersionStart(profile.ID); err != nil {
		return "", fmt.Errorf("ensure %s %s: %w", loader, profile.ID, err)
	}
	inst.log(fmt.Sprintf("%s %s встановлено.", loader, loaderVersion))
	return profile.ID, nil
}

// installForge встановлює Forge або NeoForge (neoforge=true) через офіційний installer.jar.
func (inst *Installer) installForge(mcVersion, loaderVersion string, neoforge bool) (string, error) {
	name := "forge"
	if neoforge {
		name = "neoforge"
	}

	if profileID, ok := inst.checkForgeInstalled(mcVersion, loaderVersion, neoforge); ok {
		inst.log(fmt.Sprintf("%s %s вже встановлено (профіль %s), пропускаю install.", name, loaderVersion, profileID))
		return profileID, nil
	}

	mavenBase := forgeMaven
	if neoforge {
		mavenBase = neoMaven
	}
	fullVer := mcVersion + "-" + loaderVersion

	var installerURLs []string
	if neoforge {
		if neoforgeUsesForgeArtifact(mcVersion, loaderVersion) {
			installerURLs = append(installerURLs,
				neoMavenForge+fullVer+"/forge-"+fullVer+"-installer.jar")
		} else {
			installerURLs = append(installerURLs,
				mavenBase+loaderVersion+"/neoforge-"+loaderVersion+"-installer.jar")
		}
	} else {
		installerURLs = append(installerURLs,
			mavenBase+fullVer+"/forge-"+fullVer+"-installer.jar",
			mavenBase+fullVer+"-"+mcVersion+"/forge-"+fullVer+"-"+mcVersion+"-installer.jar")
	}

	inst.log(fmt.Sprintf("Завантаження %s installer...", name))
	inst.reportInstallProgress("loader", 5, fmt.Sprintf("Завантаження %s installer...", name))
	installerPath := filepath.Join(inst.baseDir, "installers", name+"-"+fullVer+".jar")
	if hint, ok := inst.loaderHintFor(name, fullVer); ok {
		installerURLs = append(installerURLs, hint.InstallerURLs...)
		if want := strings.ToLower(strings.TrimSpace(hint.InstallerSHA1)); len(want) == 40 && isHex(want) {
			if got, err := fsutil.SHA1File(installerPath); err == nil && got != want {
				inst.log("installer " + name + " не збігається з базою VPS — завантажую заново.")
				os.Remove(installerPath)
			}
		}
	}
	if err := inst.downloadIfMissingAny(installerURLs, installerPath); err != nil {
		return "", fmt.Errorf("download %s installer: %w", name, err)
	}
	inst.reportInstallProgress("loader", 15, "Інсталер завантажено — розпаковка...")

	inst.log("Витягування метаданих " + name + "...")
	profileID, err := inst.extractForgeMetadata(installerPath, mcVersion, loaderVersion, neoforge)
	if err != nil {
		return "", err
	}
	inst.reportInstallProgress("loader", 30, "Запуск процессорів Forge...")
	inst.log(fmt.Sprintf("%s %s встановлено (профіль %s).", name, loaderVersion, profileID))
	return profileID, nil
}

// checkForgeInstalled перевіряє, чи лоадер (Forge/NeoForge) для цієї mc+loaderVersion уже повністю встановлений.
func (inst *Installer) checkForgeInstalled(mcVersion, loaderVersion string, neoforge bool) (string, bool) {
	entries, err := os.ReadDir(filepath.Join(inst.baseDir, "versions"))
	if err != nil {
		return "", false
	}
	var profileID string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if neoforge {
			if neoforgeUsesForgeArtifact(mcVersion, loaderVersion) {
				if strings.HasSuffix(name, "-forge-"+loaderVersion) {
					profileID = name
					break
				}
			} else {
				if name == "neoforge-"+loaderVersion {
					profileID = name
					break
				}
			}
		} else if strings.HasSuffix(name, "-forge-"+loaderVersion) {
			profileID = name
			break
		} else if isOldForgeProfileID(name, mcVersion, loaderVersion) {
			profileID = name
			break
		}
	}
	if profileID == "" {
		return "", false
	}

	versionJSONPath := filepath.Join(inst.baseDir, "versions", profileID, profileID+".json")
	data, err := os.ReadFile(versionJSONPath)
	if err != nil {
		return "", false
	}

	var vj VersionJSON
	if err := json.Unmarshal(data, &vj); err != nil {
		return "", false
	}
	if !vj.IsLoader() {
		return "", false
	}

	needsDisambiguation := !neoforge || neoforgeUsesForgeArtifact(mcVersion, loaderVersion)
	if needsDisambiguation {
		isNeo := vjHasNeoForgeLibs(&vj)
		if neoforge && !isNeo {
			return "", false
		}
		if !neoforge && isNeo {
			return "", false
		}
	}

	realMcVersion := vj.InheritsFrom
	if realMcVersion == "" {
		realMcVersion = mcVersion
	}

	var clientJar string
	if neoforge {
		if neoforgeUsesForgeArtifact(realMcVersion, loaderVersion) {
			fullVer := realMcVersion + "-" + loaderVersion
			clientJar = filepath.Join(inst.baseDir, "libraries", "net", "neoforged", "forge", fullVer, "forge-"+fullVer+"-client.jar")
		} else {
			clientJar = filepath.Join(inst.baseDir, "libraries", "net", "neoforged", "neoforge", loaderVersion, "neoforge-"+loaderVersion+"-client.jar")
		}
	} else {
		fullVer := realMcVersion + "-" + loaderVersion
		clientJar = filepath.Join(inst.baseDir, "libraries", "net", "minecraftforge", "forge", fullVer, "forge-"+fullVer+"-client.jar")
	}
	if fi, err := os.Stat(clientJar); err != nil || fi.Size() == 0 {
		for i := range vj.Libraries {
			lib := &vj.Libraries[i]
			if !isProcessorOutputLibrary(lib.Name) {
				continue
			}
			rel := lib.Downloads.Artifact.Path
			if rel == "" {
				rel = gradlePath(lib.Name)
			}
			outPath := filepath.Join(inst.baseDir, "libraries", filepath.FromSlash(rel))
			if fi, err := os.Stat(outPath); err != nil || fi.Size() == 0 {
				return "", false
			}
		}
		for i := range vj.Libraries {
			lib := &vj.Libraries[i]
			if !isForgeArtifactName(lib.Name) {
				continue
			}
			p := lib.Downloads.Artifact.Path
			if p == "" {
				continue
			}
			jarPath := filepath.Join(inst.baseDir, "libraries", filepath.FromSlash(p))
			if fi, err := os.Stat(jarPath); err == nil && fi.Size() > 0 {
				return profileID, true
			}
		}
		return "", false
	}
	if zr, err := zip.OpenReader(clientJar); err != nil {
		return "", false
	} else {
		zr.Close()
	}
	if !inst.verifyPatchedLoaderJar(clientJar, realMcVersion, loaderVersion, neoforge) {
		return "", false
	}
	return profileID, true
}

// isOldForgeProfileID — чи ID профілю належить старому формату Forge (1.8.9/1.7.10).
func isOldForgeProfileID(name, mcVersion, loaderVersion string) bool {
	if name == "" || loaderVersion == "" {
		return false
	}
	lower := strings.ToLower(name)
	idx := strings.Index(lower, "forge")
	if idx < 0 {
		return false
	}
	rest := lower[idx+len("forge"):]
	if rest == "" || rest[0] == '-' {
		return false
	}
	return strings.Contains(rest, loaderVersion)
}

// vjHasNeoForgeLibs визначає, чи version.json належить NeoForge, а не звичайному Forge.
func vjHasNeoForgeLibs(vj *VersionJSON) bool {
	if vj == nil {
		return false
	}
	for _, lib := range vj.Libraries {
		if strings.Contains(lib.Name, "net.neoforged.fancymodloader") {
			return true
		}
	}
	return false
}

// fmlForgeVersion витягує значення аргумента --fml.forgeVersion з game-аргументів профілю.
func fmlForgeVersion(vjson *VersionJSON) string {
	if vjson == nil {
		return ""
	}
	for i := 0; i+1 < len(vjson.Arguments.Game); i++ {
		k, ok := vjson.Arguments.Game[i].(string)
		if !ok || k != "--fml.forgeVersion" {
			continue
		}
		if v, ok := vjson.Arguments.Game[i+1].(string); ok {
			return v
		}
	}
	return ""
}

// extractForgeMetadata читає installer.jar.
func (inst *Installer) extractForgeMetadata(installerPath, mcVersion, loaderVersion string, neoforge bool) (string, error) {
	zr, err := zip.OpenReader(installerPath)
	if err != nil {
		return "", fmt.Errorf("open installer: %w", err)
	}
	defer zr.Close()

	var versionJSON []byte
	var profile *installProfile
	var profileJSON []byte
	for _, f := range zr.File {
		switch f.Name {
		case "install_profile.json":
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				continue
			}
			profileJSON = data
			var ip installProfile
			if json.Unmarshal(data, &ip) == nil {
				profile = &ip
			}
		}
	}

	if profile != nil {
		if profile.JSON != "" {
			for _, f := range zr.File {
				if f.Name == profile.JSON {
					rc, _ := f.Open()
					data, err := io.ReadAll(rc)
					rc.Close()
					if err == nil {
						versionJSON = data
					}
					break
				}
			}
		}
		if versionJSON == nil && profile.VersionInfo != nil {
			versionJSON, _ = json.Marshal(profile.VersionInfo)
		}
	}

	if versionJSON == nil {
		for _, f := range zr.File {
			if f.Name == "version.json" {
				rc, _ := f.Open()
				data, err := io.ReadAll(rc)
				rc.Close()
				if err == nil {
					versionJSON = data
				}
				break
			}
		}
	}

	if versionJSON == nil {
		return "", fmt.Errorf("не знайдено version.json у %s installer", map[bool]string{true: "NeoForge", false: "Forge"}[neoforge])
	}

	var vj VersionJSON
	if err := json.Unmarshal(versionJSON, &vj); err != nil {
		return "", fmt.Errorf("парсинг version.json: %w", err)
	}
	if vj.ID == "" {
		vj.ID = LoaderVersionID(map[bool]string{true: "neoforge", false: "forge"}[neoforge], mcVersion, loaderVersion)
	}

	versionJSON = normalizeOldForgeLibraries(versionJSON)

	vDir := filepath.Join(inst.baseDir, "versions", vj.ID)
	if err := os.MkdirAll(vDir, 0755); err != nil {
		return "", err
	}
	os.WriteFile(filepath.Join(vDir, vj.ID+".json"), versionJSON, 0644)

	if err := inst.extractBundledJars(zr, vj.ID); err != nil {
		return "", err
	}

	if _, err := inst.ensureVersionStart(vj.ID); err != nil {
		return "", fmt.Errorf("ensure %s: %w", vj.ID, err)
	}

	if profile != nil {
		if err := inst.runForgeProcessors(zr, installerPath, profile, profileJSON, vj.ID, mcVersion); err != nil {
			return "", err
		}
	}

	return vj.ID, nil
}

// normalizeOldForgeLibraries виправляє бібліотеки старих Forge-профілів (1.8.9/1.7.10 та інших до 1.13).
func normalizeOldForgeLibraries(versionJSON []byte) []byte {
	var doc map[string]interface{}
	if err := json.Unmarshal(versionJSON, &doc); err != nil {
		return versionJSON
	}
	rawLibs, ok := doc["libraries"].([]interface{})
	if !ok {
		return versionJSON
	}
	changed := false
	for _, rl := range rawLibs {
		lib, ok := rl.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := lib["name"].(string)

		if u, _ := lib["url"].(string); u == "" {
			if dl, ok := lib["downloads"].(map[string]interface{}); ok {
				if art, ok := dl["artifact"].(map[string]interface{}); ok {
					if p, _ := art["path"].(string); p == "" {
						lib["url"] = "https://libraries.minecraft.net"
						changed = true
					}
				} else {
					lib["url"] = "https://libraries.minecraft.net"
					changed = true
				}
			} else {
				lib["url"] = "https://libraries.minecraft.net"
				changed = true
			}
		}

		if !isForgeArtifactName(name) {
			continue
		}
		if gradleClassifier(name) != "" {
			continue
		}
		if dl, ok := lib["downloads"].(map[string]interface{}); ok {
			if art, ok := dl["artifact"].(map[string]interface{}); ok {
				if p, _ := art["path"].(string); p != "" {
					continue
				}
			}
		}
		lib["name"] = name + ":universal"
		changed = true
	}
	if !changed {
		return versionJSON
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return versionJSON
	}
	return out
}

func isForgeArtifactName(name string) bool {
	return strings.HasPrefix(name, "net.minecraftforge:forge:") ||
		strings.HasPrefix(name, "net.neoforged:forge:") ||
		strings.HasPrefix(name, "net.neoforged:neoforge:")
}

func isProcessorOutputLibrary(name string) bool {
	if !isForgeArtifactName(name) || strings.Contains(name, "@") {
		return false
	}
	switch gradleClassifier(name) {
	case "client", "slim", "extra", "srg":
		return true
	}
	return false
}

// gradleClassifier повертає classifier з maven-координати group:artifact:version[:classifier].
func gradleClassifier(name string) string {
	m := gradlePathRe.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return m[4]
}

// installProfile — мінімальна модель install_profile.json інсталера.
type installProfile struct {
	JSON        string                `json:"json"`
	Minecraft   string                `json:"minecraft"`
	VersionInfo *json.RawMessage      `json:"versionInfo"`
	Libraries   []forgeLibrary        `json:"libraries"`
	Data        map[string]forgeDatum `json:"data"`
	Processors  []forgeProcessor      `json:"processors"`
	Install     *struct {
		Path     string `json:"path"`
		FilePath string `json:"filePath"`
	} `json:"install"`
}

type forgeLibrary struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Downloads struct {
		Artifact struct {
			Path string `json:"path"`
			URL  string `json:"url"`
			Sha1 string `json:"sha1"`
		} `json:"artifact"`
	} `json:"downloads"`
}

// forgeDatum -- один запис секції "data" install_profile.json.
type forgeDatum struct {
	Client string `json:"client"`
	Server string `json:"server"`
}

// resolveForgeLibraryPathURL повертає.
func resolveForgeLibraryPathURL(lib forgeLibrary) (path, url string, ok bool) {
	if lib.Name == "" {
		return "", "", false
	}
	path = lib.Downloads.Artifact.Path
	url = lib.Downloads.Artifact.URL
	if path != "" && url != "" {
		return path, url, true
	}
	rel := gradlePath(lib.Name)
	if rel == "" || rel == lib.Name {
		return "", "", false
	}
	base := lib.URL
	if base == "" {
		base = "https://maven.minecraftforge.net/"
	}
	if path == "" {
		path = rel
	}
	if url == "" {
		url = strings.TrimRight(base, "/") + "/" + rel
	}
	return path, url, true
}

type forgeProcessor struct {
	Jar       string            `json:"jar"`
	Classpath []string          `json:"classpath"`
	Args      []string          `json:"args"`
	Sides     []string          `json:"sides"`
	Outputs   map[string]string `json:"outputs"`
}

// extractBundledJars розкладає усі бандлені артефакти з "maven/..." інсталера у спільну базу libraries/.
func (inst *Installer) extractBundledJars(zr *zip.ReadCloser, versionID string) error {
	for _, f := range zr.File {
		name := f.Name
		if !strings.HasPrefix(name, "maven/") || f.FileInfo().IsDir() {
			continue
		}
		rel := strings.TrimPrefix(name, "maven/")
		dest := filepath.Join(inst.baseDir, "libraries", filepath.FromSlash(rel))
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dest)
		if err != nil {
			rc.Close()
			return err
		}
		_, cerr := io.Copy(out, rc)
		out.Close()
		rc.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

// runForgeProcessors виконує client-side processors інсталера.
func (inst *Installer) runForgeProcessors(zr *zip.ReadCloser, installerPath string, profile *installProfile, profileJSON []byte, versionID, mcVersion string) error {
	if len(profile.Processors) == 0 {
		return nil
	}

	inst.log("Запуск Forge processors...")
	libsDir := filepath.Join(inst.baseDir, "libraries")

	for _, lib := range profile.Libraries {
		path, url, ok := resolveForgeLibraryPathURL(lib)
		if !ok {
			continue
		}
		dest := filepath.Join(libsDir, filepath.FromSlash(path))
		if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if err := inst.downloadFile(url, dest); err != nil {
			return fmt.Errorf("processor library %s: %w", lib.Name, err)
		}
	}

	mcpVersion := strings.TrimSpace(profile.Minecraft)
	if mcpVersion == "" {
		mcpVersion = mcVersion
	}

	mcpLibDir := filepath.Join(libsDir, "net", "minecraft", "client", mcpVersion)
	if err := os.RemoveAll(mcpLibDir); err != nil {
		inst.log(fmt.Sprintf("Попередження: не вдалося очистити %s: %v", mcpLibDir, err))
	}

	if _, err := inst.ensureVersionStart(mcVersion); err != nil {
		return fmt.Errorf("vanilla %s для processors: %w", mcVersion, err)
	}
	mcJar := filepath.Join(inst.baseDir, "versions", mcVersion, mcVersion+".jar")

	vars := map[string]string{
		"SIDE":              "client",
		"ROOT":              inst.baseDir,
		"INSTALLER":         installerPath,
		"LIBRARY_DIR":       libsDir,
		"MINECRAFT_VERSION": mcpVersion,
		"MINECRAFT_JAR":     mcJar,
		"__CACHE_KEY":       strings.TrimSuffix(filepath.Base(installerPath), filepath.Ext(installerPath)),
	}
	var doneOutputs []map[string]string
	for key, datum := range profile.Data {
		v := datum.Client
		if v == "" {
			continue
		}
		vars[key] = inst.resolveProcValue(v, vars, zr)
	}

	totalProc := 0
	for _, proc := range profile.Processors {
		if len(proc.Sides) > 0 {
			clientSide := false
			for _, s := range proc.Sides {
				if s == "client" {
					clientSide = true
					break
				}
			}
			if !clientSide {
				continue
			}
		}
		totalProc++
	}
	procDone := 0

	const maxRetries = 1
	for _, proc := range profile.Processors {
		if len(proc.Sides) > 0 {
			clientSide := false
			for _, s := range proc.Sides {
				if s == "client" {
					clientSide = true
					break
				}
			}
			if !clientSide {
				continue
			}
		}
		procJar := filepath.Join(libsDir, filepath.FromSlash(gradlePath(proc.Jar)))
		if fi, err := os.Stat(procJar); err != nil || fi.Size() == 0 {
			return fmt.Errorf("processor jar відсутній: %s (шлях %s) — встановлення Forge неможливо продовжити коректно", proc.Jar, procJar)
		}

		if len(proc.Outputs) > 0 {
			if allValid, _ := inst.processorOutputsValid(proc.Outputs, vars); allValid {
				continue
			}
		}

		mainClass := mainClassFromJar(procJar)
		if mainClass == "" {
			return fmt.Errorf("не вдалося визначити Main-Class processor'а %s", proc.Jar)
		}

		args := []string{}
		for _, a := range proc.Args {
			args = append(args, inst.resolveProcValue(a, vars, zr))
		}

		if intercepted, err := inst.interceptDownloadMojmaps(args); err != nil {
			return fmt.Errorf("DOWNLOAD_MOJMAPS: %w", err)
		} else if intercepted {
			procDone++
			inst.reportInstallProgress("loader", 30+procDone*40/max(totalProc, 1), fmt.Sprintf("Processor %d/%d: %s", procDone, totalProc, proc.Jar))
			continue
		}

		procDone++
		inst.log(fmt.Sprintf("Processor %d/%d: %s", procDone, totalProc, proc.Jar))
		inst.reportInstallProgress("loader", 30+procDone*40/max(totalProc, 1), fmt.Sprintf("Processor %d/%d: %s", procDone, totalProc, proc.Jar))

		var lastErr error
		for retry := 0; retry <= maxRetries; retry++ {
			if retry > 0 {
				inst.log(fmt.Sprintf("Повтор %d для processor'а %s (перезавантажую бібліотеки)...", retry, proc.Jar))
				for _, lib := range profile.Libraries {
					path, _, ok := resolveForgeLibraryPathURL(lib)
					if !ok {
						continue
					}
					os.Remove(filepath.Join(libsDir, filepath.FromSlash(path)))
				}
				for _, lib := range profile.Libraries {
					path, url, ok := resolveForgeLibraryPathURL(lib)
					if !ok {
						continue
					}
					dest := filepath.Join(libsDir, filepath.FromSlash(path))
					if err := os.MkdirAll(filepath.Dir(dest), 0755); err == nil {
						inst.downloadFile(url, dest)
					}
				}
			}

			cp := []string{}
			cpOK := true
			for _, spec := range proc.Classpath {
				p := filepath.Join(libsDir, filepath.FromSlash(gradlePath(spec)))
				if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
					cp = append(cp, p)
				} else {
					cpOK = false
					lastErr = fmt.Errorf("classpath-бібліотека processor'а %s відсутня: %s", proc.Jar, p)
					break
				}
			}
			if !cpOK {
				if retry < maxRetries {
					continue
				}
				return lastErr
			}
			cp = append(cp, procJar)

			if inst.IsCancelRequested() {
				return ErrInstallCancelled
			}
			if err := runJavaProcessor(inst, procJar, mainClass, cp, args, 5*60); err != nil {
				lastErr = fmt.Errorf("processor %s завершився з помилкою: %w", proc.Jar, err)
				if retry < maxRetries {
					continue
				}
				return lastErr
			}

			if ok, missing := inst.processorOutputsValid(proc.Outputs, vars); !ok {
				inst.purgeBadProcessorOutputs(proc.Outputs, vars)
				lastErr = fmt.Errorf("processor %s відпрацював, але очікуваний файл не з'явився або має хибний хеш: %s", proc.Jar, missing)
				if retry < maxRetries {
					continue
				}
				return lastErr
			}

			lastErr = nil
			doneOutputs = append(doneOutputs, proc.Outputs)
			break
		}
		if lastErr != nil {
			return lastErr
		}
	}
	recordProcessorOutputs(doneOutputs, inst, vars)
	return nil
}

// interceptDownloadMojmaps перехоплює DOWNLOAD_MOJMAPS-processor.
func (inst *Installer) interceptDownloadMojmaps(args []string) (bool, error) {
	task := extractArgValue(args, "--task")
	if task != "DOWNLOAD_MOJMAPS" {
		return false, nil
	}
	side := extractArgValue(args, "--side")
	if side == "server" {
		return false, nil
	}
	version := extractArgValue(args, "--version")
	output := extractArgValue(args, "--output")
	if version == "" || output == "" {
		return false, nil
	}

	if fi, err := os.Stat(output); err == nil && fi.Size() > 0 {
		inst.log(fmt.Sprintf("Mojmap для %s вже існує, пропускаємо DOWNLOAD_MOJMAPS", version))
		return true, nil
	}

	body, err := inst.fetchURL(manifestURL)
	if err != nil {
		inst.log(fmt.Sprintf("DOWNLOAD_MOJMAPS: не вдалось завантажити version manifest (%v) — fallback на звичайний processor", err))
		return false, nil
	}
	var manifest VersionManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return false, nil
	}
	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == version {
			versionURL = v.URL
			break
		}
	}
	if versionURL == "" {
		inst.log(fmt.Sprintf("DOWNLOAD_MOJMAPS: версія %s не знайдена в manifest — fallback", version))
		return false, nil
	}

	vBody, err := inst.fetchURL(versionURL)
	if err != nil {
		return false, nil
	}
	var vObj VersionJSON
	if err := json.Unmarshal(vBody, &vObj); err != nil {
		return false, nil
	}

	mappingsURL := vObj.Downloads.ClientMappings.URL
	if mappingsURL == "" {
		inst.log("DOWNLOAD_MOJMAPS: немає client_mappings у version.json — fallback")
		return false, nil
	}

	inst.log(fmt.Sprintf("Завантаження client mappings для %s (перехоплення DOWNLOAD_MOJMAPS)...", version))
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return false, err
	}
	if err := inst.downloadFile(mappingsURL, output); err != nil {
		return false, fmt.Errorf("download mojmap: %w", err)
	}
	return true, nil
}

// extractArgValue шукає значення прапорця у плоскому списку args (["--task", "DOWNLOAD_MOJMAPS", ...]).
func extractArgValue(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// processorOutputsValid перевіряє.
func (inst *Installer) processorOutputsValid(outputs map[string]string, vars map[string]string) (bool, string) {
	if len(outputs) == 0 {
		return true, ""
	}
	for out, expectedSha1 := range outputs {
		p := inst.resolveProcValue(out, vars, nil)
		fi, err := os.Stat(p)
		if err != nil || fi.Size() == 0 {
			return false, p
		}
		sha1Literal := inst.resolveProcValue(expectedSha1, vars, nil)
		if len(sha1Literal) == 40 && isHex(sha1Literal) {
			actual, err := fsutil.SHA1File(p)
			if err != nil || !strings.EqualFold(actual, sha1Literal) {
				return false, p
			}
		}
	}
	return true, ""
}

// isHex перевіряє, що рядок складається лише з hex-символів.
func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// resolveProcValue підставляє змінні processors.
func (inst *Installer) resolveProcValue(literal string, vars map[string]string, zr *zip.ReadCloser) string {
	if literal == "" {
		return literal
	}
	if strings.HasPrefix(literal, "{") && strings.HasSuffix(literal, "}") {
		key := strings.TrimSuffix(strings.TrimPrefix(literal, "{"), "}")
		if v, ok := vars[key]; ok {
			return v
		}
		return literal
	}
	if strings.HasPrefix(literal, "'") && strings.HasSuffix(literal, "'") && len(literal) >= 2 {
		return literal[1 : len(literal)-1]
	}
	if strings.HasPrefix(literal, "[") && strings.HasSuffix(literal, "]") && len(literal) >= 2 {
		inner := replaceTokens(vars, literal[1:len(literal)-1])
		return filepath.Join(inst.baseDir, "libraries", filepath.FromSlash(gradlePath(inner)))
	}
	if zr != nil && (strings.HasPrefix(literal, "/") || strings.HasPrefix(literal, "data/")) {
		pathInZip := strings.TrimPrefix(literal, "/")
		for _, f := range zr.File {
			if f.Name == pathInZip {
				cacheKey := vars["__CACHE_KEY"]
				if cacheKey == "" {
					cacheKey = vars["MINECRAFT_VERSION"]
				}
				if cacheKey == "" {
					cacheKey = "unknown"
				}
				tmp := filepath.Join(inst.forgeCacheDir, sanitizeTempKey(cacheKey), filepath.FromSlash(pathInZip))
				if st, err := os.Stat(tmp); err == nil {
					if uint64(st.Size()) == f.UncompressedSize64 {
						return tmp
					}
					os.Remove(tmp)
				}
				rc, err := f.Open()
				if err != nil {
					break
				}
				os.MkdirAll(filepath.Dir(tmp), 0755)
				out, err := os.Create(tmp)
				if err != nil {
					rc.Close()
					break
				}
				_, cerr := io.Copy(out, rc)
				out.Close()
				rc.Close()
				if cerr == nil {
					return tmp
				}
				break
			}
		}
	}
	return replaceTokens(vars, literal)
}

// sanitizeTempKey прибирає символи, недопустимі у назвах тек Windows.
func sanitizeTempKey(key string) string {
	var sb strings.Builder
	for _, r := range key {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			sb.WriteByte('_')
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func replaceTokens(vars map[string]string, value string) string {
	var sb strings.Builder
	for x := 0; x < len(value); x++ {
		c := value[x]
		if c == '\\' && x+1 < len(value) && (value[x+1] == '{' || value[x+1] == '}' || value[x+1] == '\\') {
			sb.WriteByte(value[x+1])
			x++
		} else if c == '{' {
			var key strings.Builder
			matched := false
			for y := x + 1; y < len(value); y++ {
				if value[y] == '}' {
					if v, ok := vars[key.String()]; ok {
						sb.WriteString(v)
					} else {
						sb.WriteString("{" + key.String() + "}")
					}
					x = y
					matched = true
					break
				}
				key.WriteByte(value[y])
			}
			if !matched {
				sb.WriteByte(c)
			}
		} else {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

var gradlePathRe = regexp.MustCompile(`^([^:@]+):([^:@]+):([^:@]+)(?::([^:@]+))?(?:@([^:@]+))?$`)

// gradlePath перетворює maven-координати group:artifact:version[:classifier][@ext] на повний шлях у libraries/ разом з розширенням файлу.
func gradlePath(spec string) string {
	spec = strings.TrimSpace(spec)
	if strings.Contains(spec, "\\") || strings.Contains(spec, "/") {
		if strings.HasSuffix(spec, ".jar") {
			return strings.TrimPrefix(spec, "libraries/")
		}
	}
	m := gradlePathRe.FindStringSubmatch(spec)
	if m == nil {
		return spec
	}
	group, artifact, version, classifier, ext := m[1], m[2], m[3], m[4], m[5]
	if ext == "" {
		ext = "jar"
	}
	groupPath := strings.ReplaceAll(group, ".", "/")
	filename := fmt.Sprintf("%s-%s", artifact, version)
	if classifier != "" {
		filename += "-" + classifier
	}
	filename += "." + ext
	return fmt.Sprintf("%s/%s/%s/%s", groupPath, artifact, version, filename)
}

// mainClassFromJar читає Main-Class з MANIFEST.MF jar-файлу.
func mainClassFromJar(jarPath string) string {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, "META-INF/MANIFEST.MF") {
			rc, _ := f.Open()
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return ""
			}
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "Main-Class:") {
					return strings.TrimSpace(strings.TrimPrefix(line, "Main-Class:"))
				}
			}
		}
	}
	return ""
}

// runJavaProcessor запускає Java-процес (processor) з classpath та args.
func runJavaProcessor(inst *Installer, procJar, mainClass string, cp, args []string, timeoutSec int) error {
	javaBin := "java"
	if inst.procJava != "" {
		if _, err := os.Stat(inst.procJava); err == nil {
			javaBin = inst.procJava
		}
	}
	if inst.IsCancelRequested() {
		return ErrInstallCancelled
	}
	cmd := exec.Command(javaBin, append([]string{"-cp", strings.Join(cp, string(os.PathListSeparator)), mainClass}, args...)...)
	cmd.Dir = inst.baseDir
	hideConsoleWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s (output: %s)", err, strings.TrimSpace(out.String()))
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()

	var timeoutCh <-chan time.Time
	if timeoutSec > 0 {
		timeoutCh = time.After(time.Duration(timeoutSec) * time.Second)
	}

	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-waited:
			if err != nil {
				return fmt.Errorf("%s (output: %s)", err, strings.TrimSpace(out.String()))
			}
			return nil
		case <-timeoutCh:
			_ = cmd.Process.Kill()
			<-waited
			return fmt.Errorf("processor timeout after %d s (output: %s)", timeoutSec, strings.TrimSpace(out.String()))
		case <-tick.C:
			if inst.IsCancelRequested() {
				_ = cmd.Process.Kill()
				<-waited
				return ErrInstallCancelled
			}
		}
	}
}

// SetProcessorJava задає Java для запуску Forge processors (зазвичай та, яку лаунчер обрав для самої гри).
func (inst *Installer) SetProcessorJava(path string) { inst.procJava = path }

// fetchURL качає URL і повертає тіло.
func (inst *Installer) fetchURL(url string) ([]byte, error) {
	resp, err := inst.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d (%s)", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

// fetchURLWithRetry качає URL з retry логікою (3 спроби, експоненційна затримка).
func (inst *Installer) fetchURLWithRetry(url string, maxRetries int) ([]byte, error) {
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if attempt > 1 {
			inst.log(fmt.Sprintf("Повторна спроба %d/%d: %s", attempt, maxRetries, url))
		}

		resp, err := inst.client.Get(url)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return io.ReadAll(resp.Body)
			}
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if resp.StatusCode == http.StatusNotFound {
				return nil, fmt.Errorf("файл не знайдено (404): %s", url)
			}
		} else {
			lastErr = err
		}

		if attempt < maxRetries {
			delay := time.Duration(attempt) * 2 * time.Second
			inst.log(fmt.Sprintf("Затримка %v перед наступною спробою...", delay))
			time.Sleep(delay)
		}
	}

	return nil, fmt.Errorf("не вдалося завантажити після %d спроб: %w", maxRetries, lastErr)
}

// fetchURLWithFallback пробує завантажити з кількох fallback URLs.
func (inst *Installer) fetchURLWithFallback(baseURLs []string, suffix string, maxRetries int) ([]byte, error) {
	var lastErr error

	for i, baseURL := range baseURLs {
		fullURL := baseURL + suffix
		if i > 0 {
			inst.log(fmt.Sprintf("Fallback %d/%d: %s", i+1, len(baseURLs), fullURL))
		}

		body, err := inst.fetchURLWithRetry(fullURL, maxRetries)
		if err == nil {
			if i > 0 {
				inst.log(fmt.Sprintf("Успішно завантажено з fallback URL: %s", baseURL))
			}
			return body, nil
		}

		inst.log(fmt.Sprintf("Помилка (%s): %v", baseURL, err))
		lastErr = err
	}

	return nil, fmt.Errorf("не вдалося завантажити з жодного з %d URLs: %w", len(baseURLs), lastErr)
}

// downloadIfMissing качає файл, якщо його ще немає.
func (inst *Installer) downloadIfMissing(url, dest string) error {
	return inst.downloadIfMissingAny([]string{url}, dest)
}

// downloadIfMissingAny качає файл з першого успішного кандидата.
func (inst *Installer) downloadIfMissingAny(urls []string, dest string) error {
	if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}

	var lastErr error
	for _, url := range urls {
		inst.log(fmt.Sprintf("Спроба завантажити: %s", url))
		if err := inst.downloadFile(url, dest); err != nil {
			lastErr = err
			inst.log(fmt.Sprintf("  не вдалось (%v), пробую наступний кандидат", err))
			os.Remove(dest)
			continue
		}
		if strings.HasSuffix(strings.ToLower(dest), ".jar") {
			if zr, err := zip.OpenReader(dest); err != nil {
				os.Remove(dest)
				lastErr = fmt.Errorf("пошкоджений архів %s: %w", dest, err)
				continue
			} else {
				zr.Close()
			}
		}
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("немає жодного кандидата URL")
	}
	return lastErr
}

var _ = runtime.GOOS
