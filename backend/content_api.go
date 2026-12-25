package main

import (
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
	"strconv"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/fetch"
	"shaurma-launcher-backend/internal/modmatch"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/ttlcache"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/safedel"
)

var validContentDirs = map[string]bool{
	"mods": true, "resourcepacks": true, "shaderpacks": true, "datapacks": true,
}

const contentDisabledSuffix = ".disabled"

// errPackRunning — уніфікована перевірка «збірка зараз запущена» для операцій над контентом.
func (a *App) errPackRunning(packID string) error {
	if s := a.sessionsM.RunningOnBuild(packID); s != nil {
		return fmt.Errorf("збірка зараз запущена (акаунт %s). Закрийте гру і спробуйте ще раз", s.AccountName)
	}
	return nil
}

// isContentArchive — чи файл є архівом контенту (.zip/.jar; .disabled-суфікс попередньо зрізається).
func isContentArchive(fileName string) bool {
	base := strings.TrimSuffix(fileName, contentDisabledSuffix)
	switch strings.ToLower(filepath.Ext(base)) {
	case ".zip", ".jar":
		return true
	}
	return false
}

func (a *App) instanceContentDir(packID, contentDir string) string {
	return filepath.Join(a.gameDir(packID), contentDir)
}

func (a *App) contentDirErr(contentDir string) error {
	return fmt.Errorf("невідома тека контенту: %s (очікується mods/resourcepacks/shaderpacks/datapacks)", contentDir)
}

// instanceExists перевіряє, що збірка з таким ID існує на диску.
func (a *App) instanceExists(packID string) bool {
	if packID == "" {
		return false
	}
	dir := a.packDir(packID, "")
	_, err := os.Stat(dir)
	return err == nil
}

// CountContent — скільки файлів у теці контенту: список одразу займає своє місце, поки їхній вміст читається.
func (a *App) CountContent(packID, contentDir string) int {
	if !validContentDirs[contentDir] {
		return 0
	}
	dir := a.instanceContentDir(packID, contentDir)
	if contentDir == "mods" {
		dir = a.instanceModsDir(packID)
	}
	entries, _ := os.ReadDir(dir)
	n := 0
	for _, e := range entries {
		name := strings.TrimSuffix(strings.ToLower(e.Name()), ".disabled")
		if strings.HasPrefix(name, ".") || contentDir == "mods" && !strings.HasSuffix(name, ".jar") {
			continue
		}
		n++
	}
	return n
}

// ScanContentFiles повертає список встановленого контенту в теці .minecraft/<contentDir>/ збірки.
func (a *App) ScanContentFiles(packID, contentDir string) ([]model.ContentFileEntry, error) {
	if !validContentDirs[contentDir] {
		return nil, a.contentDirErr(contentDir)
	}
	dir := a.instanceContentDir(packID, contentDir)
	if !a.instanceExists(packID) {
		return []model.ContentFileEntry{}, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.ContentFileEntry{}, nil
		}
		return nil, err
	}
	out := make([]model.ContentFileEntry, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~") {
			continue
		}
		if contentDir != "mods" && !e.IsDir() && !isContentArchive(name) {
			continue
		}
		enabled := true
		fileName := name
		if strings.HasSuffix(name, contentDisabledSuffix) {
			enabled = false
			fileName = strings.TrimSuffix(name, contentDisabledSuffix)
		}
		display := fileName
		ext := filepath.Ext(fileName)
		if ext != "" && !e.IsDir() {
			display = strings.TrimSuffix(fileName, ext)
		}
		out = append(out, model.ContentFileEntry{
			FileName: name,
			Name:     display,
			Enabled:  enabled,
			IsDir:    e.IsDir(),
		})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && contentLess(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// contentLess — порядок: увімкнені перед вимкненими, далі за ім'ям (без урахування регістру).
func contentLess(x, y model.ContentFileEntry) bool {
	if x.Enabled != y.Enabled {
		return x.Enabled
	}
	return strings.ToLower(x.Name) < strings.ToLower(y.Name)
}

// ToggleContentFile увімкнює/вимикає файл контенту.
func (a *App) ToggleContentFile(packID, contentDir, fileName string, enabled bool) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	fileName = filepath.Base(fileName)
	dir := a.instanceContentDir(packID, contentDir)
	path := filepath.Join(dir, fileName)

	if contentDir == "mods" {
		return a.ToggleMod(packID, fileName, enabled)
	}
	a.invalidateContentResolve(packID, contentDir, fileName)

	twin := func(base string) string { return base + contentDisabledSuffix }

	if enabled {
		base := strings.TrimSuffix(fileName, contentDisabledSuffix)
		if _, err := os.Stat(filepath.Join(dir, base)); err == nil {
			return nil
		}
		disabledPath := filepath.Join(dir, base+contentDisabledSuffix)
		if _, err := os.Stat(disabledPath); err != nil {
			return fmt.Errorf("файл не знайдено: %s", fileName)
		}
		return os.Rename(disabledPath, filepath.Join(dir, base))
	}

	if strings.HasSuffix(fileName, contentDisabledSuffix) {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("файл не знайдено: %s", fileName)
		}
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		if _, terr := os.Stat(twin(path)); terr == nil {
			return nil
		}
		return fmt.Errorf("файл не знайдено: %s", fileName)
	}
	return os.Rename(path, twin(path))
}

