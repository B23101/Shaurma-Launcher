package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modstore"
	"strings"
	"unicode"
)

func (a *App) instanceModsDir(packID string) string {
	if t, ok := a.serverForModTarget(packID); ok {
		return t.modsDir()
	}
	return filepath.Join(a.gameDir(packID), "mods")
}

// modsBackupsDir — <тека контенту>-backup поруч із нею.
func (a *App) modsBackupsDir(packID string) string {
	dir := a.instanceModsDir(packID)
	return filepath.Join(filepath.Dir(dir), filepath.Base(dir)+"-backup")
}

// OpenModsFolder відкриває теку mods/ збірки в системному файловому менеджері.
func (a *App) OpenModsFolder(packID string) error {
	if packID == "" {
		return fmt.Errorf("не вказано packID")
	}
	dir := a.instanceModsDir(packID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("не вдалось створити теку модів: %v", err)
	}
	return openDirInExplorer(dir)
}

// RevealModFile відкриває Провідник із виділеним конкретним jar-файлом мода.
func (a *App) RevealModFile(packID, fileName string) error {
	if packID == "" || fileName == "" {
		return fmt.Errorf("не вказано packID/fileName")
	}
	abs := filepath.Join(a.instanceModsDir(packID), fileName)
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("файл мода не знайдено: %s", fileName)
	}
	return revealInExplorer(abs)
}

func (a *App) ScanModsFull(packID string) []model.ModEntry {
	mods, err := a.modMgr.ScanModsFull(a.instanceModsDir(packID))
	if err != nil {
		return []model.ModEntry{}
	}
	if mods == nil {
		mods = []model.ModEntry{}
	}
	a.attachDuplicateFlags(mods)
	a.annotatePackMods(packID, mods)
	if hs := modstore.HashedSet(a.instanceModsDir(packID)); len(hs) > 0 {
		for i := range mods {
			mods[i].Hashed = hs[mods[i].FileName]
		}
	}
	modmatch.StripIcons(mods)
	return mods
}

// getModIconsMaxBatch — скільки іконок можна попросити за один виклик.
const getModIconsMaxBatch = 64

// GetModIcons повертає data-URL іконок для вказаних файлів модів збірки (fileName -> dataURL).
func (a *App) GetModIcons(packID string, fileNames []string) map[string]string {
	out := make(map[string]string, len(fileNames))
	if packID == "" || len(fileNames) == 0 {
		return out
	}
	if len(fileNames) > getModIconsMaxBatch {
		fileNames = fileNames[:getModIconsMaxBatch]
	}
	modsDir := a.instanceModsDir(packID)
	for _, fn := range fileNames {
		if fn == "" || fn != filepath.Base(fn) {
			continue
		}
		jar := a.modMgr.ResolveJarPath(modsDir, fn)
		if jar == "" {
			continue
		}
		if icon := a.modMgr.IconDataOf(jar); icon != "" {
			out[fn] = icon
		}
	}
	return out
}

// modmatch.decodeURLTokens повертає ім'я файлу/версію з розкодованими URL-токенами.

// Повертає URL сторінки мода на Modrinth/CurseForge, щоб користувач міг швидко відкрити його в браузері.
func (a *App) GetModPageLink(packID, fileName, mcVersion, loader string) string {
	mods := a.ScanModsFull(packID)
	var m *model.ModEntry
	for i := range mods {
		if mods[i].FileName == fileName {
			m = &mods[i]
			break
		}
	}
	if m == nil {
		return ""
	}
	if m.ProjectSlug != "" || (m.ProjectID != "" && m.Source != "") {
		if url := modmatch.PageURL(m.Source, m.ProjectSlug, m.ProjectID); url != "" {
			return url
		}
	}
	if projID, ok := a.findModOnModrinth(m, mcVersion, loader); ok {
		if p, err := a.modrinth.GetProject(projID); err == nil && p != nil && p.Slug != "" {
			return "https://modrinth.com/mod/" + p.Slug
		}
	}
	if cf, err := a.findModOnCurseForge(m, mcVersion, loader); err == nil && cf != nil {
		if cf.Slug != "" {
			return "https://www.curseforge.com/minecraft/mc-mods/" + cf.Slug
		}
		if cf.ID > 0 {
			return fmt.Sprintf("https://www.curseforge.com/minecraft/mc-mods/%d", cf.ID)
		}
	}
	return ""
}

