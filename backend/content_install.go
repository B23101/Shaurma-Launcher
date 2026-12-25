// content_install.go — спільне для збірок і серверів: заміна старої версії та обов'язкові залежності контенту з каталогу.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/mods"
	"slices"
	"strconv"
	"strings"
)

var fileVersionTail = regexp.MustCompile(`(?i)[-_+ ]*(?:mc|v)?\d+(?:\.\d+|[-_+]).*$`)

// filePlatform — позначка платформи в назві: автори міняють її між версіями («-bukkit» → «-paper»).
var filePlatform = regexp.MustCompile(`[-_+ ](?:bukkit|spigot|paper|purpur|folia|velocity|fabric|forge|neoforge|quilt|mc)(?:[-_+ ]|$)`)

// jarStem — назва файлу без версії й платформи: «LuckPerms-Bukkit-5.4.jar» → «luckperms».
func jarStem(name string) string {
	name = strings.ToLower(name)
	for strings.HasSuffix(name, ".disabled") {
		name = strings.TrimSuffix(name, ".disabled")
	}
	name = strings.TrimSuffix(strings.TrimSuffix(name, ".jar"), ".zip")
	name = filePlatform.ReplaceAllString(fileVersionTail.ReplaceAllString(name, ""), "-")
	return strings.TrimRight(name, "-_+ ")
}

func isContentFile(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".disabled")
	return strings.HasSuffix(name, ".jar") || strings.HasSuffix(name, ".zip")
}

// oldProjectFiles — файли інших версій того самого проєкту. Окремі модулі проєкту (EssentialsXChat поруч з EssentialsX)
// сюди не потрапляють: замінюємо лише той самий файл — головний у своїй версії або з тією самою назвою.
func (a *App) oldProjectFiles(dir, source, projectID, newName string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	byKey := map[string][]string{} // sha1 (Modrinth) або відбиток (CurseForge) → файли
	var keys []string
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() || strings.EqualFold(e.Name(), newName) || !isContentFile(e.Name()) || info.Size() > 256<<20 {
			continue
		}
		full := filepath.Join(dir, e.Name())
		key := ""
		if source == "curseforge" {
			key, err = export.Murmur2Fingerprint(full)
		} else {
			key, err = fsutil.SHA1File(full)
		}
		if err != nil {
			continue
		}
		if byKey[key] == nil {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], full)
	}
	if len(keys) == 0 {
		return nil
	}
	stem := jarStem(newName)
	var out []string
	if source == "curseforge" {
		found, err := a.cfClient().ResolveFingerprints(keys)
		if err != nil {
			return nil
		}
		for key, m := range found {
			for _, full := range byKey[key] {
				if strconv.Itoa(m.ProjectID) == projectID && jarStem(filepath.Base(full)) == stem {
					out = append(out, full)
				}
			}
		}
		return out
	}
	found, err := a.modrinth.GetVersionsByHashes(keys)
	if err != nil {
		return nil
	}
	for key, v := range found {
		if v == nil || v.ProjectID != projectID {
			continue
		}
		primary := v.PrimaryFile()
		for _, full := range byKey[key] {
			if (primary != nil && primary.Sha1 == key) || jarStem(filepath.Base(full)) == stem {
				out = append(out, full)
			}
		}
	}
	return out
}

// sameModFiles — увімкнені jar з тим самим ID мода, що й у newName (той самий мод з іншої платформи).
func (a *App) sameModFiles(dir, newName string) []string {
	if a.modMgr == nil || !strings.HasSuffix(strings.ToLower(newName), ".jar") {
		return nil
	}
	id := a.modMgr.ModIdentityOf(filepath.Join(dir, newName)).ID
	entries, err := os.ReadDir(dir)
	if id == "" || id == "examplemod" || err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || strings.EqualFold(e.Name(), newName) || !strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
			continue
		}
		if full := filepath.Join(dir, e.Name()); a.modMgr.ModIdentityOf(full).ID == id {
			out = append(out, full)
		}
	}
	return out
}