// DeleteContentFile видаляє файл контенту (і його .disabled-двійник, якщо є).
func (a *App) DeleteContentFile(packID, contentDir, fileName string) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	if err := a.errPackRunning(packID); err != nil {
		return err
	}
	fileName = filepath.Base(fileName)
	dir := a.instanceContentDir(packID, contentDir)

	if contentDir == "mods" {
		return a.DeleteMod(packID, fileName)
	}
	a.invalidateContentResolve(packID, contentDir, fileName)

	paths := []string{filepath.Join(dir, fileName)}
	if strings.HasSuffix(fileName, contentDisabledSuffix) {
		paths = append(paths, filepath.Join(dir, strings.TrimSuffix(fileName, contentDisabledSuffix)))
	} else {
		paths = append(paths, filepath.Join(dir, fileName+contentDisabledSuffix))
	}
	var firstErr error
	for _, p := range paths {
		if err := safedel.RemoveAll(p); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// TransferContentFile переносить один ресурс у іншу збірку.
func (a *App) TransferContentFile(packID, contentDir, fileName, targetPackID string, overwrite bool) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	if err := a.errPackRunning(packID); err != nil {
		return err
	}
	if err := a.errPackRunning(targetPackID); err != nil {
		return err
	}
	fileName = filepath.Base(fileName)
	if !a.instanceExists(packID) {
		return fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if !a.instanceExists(targetPackID) {
		return fmt.Errorf("цільову збірку не знайдено: %s", targetPackID)
	}
	if packID == targetPackID {
		return fmt.Errorf("не можна перенести в ту саму збірку")
	}
	src := filepath.Join(a.instanceContentDir(packID, contentDir), fileName)
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("файл не знайдено: %s", fileName)
	}
	dstDir := a.instanceContentDir(targetPackID, contentDir)
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}
	dst := filepath.Join(dstDir, fileName)
	if _, err := os.Stat(dst); err == nil && !overwrite {
		return fmt.Errorf("у збірці «%s» уже є файл %s", targetPackID, fileName)
	}
	if err := copyContent(src, dst); err != nil {
		return err
	}
	return nil
}

// copyContent копіює файл або теку (для датапаків-тек) зі збереженням прав.
func copyContent(src, dst string) error {
	if err := safedel.RemoveAll(dst); err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyDir(src, dst)
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyFile(path, target)
	})
}

// OpenContentFolder відкриває теку .minecraft/<contentDir>/ збірки в системному файловому менеджері.
func (a *App) OpenContentFolder(packID, contentDir string) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	dir := a.instanceContentDir(packID, contentDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("не вдалось створити теку: %v", err)
	}
	if runtime.GOOS == "windows" {
		return exec.Command("explorer", dir).Start()
	}
	return xdgOpen(dir)
}

type contentResolveEntry struct {
	Sha1          string
	ProjectID     string
	Slug          string
	Source        string
	Version       string
	LatestVersion string
	HasUpdate     bool
	Author        string
	IconURL       string
}

// contentResolve — дані Modrinth про встановлений файл контенту (ключ: збірка|тека|файл|sha1).
var contentResolve = ttlcache.New[string, contentResolveEntry](15*time.Minute, 5000)

// contentResolveKey — ключ кешу.
func contentResolveKey(packID, contentDir, fileName, sha1 string) string {
	return packID + "|" + contentDir + "|" + fileName + "|" + sha1
}

