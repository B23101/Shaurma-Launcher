package main

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modsource"
)

// LaunchIssue — одна причина попередження запуску: який саме мод чи файл, чого йому бракує й де його шукали.
type LaunchIssue struct {
	// Kind: file | pick | folder — зникло джерело такого виду; error — мод не оновився; base — у варіанта немає файлу з основи; offline — запуск без інтернету.
	Kind     string `json:"kind"`
	PackID   string `json:"packId,omitempty"` // чиє це джерело: у варіанта воно може належати основі
	SourceID string `json:"sourceId,omitempty"`
	Path     string `json:"path,omitempty"`
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Icon     string `json:"icon,omitempty"`
	// Copies — скільки скопійованих раніше модів лишилося в збірці.
	Copies int    `json:"copies"`
	Detail string `json:"detail,omitempty"`
}

// text — той самий зміст одним рядком: для консолі збірки.
func (i LaunchIssue) text() string {
	switch i.Kind {
	case modsource.KindFile:
		return "Зникло джерело мода «" + i.Name + "»: " + i.Path
	case modsource.KindPick, modsource.KindFolder:
		return "Зникла тека-джерело модів: " + i.Path
	case "error":
		return "Не вдалося оновити мод: " + i.Detail
	case "base":
		return "Бракує файлу з основи: " + i.Name
	}
	return i.Detail
}

// emitLaunchIssues показує попередження, які НЕ зупиняють запуск.
func (a *App) emitLaunchIssues(instanceID string, issues []LaunchIssue) {
	if len(issues) == 0 {
		return
	}
	lines := make([]string, len(issues))
	for i, x := range issues {
		lines[i] = x.text()
	}
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Warning: strings.Join(lines, "\n"), Issues: issues})
}

// jarIssue дописує назву, версію й іконку мода з самого файлу; без нього лишається ім'я файлу.
func jarIssue(i LaunchIssue, jar string) LaunchIssue {
	if i.Name == "" {
		i.Name = filepath.Base(jar)
	}
	if !strings.HasSuffix(strings.ToLower(jar), ".jar") {
		return i
	}
	for _, p := range []string{jar, jar + ".disabled"} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		info := mods.InspectJar(p)
		if info.Name != "" {
			i.Name = info.Name
		}
		i.Version, i.Icon, i.Copies = info.Version, info.Icon, 1
		break
	}
	return i
}

// sourceIssues описує зниклі джерела збірки packID. Сам мод упізнається за копією, що лишилася в mods.
func (a *App) sourceIssues(packID string, res modsource.Result) []LaunchIssue {
	dir := a.instanceModsDir(packID)
	out := []LaunchIssue{}
	for _, m := range res.Missing {
		i := LaunchIssue{Kind: m.Kind, PackID: packID, SourceID: m.SourceID, Path: m.Path}
		if m.Kind == modsource.KindFile {
			i.Name = m.FileName
			i = jarIssue(i, filepath.Join(dir, filepath.Base(m.FileName)))
		} else {
			i.Name = filepath.Base(m.Path)
			for _, name := range a.packSourceStore(packID).Copies(m.SourceID) {
				if _, err := os.Stat(filepath.Join(dir, filepath.Base(name))); err == nil {
					i.Copies++
				}
			}
		}
		out = append(out, i)
	}
	for _, e := range res.Errors {
		out = append(out, LaunchIssue{Kind: "error", PackID: packID, Detail: e})
	}
	return out
}

// baseIssues — файли, які варіант мав отримати від основи parent, але не отримав.
func (a *App) baseIssues(id, parent string, missing []string) []LaunchIssue {
	out := make([]LaunchIssue, 0, len(missing))
	for _, rel := range missing {
		i := jarIssue(LaunchIssue{Kind: "base", PackID: id, Path: rel, Name: path.Base(filepath.ToSlash(rel))}, filepath.Join(a.gameDir(parent), filepath.FromSlash(rel)))
		out = append(out, i)
	}
	return out
}

// RelinkModSource питає, де тепер лежить зникле джерело, і прикріплює його замість старого. Порожній вибір нічого не міняє.
func (a *App) RelinkModSource(packID, sourceID string) (bool, error) {
	if err := a.modSourcesAllowedErr(packID); err != nil {
		return false, err
	}
	if err := a.shareLockErr("build", packID); err != nil {
		return false, err
	}
	st := a.packSourceStore(packID)
	src, err := st.Find(sourceID)
	if err != nil {
		return false, err
	}
	pick := a.PickModSourceFolder
	if src.Kind == modsource.KindFile {
		pick = a.PickModSourceFile
	}
	to, err := pick()
	if err != nil || to == "" {
		return false, err
	}
	if src.Kind == modsource.KindFile {
		switch mods.InspectJar(to).Status {
		case mods.JarBroken:
			return false, errors.New("файл пошкоджений або ще не дописаний: це не справжній jar")
		case mods.JarSources:
			return false, errors.New("у цьому jar немає мода — лише вихідний код або документація")
		}
	} else if src.Kind == modsource.KindFolder {
		if err := a.checkFolderSourceNotMirror(packID, to); err != nil {
			return false, err
		}
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	if err := st.Relink(sourceID, to, a.instanceModsDir(packID), a.modTargetRunning(packID)); err != nil {
		return false, err
	}
	_ = a.modTrust().AddSource(to)
	if _, err := a.syncAndView(packID); err != nil {
		return false, err
	}
	a.emit("mods:changed", packID)
	return true, nil
}

// KeepSourceMods відкріплює джерело, а скопійовані з нього моди лишає в збірці звичайними.
func (a *App) KeepSourceMods(packID, sourceID string) error {
	if err := a.shareLockErr("build", packID); err != nil {
		return err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	if err := a.packSourceStore(packID).Forget(sourceID); err != nil {
		return err
	}
	a.invalidateModUpdateCache(packID)
	a.emit("mods:changed", packID)
	return nil
}