// removeReplaced прибирає старі версії щойно встановленого файлу: два jar одного мода не дають запуститися.
func (a *App) removeReplaced(dir, newName string, old []string) {
	for _, path := range append(old, a.sameModFiles(dir, newName)...) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Printf("[browser] стара версія %s не видалилась: %v", filepath.Base(path), err)
		}
	}
}

// depTarget — куди ставляться залежності.
type depTarget struct {
	id                string // для прогресу в інтерфейсі
	base              string // тека гри або сервера
	mcVersion, loader string
	extraLoader       string // чиї моди теж працюють (Fabric через Sinytra Connector)
	jarDir            string // тека модів чи плагінів; порожня — моди сюди ставити не можна
	pluginOrServer    bool   // сервер: лише jar, клієнтське пропускаємо
}

// dirFor — тека для залежності такого типу ("" — не ставимо).
func (t depTarget) dirFor(projectType string) string {
	switch projectType {
	case "mod", "plugin":
		return t.jarDir
	case "resourcepack":
		if !t.pluginOrServer {
			return "resourcepacks"
		}
	case "shader":
		if !t.pluginOrServer {
			return "shaderpacks"
		}
	}
	return ""
}

// Fabric API на Quilt замінює Quilted Fabric API (якщо він є для цієї версії гри), а на Forge і NeoForge з Connector —
// Forgified Fabric API.
const (
	fabricAPIProject        = "P7dR8mSH"
	quiltedFabricAPIProject = "qvIfYCYJ"
	forgifiedFabricAPI      = "Aqlf1Shp"
)

// installModrinthDeps ставить обов'язкові залежності версії, яких у цілі ще немає (у будь-якій версії).
func (a *App) installModrinthDeps(t depTarget, projectID string, versionIDs ...string) ([]string, error) {
	var queue []*api.FullVersion
	for _, id := range versionIDs {
		full, err := a.modrinth.GetVersionFull(id)
		if err != nil {
			return nil, fmt.Errorf("залежності версії %s: %w", id, err)
		}
		queue = append(queue, full)
	}
	present := map[string]bool{projectID: true}
	var hashes []string
	for _, dir := range []string{t.jarDir, t.dirFor("resourcepack"), t.dirFor("shader")} {
		if dir == "" {
			continue
		}
		entries, _ := os.ReadDir(filepath.Join(t.base, dir))
		for _, e := range entries {
			if e.IsDir() || strings.HasSuffix(e.Name(), ".disabled") || !isContentFile(e.Name()) {
				continue
			}
			if h, err := fsutil.SHA1File(filepath.Join(t.base, dir, e.Name())); err == nil {
				hashes = append(hashes, h)
			}
		}
	}
	found, err := a.modrinth.GetVersionsByHashes(hashes)
	if err != nil {
		return nil, err
	}
	for _, v := range found {
		present[v.ProjectID] = true
	}
	present[fabricAPIProject] = present[fabricAPIProject] || present[quiltedFabricAPIProject] || present[forgifiedFabricAPI]

	var installed []string
	var errs []error
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if names, err := a.installCompanionPacks(t, cur); err != nil {
			errs = append(errs, err)
		} else {
			installed = append(installed, names...)
		}
		for _, dep := range cur.Dependencies {
			if dep.Type != "required" || (dep.ProjectID != "" && present[dep.ProjectID]) {
				continue
			}
			v, dir, err := a.dependencyFor(t, dep)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if v == nil || present[v.ProjectID] {
				continue
			}
			present[v.ProjectID] = true
			if dep.ProjectID != "" {
				present[dep.ProjectID] = true
			}
			file := v.PrimaryFile()
			if file == nil || file.URL == "" {
				errs = append(errs, fmt.Errorf("залежність %s без файлу", v.ProjectID))
				continue
			}
			destDir := filepath.Join(t.base, dir)
			name := mods.SafeFileNameOr(file.Filename, v.ID+".jar")
			if err := a.downloadContentFile(file.URL, filepath.Join(destDir, name), file.Sha1, v.ProjectID, t.id, name); err != nil {
				errs = append(errs, fmt.Errorf("залежність %s: %w", name, err))
				continue
			}
			if a.dropIfPresent(destDir, name) {
				continue
			}
			installed = append(installed, name)
			queue = append(queue, v)
		}
	}
	return installed, errors.Join(errs...)
}