func (a *App) invalidateContentResolve(packID, contentDir, fileName string) {
	prefix := packID + "|" + contentDir + "|" + fileName + "|"
	contentResolve.Edit(func(k string, _ *contentResolveEntry) bool { return !strings.HasPrefix(k, prefix) })
}

// resolveContentEntry знаходить встановлений файл контенту на Modrinth за SHA1 і повертає версійні поля.
func (a *App) resolveContentEntry(packID, contentDir, fileName, mcVersion string) (contentResolveEntry, bool) {
	res := contentResolveEntry{}
	dir := a.instanceContentDir(packID, contentDir)
	path := filepath.Join(dir, fileName)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return res, false
	}
	sha1, err := fsutil.SHA1File(path)
	if err != nil || sha1 == "" {
		return res, false
	}
	key := contentResolveKey(packID, contentDir, fileName, sha1)
	if e, ok := contentResolve.Get(key); ok {
		return e, true
	}

	v, err := a.modrinth.GetVersionByHash(sha1)
	if err != nil {
		return res, false
	}
	if v == nil || v.ProjectID == "" {
		if !a.resolveContentOnCurseForge(&res, path, mcVersion) {
			return res, false
		}
		res.Sha1 = sha1
		contentResolve.Set(key, res)
		return res, true
	}
	res.Sha1 = sha1
	res.ProjectID = v.ProjectID
	res.Source = "modrinth"
	res.Version = v.VersionNumber
	if latest, lerr := a.modrinth.LatestVersionFor(v.ProjectID, mcVersion, "", a.cfg.GetSettings().AllowAlphaBetaModUpdates); lerr == nil && latest != nil {
		normCur := modmatch.NormalizeDepName(res.Version)
		normLat := modmatch.NormalizeDepName(latest.VersionNumber)
		res.LatestVersion = latest.VersionNumber
		res.HasUpdate = normLat != "" && normCur != "" && normLat != normCur && latest.DatePublished > v.DatePublished
	}
	if p, perr := a.modrinth.GetProject(v.ProjectID); perr == nil && p != nil {
		res.Author = p.Title
		res.IconURL = p.IconURL
		res.Slug = p.Slug
	}

	contentResolve.Set(key, res)
	return res, true
}

// resolveContentOnCurseForge впізнає файл за відбитком CurseForge.
func (a *App) resolveContentOnCurseForge(res *contentResolveEntry, path, mcVersion string) bool {
	print, err := export.Murmur2Fingerprint(path)
	if err != nil {
		return false
	}
	client := a.cfClient()
	found, err := client.ResolveFingerprints([]string{print})
	m, ok := found[print]
	if err != nil || !ok {
		return false
	}
	res.Source, res.ProjectID, res.Version = "curseforge", strconv.Itoa(m.ProjectID), m.FileName
	if projects, err := client.GetProjectsByIDs([]int{m.ProjectID}); err == nil {
		if p, ok := projects[m.ProjectID]; ok {
			res.Author, res.IconURL, res.Slug = p.Name, p.CFLogoURL(), p.Slug
		}
	}
	if f, err := a.findCurseForgeFile(client, m.ProjectID, mcVersion, ""); err == nil && f != nil {
		res.LatestVersion = f.FileName
		res.HasUpdate = f.ID > m.FileID
	}
	return true
}

// RefreshContentUpdates сканує файли контенту в теці .minecraft/<contentDir>/ і підтягує для кожного з Modrinth версійні дані.
func (a *App) RefreshContentUpdates(packID, contentDir, mcVersion string) ([]model.ContentFileEntry, error) {
	files, err := a.ScanContentFiles(packID, contentDir)
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range files {
		if files[i].IsDir || contentDir == "mods" {
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			info, ok := a.resolveContentEntry(packID, contentDir, files[i].FileName, mcVersion)
			if !ok {
				return
			}
			files[i].Sha1 = info.Sha1
			files[i].ProjectID = info.ProjectID
			files[i].Slug = info.Slug
			files[i].Source = info.Source
			files[i].Version = info.Version
			files[i].LatestVersion = info.LatestVersion
			files[i].HasUpdate = info.HasUpdate
			files[i].Author = info.Author
			files[i].IconURL = info.IconURL
		})
	}
	wg.Wait()
	return files, nil
}