// ModProjectRef — джерело і ID проєкту мода (для переходу на його сторінку в Браузері контенту).
type ModProjectRef struct {
	Source    string `json:"source"`
	ProjectID string `json:"projectId"`
}

// GetModProjectRef знаходить проєкт мода за файлом збірки.
func (a *App) GetModProjectRef(packID, fileName, mcVersion, loader string) ModProjectRef {
	mods := a.mergeCachedUpdateInfo(packID, mcVersion, loader, a.ScanModsFull(packID))
	for i := range mods {
		m := &mods[i]
		if m.FileName != fileName {
			continue
		}
		if m.ProjectID != "" && m.Source != "" && m.Source != "unknown" {
			return ModProjectRef{Source: m.Source, ProjectID: m.ProjectID}
		}
		// Лише точний збіг за хешем: пошук за назвою відкривав сторінки чужих або неіснуючих модів.
		if m.Sha1 != "" {
			if v, err := a.modrinth.GetVersionByHash(m.Sha1); err == nil && v != nil && v.ProjectID != "" {
				return ModProjectRef{Source: "modrinth", ProjectID: v.ProjectID}
			}
		}
		break
	}
	return ModProjectRef{}
}

// removeModFileName видаляє конкретний jar і його .disabled-двійника.
func removeModFileName(modsDir, fileName string) {
	if fileName == "" {
		return
	}
	_ = os.Remove(filepath.Join(modsDir, fileName))
	_ = os.Remove(filepath.Join(modsDir, strings.TrimSuffix(fileName, ".disabled")))
	_ = os.Remove(filepath.Join(modsDir, fileName+".disabled"))
}

// removeModFilesByID видаляє усі файли мода з цим modId (і явний fileName).
func (a *App) removeModFilesByID(modsDir, modID, fileName string) {
	if fileName != "" {
		_ = os.Remove(filepath.Join(modsDir, fileName))
		_ = os.Remove(strings.TrimSuffix(filepath.Join(modsDir, fileName), ".disabled"))
	}
	if modID == "" {
		return
	}
	mods, err := a.modMgr.ScanModsFull(modsDir)
	if err != nil {
		return
	}
	for _, m := range mods {
		if m.ID == modID {
			_ = os.Remove(filepath.Join(modsDir, m.FileName))
			if strings.HasSuffix(m.FileName, ".jar") {
				_ = os.Remove(filepath.Join(modsDir, m.FileName+".disabled"))
			}
		}
	}
}

func (a *App) modsBusyErr(packID string) error {
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	if s := a.sessionsM.RunningOnBuild(packID); s != nil {
		return fmt.Errorf("неможливо змінити моди: збірка запущена (акаунт %s). Закрийте гру і спробуйте ще раз", s.AccountName)
	}
	return nil
}

func (a *App) DeleteMod(packID, fileName string) error {
	if err := a.modsBusyErr(packID); err != nil {
		return err
	}
	// Видалення мода з файлового джерела = відкріплення джерела разом із копією.
	if ok, err := a.packSourceStore(packID).UnlinkByFile(fileName, a.instanceModsDir(packID)); ok || err != nil {
		if err == nil {
			a.invalidateModUpdateCache(packID, fileName)
		}
		return err
	}
	if err := a.modsLockedErr(packID, fileName); err != nil {
		return err
	}
	err := a.modMgr.DeleteMod(a.instanceModsDir(packID), fileName)
	if err == nil {
		a.invalidateModUpdateCache(packID, fileName)
	}
	return err
}

func urlLastSegment(rawURL string) string {
	u := rawURL
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndexAny(u, "/\\"); i >= 0 {
		u = u[i+1:]
	}
	return u
}

// fileSlug робить з назви ім'я файлу лише з літер, цифр, «-», «_» і «.»; решта стає «-». Порожній результат — «pack».
func fileSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-.")
	if res == "" {
		return "pack"
	}
	return res
}

// fixModFileNames перейменовує jar-и з "%" в імені у теці модів збірки.
func (a *App) fixModFileNames(packID string) {
	for _, r := range mods.FixUnsafeFileNames(a.instanceModsDir(packID)) {
		log.Printf("[mods] виправлено ім'я файлу: %q → %q", r[0], r[1])
	}
}