// dropIfPresent прибирає щойно завантажену бібліотеку, якщо такий самий мод уже стоїть з іншої платформи.
func (a *App) dropIfPresent(dir, name string) bool {
	if len(a.sameModFiles(dir, name)) == 0 {
		return false
	}
	return os.Remove(filepath.Join(dir, name)) == nil
}

// installCompanionPacks — ресурспаки, які автор позначив обов'язковими для версії мода.
func (a *App) installCompanionPacks(t depTarget, v *api.FullVersion) ([]string, error) {
	dir := t.dirFor("resourcepack")
	if dir == "" {
		return nil, nil
	}
	var out []string
	var errs []error
	for _, f := range v.Files {
		if f.FileType != "required-resource-pack" {
			continue
		}
		name := mods.SafeFileNameOr(f.Filename, "resourcepack.zip")
		dest := filepath.Join(t.base, dir, name)
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		if err := a.downloadContentFile(f.URL, dest, f.Sha1, v.ProjectID, t.id, name); err != nil {
			errs = append(errs, fmt.Errorf("ресурспак %s: %w", name, err))
			continue
		}
		out = append(out, name)
	}
	return out, errors.Join(errs...)
}

// dependencyFor — версія залежності саме для цієї цілі та тека, куди її класти. Прив'язану автором версію беремо,
// лише якщо вона підходить грі й лоадеру; v == nil — залежність цілі не потрібна.
func (a *App) dependencyFor(t depTarget, dep api.FullVersionDependency) (v *api.FullVersion, dir string, err error) {
	projectID := dep.ProjectID
	var pinned *api.FullVersion
	if dep.VersionID != "" {
		pinned, err = a.modrinth.GetVersionFull(dep.VersionID)
		if err == nil {
			projectID = pinned.ProjectID
		} else if projectID == "" {
			return nil, "", fmt.Errorf("залежність %s: %w", dep.VersionID, err)
		}
	}
	if projectID == "" {
		return nil, "", nil
	}
	if projectID == fabricAPIProject && strings.EqualFold(t.loader, "quilt") {
		if list, qerr := a.GetBrowserVersionSummaries("modrinth", quiltedFabricAPIProject, "mod", t.mcVersion, "quilt"); qerr == nil && len(list) > 0 {
			projectID, pinned = quiltedFabricAPIProject, nil
		}
	}
	if projectID == fabricAPIProject && (strings.EqualFold(t.loader, "forge") || strings.EqualFold(t.loader, "neoforge")) {
		projectID, pinned = forgifiedFabricAPI, nil
	}
	project, err := a.modrinth.GetProjectDetail(projectID)
	if err != nil {
		return nil, "", fmt.Errorf("залежність %s: %w", projectID, err)
	}
	if dir = t.dirFor(project.ProjectType); dir == "" || (t.pluginOrServer && project.ServerSide == "unsupported") {
		return nil, "", nil
	}
	isJar := dir == t.jarDir
	if pinned != nil && (!isJar || api.LoaderFits(pinned.Loaders, t.loader)) && (t.mcVersion == "" || slices.Contains(pinned.GameVersions, t.mcVersion)) {
		return pinned, dir, nil
	}
	versions, err := a.GetBrowserVersionSummaries("modrinth", projectID, project.ProjectType, t.mcVersion, t.loader)
	if err != nil {
		return nil, "", fmt.Errorf("залежність %s: %w", project.Title, err)
	}
	if len(versions) == 0 && t.extraLoader != "" {
		if versions, err = a.GetBrowserVersionSummaries("modrinth", projectID, project.ProjectType, t.mcVersion, t.extraLoader); err != nil {
			return nil, "", fmt.Errorf("залежність %s: %w", project.Title, err)
		}
	}
	best := catalog.PickBest(versions)
	if best == nil {
		return nil, "", fmt.Errorf("залежність %s: немає версії для %s", project.Title, strings.TrimSpace(t.mcVersion+" "+t.loader))
	}
	v, err = a.modrinth.GetVersionFull(best.ID)
	return v, dir, err
}
