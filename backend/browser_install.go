package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/fetch"
	"shaurma-launcher-backend/internal/mods"
	syncengine "shaurma-launcher-backend/internal/sync"
	"slices"
	"strconv"
	"strings"
	"time"

)

// BrowserInstallResult — результат встановлення контенту у збірку.
type BrowserInstallResult struct {
	PackID      string `json:"packId,omitempty"`
	FileName    string `json:"fileName,omitempty"`
	InstalledTo string `json:"installedTo,omitempty"`
	Message     string `json:"message"`
}

// InstallBrowserContent встановлює контент (мод/ресурспак/шейдер) у вибрану збірку.
func (a *App) InstallBrowserContent(packID, source, projectID, contentDir string, replace bool) (BrowserInstallResult, error) {
	return a.InstallBrowserContentVersion(packID, source, projectID, "", contentDir, replace)
}

// InstallBrowserContentVersion встановлює конкретну версію контенту у збірку (кнопка на сторінці проєкту).
func (a *App) InstallBrowserContentVersion(packID, source, projectID, versionID, contentDir string, replace bool) (BrowserInstallResult, error) {
	pack, ok := a.customPacks.Get(packID)
	var mcVersion, loaderType, packName string
	var whitelist []syncengine.WhitelistEntry
	if catalog.ProjectTypeForDir(contentDir) == "mod" {
		if err := a.modsLockedErr(packID, ""); err != nil {
			return BrowserInstallResult{}, err
		}
	}
	if ok {
		mcVersion, loaderType, packName = pack.MCVersion, pack.Loader, pack.Name
	} else {
		sp, err := a.packs.GetPackByID(packID)
		if err != nil {
			return BrowserInstallResult{}, fmt.Errorf("збірку не знайдено: %s", packID)
		}
		if catalog.ProjectTypeForDir(contentDir) == "mod" {
			if whitelist, err = a.packs.GetPackWhitelist(packID); err != nil {
				return BrowserInstallResult{}, fmt.Errorf("не вдалось перевірити білий список збірки: %w", err)
			}
			if !allowedByWhitelist(whitelist, source, projectID) {
				return BrowserInstallResult{}, fmt.Errorf("цей мод не дозволений білим списком збірки «%s»", sp.Name)
			}
		} else if contentDir != "resourcepacks" && contentDir != "shaderpacks" {
			return BrowserInstallResult{}, fmt.Errorf("у шаурма-збірку можна встановлювати ресурспаки, шейдери й дозволені моди")
		} else if !a.shaurmaPackInstalled(packID) {
			return BrowserInstallResult{}, fmt.Errorf("спершу завантаж збірку «%s»", sp.Name)
		}
		mcVersion, loaderType, packName = sp.MCVersion, sp.LoaderType, sp.Name
	}
	if replace || a.GetBrowserInstalledMap(packID)[projectID].ProjectID != "" {
		if err := a.errPackRunning(packID); err != nil {
			return BrowserInstallResult{}, err
		}
	}
	projectType := catalog.ProjectTypeForDir(contentDir)
	if projectType == "mod" && catalog.EffectiveLoader("mod", loaderType) == "" {
		return BrowserInstallResult{}, fmt.Errorf("збірка «%s» без лоадера: моди в ній не запускаються", packName)
	}
	versions, fileLoader, err := a.versionsForPack(packID, source, projectID, projectType, mcVersion, loaderType)
	if err != nil {
		return BrowserInstallResult{}, err
	}
	var v *catalog.Version
	if versionID != "" {
		for i := range versions {
			if versions[i].ID == versionID {
				v = &versions[i]
				break
			}
		}
		if v == nil {
			return BrowserInstallResult{}, fmt.Errorf("версія %s несумісна з Minecraft %s / %s збірки «%s»",
				versionID, mcVersion, loaderType, packName)
		}
	} else if len(versions) > 0 {
		v = catalog.PickBest(versions)
	}
	if v == nil {
		return BrowserInstallResult{}, fmt.Errorf("немає версій %s під Minecraft %s / %s для збірки «%s»",
			projectID, mcVersion, loaderType, packName)
	}
	fileURLs := a.versionDownloadURLs(source, projectID, v)
	if len(fileURLs) == 0 {
		return BrowserInstallResult{}, fmt.Errorf("версія %s не має посилання на завантаження", v.VersionNumber)
	}

	if whitelist != nil && source == "modrinth" {
		if err := a.checkShaurmaDependencies(packID, v.ID, whitelist); err != nil {
			return BrowserInstallResult{}, err
		}
	}

	destDir := filepath.Join(a.gameDir(packID), contentDir)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return BrowserInstallResult{}, err
	}
	fallbackExt := ".jar"
	if contentDir == "datapacks" || contentDir == "resourcepacks" {
		fallbackExt = ".zip"
	}
	fileName := mods.SafeFileNameOr(v.FileName, v.ID+fallbackExt)
	destFile := filepath.Join(destDir, fileName)
	if !replace {
		if _, err := os.Stat(destFile); err == nil {
			return BrowserInstallResult{}, fmt.Errorf("«%s» уже встановлено у збірці", fileName)
		}
	}
	old := a.oldProjectFiles(destDir, source, projectID, fileName)
	if len(old) > 0 {
		if err := a.errPackRunning(packID); err != nil {
			return BrowserInstallResult{}, err
		}
	}
	if err := a.downloadContentFileAny(fileURLs, destFile, v.SHA1, projectID, packID, v.FileName); err != nil {
		return BrowserInstallResult{}, fmt.Errorf("не вдалося завантажити: %w", err)
	}
	a.removeReplaced(destDir, fileName, old)
	var depsInstalled []string
	var depsErr error
	target := a.packDepTarget(packID, mcVersion, loaderType, whitelist)
	if fileLoader != loaderType {
		target.extraLoader = fileLoader
	}
	if source == "curseforge" {
		depsInstalled, depsErr = a.installCurseForgeBrowserDependencies(packID, destDir, projectID, v.ID, projectType, mcVersion, fileLoader)
	} else {
		depsInstalled, depsErr = a.installModrinthDeps(target, projectID, v.ID)
	}
	if depsErr != nil {
		a.logBrowserDepsErr(packID, projectID, v.VersionNumber, depsErr)
	}
	a.invalidateModUpdateCache(packID)
	a.InvalidateBrowserInstalledCache(packID)
	a.emit("mods:changed", packID)
	msg := "Встановлено"
	if len(depsInstalled) > 0 {
		msg += " + " + strings.Join(depsInstalled, ", ")
	}
	if depsErr != nil {
		msg += ". Не все потрібне встановилось: перевір залежності"
	}
	return BrowserInstallResult{
		PackID:      packID,
		FileName:    fileName,
		InstalledTo: contentDir + "/" + fileName,
		Message:     msg,
	}, nil
}

