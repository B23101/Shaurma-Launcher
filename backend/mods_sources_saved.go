package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modsource"
)

// savedSource — джерело, позначене зіркою: його додають у будь-яку збірку одним натисканням.
type savedSource struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Path  string   `json:"path"`
	Skip  []string `json:"skip,omitempty"`
	Extra []string `json:"extra,omitempty"`
}

// SavedSourceView — збережене джерело для меню.
type SavedSourceView struct {
	savedSource
	Title   string `json:"title"`
	Version string `json:"version,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Count   int    `json:"count"` // скільки модів дасть тека
	Missing bool   `json:"missing"`
}

var savedSourcesMu sync.Mutex

func (a *App) savedSourcesPath() string { return filepath.Join(a.cfg.Dir(), "saved-mod-sources.json") }

func (a *App) loadSavedSources() ([]savedSource, error) {
	var list []savedSource
	data, err := os.ReadFile(a.savedSourcesPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("список збережених джерел пошкоджено: %w", err)
	}
	return list, nil
}

func sameSource(x savedSource, kind, path string) bool {
	return x.Kind == kind && modsource.SamePath(x.Path, path)
}

// changeSavedSources змінює список збережених джерел одним записом.
func (a *App) changeSavedSources(fn func([]savedSource) []savedSource) error {
	savedSourcesMu.Lock()
	defer savedSourcesMu.Unlock()
	list, err := a.loadSavedSources()
	if err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(a.savedSourcesPath(), fn(list))
}

// GetSavedModSources — збережені джерела з назвами та іконками.
func (a *App) GetSavedModSources() ([]SavedSourceView, error) {
	savedSourcesMu.Lock()
	list, err := a.loadSavedSources()
	savedSourcesMu.Unlock()
	out := []SavedSourceView{}
	for _, x := range list {
		v := SavedSourceView{savedSource: x, Title: filepath.Base(x.Path)}
		if _, err := os.Stat(x.Path); err != nil {
			v.Missing = true
		} else if x.Kind == modsource.KindFile {
			info := mods.InspectJar(x.Path)
			v.Title, v.Version, v.Icon = info.Name, info.Version, info.Icon
		} else if files, err := modsource.Candidates(x.Path, x.Skip, x.Extra); err == nil {
			for _, c := range files {
				if c.Use || x.Kind == modsource.KindFolder {
					v.Count++
				}
			}
		}
		out = append(out, v)
	}
	return out, err
}

// StarModSource зберігає джерело збірки для інших збірок або прибирає його зі збережених.
func (a *App) StarModSource(packID, sourceID string, on bool) (modsource.View, error) {
	cfg, err := a.packSourceStore(packID).Load()
	if err != nil {
		return modsource.View{Sources: []modsource.SourceView{}}, err
	}
	for _, src := range cfg.Sources {
		if src.ID != sourceID {
			continue
		}
		err := a.changeSavedSources(func(list []savedSource) []savedSource {
			out := []savedSource{}
			for _, x := range list {
				if !sameSource(x, src.Kind, src.Path) {
					out = append(out, x)
				}
			}
			if on {
				out = append(out, savedSource{ID: strconv.FormatInt(time.Now().UnixNano(), 36), Kind: src.Kind, Path: src.Path, Skip: src.Skip, Extra: src.Extra})
			}
			return out
		})
		if err != nil {
			return modsource.View{Sources: []modsource.SourceView{}}, err
		}
		break
	}
	return a.modSourcesView(packID)
}

// DeleteSavedModSource прибирає джерело зі збережених. У збірках воно лишається.
func (a *App) DeleteSavedModSource(id string) error {
	return a.changeSavedSources(func(list []savedSource) []savedSource {
		out := []savedSource{}
		for _, x := range list {
			if x.ID != id {
				out = append(out, x)
			}
		}
		return out
	})
}

// AddSavedModSource прикріплює збережене джерело до збірки з тим самим вибором модів.
func (a *App) AddSavedModSource(packID, id string) (modsource.View, error) {
	savedSourcesMu.Lock()
	list, err := a.loadSavedSources()
	savedSourcesMu.Unlock()
	if err != nil {
		return modsource.View{Sources: []modsource.SourceView{}}, err
	}
	for _, x := range list {
		if x.ID == id {
			return a.addModSource(packID, x.Kind, x.Path, x.Skip, x.Extra)
		}
	}
	return modsource.View{Sources: []modsource.SourceView{}}, errors.New("збережене джерело не знайдено")
}

// ModFolderFile — jar із теки-джерела для вікна вибору.
type ModFolderFile struct {
	modsource.Candidate
	WrongLoader bool `json:"wrongLoader"` // мод для іншого завантажувача, ніж у збірки
}

func (a *App) modFolderFiles(packID, dir string, skip, extra []string) ([]ModFolderFile, error) {
	list, err := modsource.Candidates(dir, skip, extra)
	if err != nil {
		return []ModFolderFile{}, fmt.Errorf("теку не вдалося прочитати: %w", err)
	}
	_, loader := a.modTargetEnv(packID)
	entries := make([]model.ModEntry, len(list))
	for i, c := range list {
		entries[i] = model.ModEntry{FileName: c.FileName, ID: c.ID, Loaders: c.Loaders, Enabled: true}
		if len(c.Loaders) > 0 {
			entries[i].Loader = c.Loaders[0]
		}
	}
	modmatch.AttachLoaderCompat(entries, loader, modmatch.HasSinytraConnector(a.ScanModsFull(packID)))
	out := make([]ModFolderFile, len(list))
	for i, c := range list {
		out[i] = ModFolderFile{Candidate: c, WrongLoader: entries[i].Incompatible}
	}
	return out, nil
}

// InspectModFolder перевіряє jar у теці: де справжній мод, де вихідний код чи пошкоджений файл.
// Позначає моди, які варто взяти в цю збірку.
func (a *App) InspectModFolder(packID, dir string) ([]ModFolderFile, error) {
	out, err := a.modFolderFiles(packID, dir, nil, nil)
	for i := range out {
		out[i].Use = out[i].Use && !out[i].WrongLoader
	}
	return out, err
}

// GetModSourceFiles — вміст прикріпленої теки з поточним вибором.
func (a *App) GetModSourceFiles(packID, sourceID string) ([]ModFolderFile, error) {
	cfg, err := a.packSourceStore(packID).Load()
	if err != nil {
		return []ModFolderFile{}, err
	}
	for _, x := range cfg.Sources {
		if x.ID == sourceID {
			return a.modFolderFiles(packID, x.Path, x.Skip, x.Extra)
		}
	}
	return []ModFolderFile{}, errors.New("джерело не знайдено")
}

// AddModFolder прикріплює теку, з якої беруться лише вибрані моди. skip і extra — ключі знятих модів
// і вибраних файлів без метаданих.
func (a *App) AddModFolder(packID, dir string, skip, extra []string) (modsource.View, error) {
	return a.addModSource(packID, modsource.KindPick, dir, skip, extra)
}

// SetModSourceFiles змінює вибір модів у прикріпленій теці й одразу оновлює mods/.
func (a *App) SetModSourceFiles(packID, sourceID string, skip, extra []string) (modsource.View, error) {
	empty := modsource.View{Sources: []modsource.SourceView{}}
	if err := a.shareLockErr("build", packID); err != nil {
		return empty, err
	}
	modSourcesMu.Lock()
	defer modSourcesMu.Unlock()
	a.applyPendingMods(packID)
	st := a.packSourceStore(packID)
	if err := st.SetPick(sourceID, skip, extra); err != nil {
		return empty, err
	}
	if cfg, err := st.Load(); err == nil {
		for _, src := range cfg.Sources {
			if src.ID == sourceID {
				if err := a.updateSavedPick(src); err != nil {
					return empty, err
				}
			}
		}
	}
	return a.syncAndView(packID)
}

// updateSavedPick переносить новий вибір модів у збережене джерело.
func (a *App) updateSavedPick(src modsource.Source) error {
	savedSourcesMu.Lock()
	defer savedSourcesMu.Unlock()
	list, err := a.loadSavedSources()
	if err != nil {
		return err
	}
	for i := range list {
		if sameSource(list[i], src.Kind, src.Path) {
			list[i].Skip, list[i].Extra = src.Skip, src.Extra
			return atomicfile.WriteJSONAtomic(a.savedSourcesPath(), list)
		}
	}
	return nil
}

// modSourcesView — джерела збірки разом із позначками «збережено».
func (a *App) modSourcesView(packID string) (modsource.View, error) {
	v, err := a.packSourceStore(packID).View()
	savedSourcesMu.Lock()
	list, _ := a.loadSavedSources()
	savedSourcesMu.Unlock()
	for i := range v.Sources {
		for _, x := range list {
			if sameSource(x, v.Sources[i].Kind, v.Sources[i].Path) {
				v.Sources[i].Starred = true
				break
			}
		}
	}
	return v, err
}
