package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fsutil"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/modstore"
	"shaurma-launcher-backend/internal/neterr"
	"strconv"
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
	a.flushPendingMods(packID)
	mods, err := a.modMgr.ScanModsFull(a.instanceModsDir(packID))
	if err != nil {
		return []model.ModEntry{}
	}
	if mods == nil {
		mods = []model.ModEntry{}
	}
	a.attachDuplicateFlags(mods)
	a.annotatePackMods(packID, mods)
	a.annotatePendingMods(packID, mods)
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
	ref, err := a.exactModRef(filepath.Join(a.instanceModsDir(packID), m.FileName), m.Sha1)
	if err != nil {
		return ""
	}
	if ref.ProjectID == "" {
		ref = a.namedModRef(m.Name, m.Author)
	}
	if ref.ProjectID == "" {
		return ""
	}
	if ref.Source == "modrinth" {
		if p, err := a.modrinth.GetProject(ref.ProjectID); err == nil {
			return modmatch.PageURL("modrinth", p.Slug, ref.ProjectID)
		}
		return modmatch.PageURL("modrinth", "", ref.ProjectID)
	}
	slug := ""
	if projects, err := a.cfClient().GetProjectsByIDs([]int{atoiOr0(ref.ProjectID)}); err == nil {
		slug = projects[atoiOr0(ref.ProjectID)].Slug
	}
	if url := modmatch.PageURL("curseforge", slug, ref.ProjectID); url != "" {
		return url
	}
	return ""
}

// ModProjectRef — джерело і ID проєкту мода (для переходу на його сторінку в Браузері контенту).
type ModProjectRef struct {
	Source    string `json:"source"`
	ProjectID string `json:"projectId"`
}

// GetModProjectRef знаходить проєкт мода за файлом збірки. Помилка — каталоги не відповіли; порожня відповідь —
// файлу немає ні на Modrinth, ні на CurseForge.
func (a *App) GetModProjectRef(packID, fileName, mcVersion, loader string) (ModProjectRef, error) {
	mods := a.mergeCachedUpdateInfo(packID, mcVersion, loader, a.ScanModsFull(packID))
	for i := range mods {
		m := &mods[i]
		if modCacheFileKey(m.FileName) != modCacheFileKey(fileName) {
			continue
		}
		if m.ProjectID != "" && m.Source != "" && m.Source != "unknown" {
			return ModProjectRef{Source: m.Source, ProjectID: m.ProjectID}, nil
		}
		ref, err := a.exactModRef(filepath.Join(a.instanceModsDir(packID), m.FileName), m.Sha1)
		if err != nil || ref.ProjectID != "" {
			return ref, err
		}
		return a.namedModRef(m.Name, m.Author), nil
	}
	return ModProjectRef{}, nil
}

// namedModRef знаходить сторінку мода, файл якого автор прибрав із каталогу або роздавав деінде. Збіг лише за повною
// назвою разом з автором: схожі назви мають зовсім інші моди.
func (a *App) namedModRef(name, author string) ModProjectRef {
	if hits, err := a.modrinth.SearchMods(name, "", "", 20, 0); err == nil {
		for _, h := range hits {
			if modmatch.SameProject(name, author, h.Title, h.Author) {
				return ModProjectRef{Source: "modrinth", ProjectID: h.ProjectID}
			}
		}
	}
	if hits, err := a.cfClient().SearchProjects(name, "mod", "", "", "", 20, nil); err == nil {
		for _, h := range hits {
			for _, by := range h.Authors {
				if modmatch.SameProject(name, author, h.Name, by.Name) {
					return ModProjectRef{Source: "curseforge", ProjectID: strconv.Itoa(h.ID)}
				}
			}
		}
	}
	return ModProjectRef{}
}

// exactModRef впізнає файл за його вмістом: спершу Modrinth (SHA1), потім CurseForge (відбиток).
func (a *App) exactModRef(path, sha1 string) (ModProjectRef, error) {
	if sha1 == "" {
		var err error
		if sha1, err = fsutil.SHA1File(path); err != nil {
			return ModProjectRef{}, err
		}
	}
	v, mrErr := a.modrinth.GetVersionByHash(sha1)
	if mrErr == nil && v != nil && v.ProjectID != "" {
		return ModProjectRef{Source: "modrinth", ProjectID: v.ProjectID}, nil
	}
	print, err := export.Murmur2Fingerprint(path)
	if err != nil {
		return ModProjectRef{}, err
	}
	found, cfErr := a.cfClient().ResolveFingerprints([]string{print})
	if m, ok := found[print]; cfErr == nil && ok {
		return ModProjectRef{Source: "curseforge", ProjectID: strconv.Itoa(m.ProjectID)}, nil
	}
	if err := errors.Join(mrErr, cfErr); err != nil {
		return ModProjectRef{}, neterr.Friendly(err, "знайти мод у каталогах")
	}
	return ModProjectRef{}, nil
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

// DeleteMod видаляє мод. Файл, який тримає запущена гра чи сервер, видалиться після зупинки.
func (a *App) DeleteMod(packID, fileName string) error {
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	live := a.modTargetRunning(packID)
	// Видалення мода з файлового джерела = відкріплення джерела разом із копією.
	if ok, err := a.packSourceStore(packID).UnlinkByFile(fileName, a.instanceModsDir(packID), live); ok || err != nil {
		if err == nil {
			a.invalidateModUpdateCache(packID, fileName)
		}
		return err
	}
	if err := a.modsLockedErr(packID, fileName); err != nil {
		return err
	}
	if live && strings.HasSuffix(fileName, ".jar") {
		return a.packSourceStore(packID).Postpone(a.instanceModsDir(packID), fileName, modsource.PendingRemove)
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