// versionsForPack — версії проєкту для збірки й лоадер, під який вони знайшлися: зі Sinytra Connector
// у Forge/NeoForge працюють і моди Fabric.
func (a *App) versionsForPack(packID, source, projectID, projectType, mcVersion, loader string) ([]catalog.Version, string, error) {
	versions, err := a.GetBrowserVersionSummaries(source, projectID, projectType, mcVersion, loader)
	if err != nil || len(versions) > 0 || projectType != "mod" {
		return versions, loader, err
	}
	for _, extra := range a.extraLoadersForPack(packID, loader) {
		if more, err := a.GetBrowserVersionSummaries(source, projectID, projectType, mcVersion, extra); err == nil && len(more) > 0 {
			return more, extra, nil
		}
	}
	return versions, loader, nil
}

// packDepTarget — куди у збірці ставити залежності. У шаурма-збірку моди потрапляють лише за білим списком,
// тож разом із ресурспаком чи шейдером чужих модів не додаємо.
func (a *App) packDepTarget(packID, mcVersion, loader string, whitelist []syncengine.WhitelistEntry) depTarget {
	t := depTarget{id: packID, base: a.gameDir(packID), mcVersion: mcVersion, loader: loader, jarDir: "mods"}
	_, own := a.customPacks.Get(packID)
	if catalog.EffectiveLoader("mod", loader) == "" || (!own && whitelist == nil) || a.modsLockedErr(packID, "") != nil {
		t.jarDir = ""
	}
	return t
}

func (a *App) installDatapackDeps(packID, source, projectID, versionID, mcVersion, loader string) ([]string, error) {
	if source != "modrinth" {
		return nil, nil
	}
	return a.installModrinthDeps(a.packDepTarget(packID, mcVersion, loader, nil), projectID, versionID)
}

func allowedByWhitelist(entries []syncengine.WhitelistEntry, source, projectID string) bool {
	return slices.ContainsFunc(entries, func(e syncengine.WhitelistEntry) bool { return e.Platform == source && e.ProjectID == projectID })
}