// GetContentVersions повертає список доступних версій встановленого ресурсу (модалка «Змінити версію»).
func (a *App) GetContentVersions(packID, contentDir, fileName, mcVersion string) []model.ModVersionOption {
	files, err := a.ScanContentFiles(packID, contentDir)
	if err != nil {
		return nil
	}
	var cur *model.ContentFileEntry
	for i := range files {
		if files[i].FileName == fileName {
			cur = &files[i]
			break
		}
	}
	if cur == nil {
		return nil
	}
	res, ok := a.resolveContentEntry(packID, contentDir, fileName, mcVersion)
	if !ok || res.ProjectID == "" {
		return nil
	}
	var opts []model.ModVersionOption
	if res.Source == "curseforge" {
		opts, err = a.curseForgeVersionOptions(atoiOr0(res.ProjectID), mcVersion)
	} else {
		opts, err = a.modrinth.AllVersionsFor(res.ProjectID, mcVersion, "")
	}
	if err != nil {
		return nil
	}
	baseName := strings.TrimSuffix(fileName, contentDisabledSuffix)
	for i := range opts {
		if res.Sha1 != "" && opts[i].Sha1 != "" && strings.EqualFold(opts[i].Sha1, res.Sha1) {
			opts[i].IsCurrent = true
		} else if opts[i].Filename != "" && strings.EqualFold(opts[i].Filename, baseName) {
			opts[i].IsCurrent = true
		} else if res.Version != "" && modmatch.NormalizeDepName(opts[i].VersionNumber) == modmatch.NormalizeDepName(res.Version) {
			opts[i].IsCurrent = true
		}
	}
	return opts
}

func (a *App) curseForgeVersionOptions(projectID int, mcVersion string) ([]model.ModVersionOption, error) {
	files, err := a.cfClient().GetModFiles(projectID, mcVersion, "")
	if err != nil {
		return nil, err
	}
	out := make([]model.ModVersionOption, 0, len(files))
	for _, f := range files {
		out = append(out, model.ModVersionOption{
			ID: strconv.Itoa(f.ID), Name: f.DisplayName, VersionNumber: f.FileName, VersionType: custompack.CFReleaseTypeName(f.ReleaseType),
			URL: f.DownloadURL, Filename: f.FileName, DatePublished: f.FileDate, Sha1: f.SHA1(),
		})
	}
	return out, nil
}

// InstallContentVersion завантажує обрану версію ресурсу і замінює нею поточний файл.
func (a *App) InstallContentVersion(packID, contentDir, fileName string, opt model.ModVersionOption) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	if err := a.errPackRunning(packID); err != nil {
		return err
	}
	if contentDir == "mods" {
		return a.InstallModVersion(packID, fileName, opt)
	}
	if opt.URL == "" || opt.Filename == "" {
		return fmt.Errorf("немає посилання на файл версії")
	}
	dir := a.instanceContentDir(packID, contentDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	opt.Filename = mods.SafeFileName(opt.Filename)
	tmp := filepath.Join(dir, "."+opt.Filename+".part")
	if err := downloadModFile(opt.URL, tmp, opt.Sha1); err != nil {
		return err
	}
	newName := opt.Filename
	if strings.HasSuffix(fileName, contentDisabledSuffix) {
		newName += contentDisabledSuffix
	}
	if err := swapContentFile(dir, tmp, fileName, newName); err != nil {
		return err
	}
	a.invalidateContentResolve(packID, contentDir, newName)
	a.invalidateContentResolve(packID, contentDir, fileName)
	return nil
}

// GetContentFileLink повертає URL сторінки ресурсу на Modrinth (для «Скопіювати посилання» у контекстному меню).
func (a *App) GetContentFileLink(packID, contentDir, fileName, mcVersion string) string {
	if info, ok := a.resolveContentEntry(packID, contentDir, fileName, mcVersion); ok {
		if info.Source == "curseforge" {
			return modmatch.PageURLWithType("curseforge", info.Slug, info.ProjectID, contentProjectType(contentDir))
		}
		if info.Source == "modrinth" && info.ProjectID != "" {
			if info.Slug != "" {
				return "https://modrinth.com/" + contentProjectType(contentDir) + "/" + info.Slug
			}
			return "https://modrinth.com/" + contentProjectType(contentDir) + "/" + info.ProjectID
		}
	}
	return ""
}

