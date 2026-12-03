package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/catalog"
	"shaurma-launcher-backend/internal/fetch"
	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/mods"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/api"
)

// BrowserInstallResult — результат встановлення контенту у збірку.
type BrowserInstallResult struct {
	PackID      string `json:"packId,omitempty"`
	FileName    string `json:"fileName,omitempty"`
	InstalledTo string `json:"installedTo,omitempty"`
	Message     string `json:"message"`
}

// removeOldProjectFiles видаляє з теки destDir старі файли того самого проєкту.
func (a *App) removeOldProjectFiles(destDir, projectID, newFileName string) {
	entries, err := os.ReadDir(destDir)
	if err != nil || len(entries) == 0 {
		return
	}
	newSlug := slugFromFileName(newFileName)

	type cand struct {
		full string
		sha1 string
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() || e.Name() == newFileName {
			continue
		}
		full := filepath.Join(destDir, e.Name())
		st, err := e.Info()
		if err != nil || st.Size() > 256*1024*1024 {
			continue
		}
		h, err := fsutil.SHA1File(full)
		if err != nil {
			continue
		}
		cands = append(cands, cand{full: full, sha1: h})
	}
	if len(cands) == 0 {
		return
	}
	hashes := make([]string, 0, len(cands))
	for _, c := range cands {
		hashes = append(hashes, c.sha1)
	}
	byHash, hashErr := a.modrinth.GetVersionsByHashes(hashes)

	for _, c := range cands {
		if hashErr == nil {
			if v, ok := byHash[c.sha1]; ok && v.ProjectID != "" && v.ProjectID == projectID {
				_ = os.Remove(c.full)
				continue
			}
		}
		if newSlug != "" {
			if slug := slugFromFileName(filepath.Base(c.full)); slug != "" && slug == newSlug {
				_ = os.Remove(c.full)
			}
		}
	}
}

// InstallBrowserContent встановлює контент (мод/ресурспак/шейдер) у вибрану збірку.
func (a *App) InstallBrowserContent(packID, source, projectID, contentDir string, replace bool) (BrowserInstallResult, error) {
	return a.InstallBrowserContentVersion(packID, source, projectID, "", contentDir, replace)
}

// InstallBrowserContentVersion встановлює конкретну версію контенту у збірку (кнопка на сторінці проєкту).
func (a *App) InstallBrowserContentVersion(packID, source, projectID, versionID, contentDir string, replace bool) (BrowserInstallResult, error) {
	pack, ok := a.customPacks.Get(packID)
	var mcVersion, loaderType, packName string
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
		if catalog.ProjectTypeForDir(contentDir) != "mod" {
			return BrowserInstallResult{}, fmt.Errorf("у шаурма-збірку можна встановлювати лише дозволені моди")
		}
		entries, err := a.packs.GetPackWhitelist(packID)
		if err != nil {
			return BrowserInstallResult{}, fmt.Errorf("не вдалось перевірити білий список збірки: %w", err)
		}
		allowed := false
		for i := range entries {
			if entries[i].Platform == source && entries[i].ProjectID == projectID {
				allowed = true
				break
			}
		}
		if !allowed {
			return BrowserInstallResult{}, fmt.Errorf("цей мод не дозволений білим списком збірки «%s»", sp.Name)
		}
		mcVersion, loaderType, packName = sp.MCVersion, sp.LoaderType, sp.Name
	}
	if replace || a.GetBrowserInstalledMap(packID)[projectID].ProjectID != "" {
		if err := a.errPackRunning(packID); err != nil {
			return BrowserInstallResult{}, err
		}
	}
	versions, err := a.GetBrowserProjectVersions(source, projectID, catalog.ProjectTypeForDir(contentDir), mcVersion, loaderType)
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

	destDir := filepath.Join(a.gameDir(packID), contentDir)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return BrowserInstallResult{}, err
	}
	fallbackExt := ".jar"
	if contentDir == "datapacks" || contentDir == "resourcepacks" {
		fallbackExt = ".zip"
	}
	destFile := filepath.Join(destDir, mods.SafeFileNameOr(v.FileName, v.VersionNumber+fallbackExt))
	if !replace {
		if _, err := os.Stat(destFile); err == nil {
			return BrowserInstallResult{}, fmt.Errorf("файл %s уже існує у збірці — оберіть «Замінити»", v.FileName)
		}
	}
	if err := a.downloadContentFileAny(fileURLs, destFile, v.SHA1, projectID, packID, v.FileName); err != nil {
		return BrowserInstallResult{}, fmt.Errorf("не вдалося завантажити: %w", err)
	}
	a.removeOldProjectFiles(destDir, projectID, filepath.Base(destFile))
	var depsInstalled []string
	var depsErr error
	if source == "curseforge" {
		depsInstalled, depsErr = a.installCurseForgeBrowserDependencies(packID, destDir, projectID, v.ID, catalog.ProjectTypeForDir(contentDir), mcVersion, loaderType)
	} else {
		depsInstalled, depsErr = a.installBrowserVersionDeps(packID, source, v.ID, catalog.ProjectTypeForDir(contentDir), mcVersion, loaderType, contentDir)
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
	return BrowserInstallResult{
		PackID:      packID,
		FileName:    v.FileName,
		InstalledTo: contentDir + "/" + v.FileName,
		Message:     msg,
	}, nil
}