// shaurmaPackInstalled — чи завантажено збірку. До того тек немає, і створена заздалегідь тека завадила б
// отримати ресурспаки самої збірки.
func (a *App) shaurmaPackInstalled(packID string) bool {
	return a.syncStateStore().Load(packID).Stage != syncengine.StageNone
}

// checkShaurmaDependencies: бібліотеку, якої немає ні у збірці, ні в білому списку, перевірка файлів
// видалила б перед запуском, і гра впала б. Краще сказати про це до встановлення.
func (a *App) checkShaurmaDependencies(packID, versionID string, whitelist []syncengine.WhitelistEntry) error {
	full, err := a.modrinth.GetVersionFull(versionID)
	if err != nil {
		return fmt.Errorf("не вдалося перевірити, чого потребує мод: %w", err)
	}
	installed := a.GetBrowserInstalledMap(packID)
	var missing []string
	for _, dep := range full.Dependencies {
		if dep.Type != "required" {
			continue
		}
		id, name := dep.ProjectID, dep.ProjectID
		if id == "" && dep.VersionID != "" {
			if v, err := a.modrinth.GetVersionFull(dep.VersionID); err == nil {
				id, name = v.ProjectID, v.ProjectID
			}
		}
		if id == "" || installed[id].ProjectID != "" || allowedByWhitelist(whitelist, "modrinth", id) {
			continue
		}
		if p, err := a.modrinth.GetProject(id); err == nil && p.Title != "" {
			name = p.Title
		}
		missing = append(missing, name)
	}
	if len(missing) > 0 {
		return fmt.Errorf("цьому моду потрібні %s, а білий список збірки їх не дозволяє", strings.Join(missing, ", "))
	}
	return nil
}