// GetContentProjectRef finds the catalog project of an installed content file, so its name can open the project page
// even before the background update check has resolved it.
func (a *App) GetContentProjectRef(packID, contentDir, fileName, mcVersion string) (ModProjectRef, error) {
	if info, ok := a.resolveContentEntry(packID, contentDir, fileName, mcVersion); ok && info.ProjectID != "" {
		return ModProjectRef{Source: info.Source, ProjectID: info.ProjectID}, nil
	}
	path := filepath.Join(a.instanceContentDir(packID, contentDir), fileName)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return ModProjectRef{}, nil
	}
	return a.exactModRef(path, "")
}

// contentProjectType — Modrinth-тип проєкту для теки контенту.
func contentProjectType(contentDir string) string {
	switch contentDir {
	case "resourcepacks":
		return "resourcepack"
	case "datapacks":
		return "datapack"
	case "shaderpacks":
		return "shader"
	}
	return ""
}

// PickContentFiles відкриває системний діалог вибору файлів контенту (resourcepacks/datapacks/shaderpacks).
func (a *App) PickContentFiles(contentDir string) ([]string, error) {
	label := "Оберіть файли"
	switch contentDir {
	case "resourcepacks":
		label = "Оберіть ресурспаки (.zip)"
	case "datapacks":
		label = "Оберіть датапаки (.zip)"
	case "shaderpacks":
		label = "Оберіть шейдери (.zip)"
	}
	files := bridgeDialogOpenFiles(label, map[string][]string{
		"Pack files (*.zip)": {"zip"},
	})
	return files, nil
}

// ImportContentFiles копіює файли (.zip) у теку контенту збірки.
func (a *App) ImportContentFiles(packID, contentDir string, paths []string) (ModImportResult, error) {
	res := ModImportResult{Imported: []string{}, Skipped: []string{}, Failed: []string{}}
	if !validContentDirs[contentDir] {
		return res, a.contentDirErr(contentDir)
	}
	if err := a.errPackRunning(packID); err != nil {
		return res, err
	}
	dir := a.instanceContentDir(packID, contentDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return res, err
	}
	for _, src := range paths {
		ext := strings.ToLower(filepath.Ext(src))
		if ext != ".zip" && ext != ".jar" {
			res.Skipped = append(res.Skipped, filepath.Base(src))
			continue
		}
		name := filepath.Base(src)
		dst := filepath.Join(dir, name)
		base := strings.TrimSuffix(name, ext)
		for i := 2; ; i++ {
			_, e1 := os.Stat(dst)
			_, e2 := os.Stat(dst + ".disabled")
			if os.IsNotExist(e1) && os.IsNotExist(e2) {
				break
			}
			dst = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
		}
		if err := copyFile(src, dst); err != nil {
			res.Failed = append(res.Failed, filepath.Base(src))
		} else {
			res.Imported = append(res.Imported, filepath.Base(dst))
		}
	}
	return res, nil
}

// CheckContentInBuilds перевіряє наявність файлу у всіх збірках.
func (a *App) CheckContentInBuilds(fileName, contentDir string) map[string]bool {
	result := map[string]bool{}
	views := a.GetBuilds()
	for _, v := range views {
		id := v.Build.ID
		dir := a.instanceContentDir(id, contentDir)
		base := strings.TrimSuffix(fileName, ".disabled")
		_, e1 := os.Stat(filepath.Join(dir, base))
		_, e2 := os.Stat(filepath.Join(dir, base+".disabled"))
		result[id] = !os.IsNotExist(e1) || !os.IsNotExist(e2)
	}
	return result
}

// SmartCopyContentFile розумно копіює ресурс в іншу збірку.
func (a *App) SmartCopyContentFile(srcPackID, contentDir, fileName, targetPackID, targetMcVersion string) error {
	if !validContentDirs[contentDir] {
		return a.contentDirErr(contentDir)
	}
	if err := a.errPackRunning(srcPackID); err != nil {
		return err
	}
	if err := a.errPackRunning(targetPackID); err != nil {
		return err
	}
	if srcPackID == targetPackID {
		return fmt.Errorf("не можна копіювати в ту саму збірку")
	}
	versions := a.GetContentVersions(srcPackID, contentDir, fileName, targetMcVersion)
	if len(versions) > 0 {
		targetDir := a.instanceContentDir(targetPackID, contentDir)
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			return err
		}
		v := versions[0]
		dst := filepath.Join(targetDir, mods.SafeFileName(v.Filename))
		return fetch.File(context.Background(), v.URL, dst, fetch.Options{Resume: true, KeepExisting: true})
	}
	return a.TransferContentFile(srcPackID, contentDir, fileName, targetPackID, false)
}