// installBrowserVersionDeps встановлює разом з головним файлом версії:.
func (a *App) installBrowserVersionDeps(packID, source, versionID, projectType, mcVersion, loader, contentDir string) ([]string, error) {
	if source != "modrinth" {
		return nil, nil
	}
	full, err := a.modrinth.GetVersionFull(versionID)
	if err != nil {
		return nil, fmt.Errorf("не вдалося отримати залежності версії %s: %w", versionID, err)
	}
	base := a.gameDir(packID)
	var installed []string
	seen := map[string]bool{versionID: true}

	var walk func(fv *api.FullVersion) error
	walk = func(fv *api.FullVersion) error {
		for _, f := range fv.Files {
			if f.FileType != "required-resource-pack" {
				continue
			}
			destDir := filepath.Join(base, "resourcepacks")
			if err := os.MkdirAll(destDir, 0755); err != nil {
				return err
			}
			dest := filepath.Join(destDir, mods.SafeFileNameOr(f.Filename, "resourcepack.zip"))
			if _, err := os.Stat(dest); err == nil {
				continue
			}
			if err := a.downloadContentFile(f.URL, dest, f.Sha1, fv.ProjectID, packID, f.Filename); err != nil {
				a.logBrowserDepsErr(packID, fv.ProjectID, fv.VersionNumber, fmt.Errorf("companion-ресурспак %s: %w", f.Filename, err))
				continue
			}
			installed = append(installed, "resourcepacks/"+f.Filename)
		}
		for _, dep := range fv.Dependencies {
			if dep.Type != "required" {
				continue
			}
			depFull, depVersion, err := a.resolveBrowserDependency(packID, projectType, mcVersion, loader, dep)
			if err != nil {
				a.logBrowserDepsErr(packID, fv.ProjectID, fv.VersionNumber, err)
				continue
			}
			if depFull == nil || seen[depVersion] {
				continue
			}
			seen[depVersion] = true
			file := depFull.PrimaryFile()
			if file == nil || file.URL == "" {
				continue
			}
			destDir := filepath.Join(base, "mods")
			if err := os.MkdirAll(destDir, 0755); err != nil {
				return err
			}
			dest := filepath.Join(destDir, mods.SafeFileNameOr(file.Filename, depVersion+".jar"))
			if _, err := os.Stat(dest); err != nil {
				if err := a.downloadContentFile(file.URL, dest, file.Sha1, depFull.ProjectID, packID, file.Filename); err != nil {
					a.logBrowserDepsErr(packID, depFull.ProjectID, depFull.VersionNumber, err)
					continue
				}
				installed = append(installed, file.Filename)
			}
			if err := walk(depFull); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(full); err != nil {
		return installed, err
	}
	return installed, nil
}

// resolveBrowserDependency знаходить повну версію required-залежності.
func (a *App) resolveBrowserDependency(packID, projectType, mcVersion, loader string, dep api.FullVersionDependency) (*api.FullVersion, string, error) {
	if dep.VersionID != "" {
		v, err := a.modrinth.GetVersionFull(dep.VersionID)
		if err != nil {
			return nil, dep.VersionID, fmt.Errorf("залежність %s: %w", dep.VersionID, err)
		}
		return v, dep.VersionID, nil
	}
	if dep.ProjectID == "" {
		return nil, "", nil
	}
	versions, err := a.GetBrowserProjectVersions("modrinth", dep.ProjectID, projectType, mcVersion, loader)
	if err != nil || len(versions) == 0 {
		return nil, "", fmt.Errorf("залежність %s: немає версій під Minecraft %s / %s збірки «%s»", dep.ProjectID, mcVersion, loader, packID)
	}
	best := catalog.PickBest(versions)
	if best == nil {
		best = &versions[0]
	}
	v, err := a.modrinth.GetVersionFull(best.ID)
	if err != nil {
		return nil, best.ID, fmt.Errorf("залежність %s: %w", dep.ProjectID, err)
	}
	return v, best.ID, nil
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

	depsInstalled, depsErr := a.installBrowserVersionDeps(packID, source, v.ID, "datapack", pack.MCVersion, "", "datapacks")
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