// InstallDatapackToWorlds встановлює датапак в один або кілька світів збірки одразу.
func (a *App) InstallDatapackToWorlds(packID string, worlds []string, source, projectID, versionID string) (BrowserInstallResult, error) {
	uniq := make([]string, 0, len(worlds))
	seen := map[string]bool{}
	for _, w := range worlds {
		w = strings.TrimSpace(w)
		if w == "" || seen[w] {
			continue
		}
		if w == "." || w == ".." || strings.ContainsAny(w, "/\\") {
			return BrowserInstallResult{}, fmt.Errorf("некоректна назва світу: %q", w)
		}
		seen[w] = true
		uniq = append(uniq, w)
	}
	if packID == "" || len(uniq) == 0 {
		return BrowserInstallResult{}, fmt.Errorf("не вказано збірку або жоден світ")
	}
	pack, ok := a.customPacks.Get(packID)
	if !ok {
		return BrowserInstallResult{}, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	versions, err := a.GetBrowserProjectVersions(source, projectID, "datapack", pack.MCVersion, "")
	if err != nil {
		return BrowserInstallResult{}, err
	}
	var v *catalog.Version
	if versionID != "" {
		for i := range versions {
			if versions[i].ID == versionID {
				v = &versions[i]
				break
			}
		}
		if v == nil {
			return BrowserInstallResult{}, fmt.Errorf("версія %s несумісна з Minecraft %s збірки «%s»",
				versionID, pack.MCVersion, pack.Name)
		}
	} else if len(versions) > 0 {
		v = catalog.PickBest(versions)
	}
	if v == nil {
		return BrowserInstallResult{}, fmt.Errorf("немає версій датапака під Minecraft %s для збірки «%s»",
			pack.MCVersion, pack.Name)
	}
	fileURLs := a.versionDownloadURLs(source, projectID, v)
	if len(fileURLs) == 0 {
		return BrowserInstallResult{}, fmt.Errorf("версія %s не має посилання на завантаження", v.VersionNumber)
	}

	tmp, err := os.CreateTemp("", "shaurma-datapack-*.zip")
	if err != nil {
		return BrowserInstallResult{}, err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)
	if err := a.downloadContentFileAny(fileURLs, tmpPath, v.SHA1, projectID, packID, v.FileName); err != nil {
		return BrowserInstallResult{}, fmt.Errorf("не вдалося завантажити: %w", err)
	}

	base := a.gameDir(packID)
	fileName := mods.SafeFileNameOr(v.FileName, v.VersionNumber+".zip")
	installedTo := make([]string, 0, len(uniq))
	for _, w := range uniq {
		worldDP := filepath.Join(base, "saves", w, "datapacks")
		if err := os.MkdirAll(worldDP, 0755); err != nil {
			if len(installedTo) > 0 {
				return BrowserInstallResult{}, fmt.Errorf("не вдалося створити теку світу «%s»: %w (вже встановлено у: %s)", w, err, strings.Join(installedTo, "; "))
			}
			return BrowserInstallResult{}, fmt.Errorf("не вдалося створити теку datapacks світу «%s»: %w", w, err)
		}
		destFile := filepath.Join(worldDP, fileName)
		in, err := os.Open(tmpPath)
		if err != nil {
			return BrowserInstallResult{}, err
		}
		out, err := os.Create(destFile)
		if err != nil {
			in.Close()
			if len(installedTo) > 0 {
				return BrowserInstallResult{}, fmt.Errorf("не вдалося створити файл у світі «%s»: %w (вже встановлено у: %s)", w, err, strings.Join(installedTo, "; "))
			}
			return BrowserInstallResult{}, err
		}
		if _, err := io.Copy(out, in); err != nil {
			in.Close()
			out.Close()
			os.Remove(destFile)
			if len(installedTo) > 0 {
				return BrowserInstallResult{}, fmt.Errorf("не вдалося скопіювати у світ «%s»: %w (вже встановлено у: %s)", w, err, strings.Join(installedTo, "; "))
			}
			return BrowserInstallResult{}, fmt.Errorf("не вдалося скопіювати у світ «%s»: %w", w, err)
		}
		if cerr := out.Close(); cerr != nil {
			in.Close()
			os.Remove(destFile)
			return BrowserInstallResult{}, fmt.Errorf("не вдалося завершити запис у світ «%s»: %w", w, cerr)
		}
		in.Close()
		installedTo = append(installedTo, "saves/"+w+"/datapacks/"+fileName)
	}

	depsInstalled, depsErr := a.installDatapackDeps(packID, source, projectID, v.ID, pack.MCVersion, pack.Loader)
	if depsErr != nil {
		a.logBrowserDepsErr(packID, projectID, v.VersionNumber, depsErr)
	}
	a.invalidateModUpdateCache(packID)
	a.InvalidateBrowserInstalledCache(packID)
	a.emit("mods:changed", packID)
	var msg string
	if len(uniq) == 1 {
		msg = "Встановлено у світ «" + uniq[0] + "»"
	} else {
		msg = "Встановлено у світи: " + strings.Join(uniq, ", ")
	}
	if len(depsInstalled) > 0 {
		msg += " + " + strings.Join(depsInstalled, ", ")
	}
	return BrowserInstallResult{
		PackID:      packID,
		FileName:    v.FileName,
		InstalledTo: strings.Join(installedTo, "; "),
		Message:     msg,
	}, nil
}

// logBrowserDepsErr логує помилку встановлення залежності/companion-файла.
func (a *App) logBrowserDepsErr(packID, projectID, versionNumber string, err error) {
	if err == nil {
		return
	}
	fmt.Printf("[browser] збірка %s: залежність %s (%s) не встановлена: %v\n", packID, projectID, versionNumber, err)
}

// emitBrowserProgress шле подію прогресу встановлення контенту.
func (a *App) emitBrowserProgress(projectID, packID, fileName string, downloaded, total int64) {
	percent := 0
	if total > 0 {
		percent = int(downloaded * 100 / total)
		if percent > 100 {
			percent = 100
		}
	}
	a.emit("browser:progress", map[string]interface{}{
		"projectId":  projectID,
		"packId":     packID,
		"fileName":   fileName,
		"downloaded": downloaded,
		"total":      total,
		"percent":    percent,
	})
}

func atoiOr0(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// downloadContentFile завантажує файл з каталогу й показує прогрес в інтерфейсі.
func (a *App) downloadContentFile(url, dest, sha1, projectID, packID, fileName string) error {
	return fetch.File(context.Background(), url, dest, a.contentFetchOptions(sha1, projectID, packID, fileName))
}

// downloadContentFileAny пробує дзеркала файлу каталогу по черзі.
func (a *App) downloadContentFileAny(urls []string, dest, sha1, projectID, packID, fileName string) error {
	return fetch.FirstOf(context.Background(), urls, dest, a.contentFetchOptions(sha1, projectID, packID, fileName))
}

func (a *App) contentFetchOptions(sha1, projectID, packID, fileName string) fetch.Options {
	return fetch.Options{
		Timeout:  10 * time.Minute,
		SHA1:     sha1,
		Progress: func(done, total int64) { a.emitBrowserProgress(projectID, packID, fileName, done, total) },
	}
}
