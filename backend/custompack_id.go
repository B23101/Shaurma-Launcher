package main

import (
	"shaurma-launcher-backend/internal/store"
	"cmp"
	"errors"
	"fmt"
	"os"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/packdir"
	"slices"
	"strings"
	"time"
)

// CustomPackIDCheck — результат перевірки ID збірки перед створенням.
type CustomPackIDCheck struct {
	ID        string `json:"id"`
	Exists    bool   `json:"exists"`
	Suggested string `json:"suggested"`
}

// CheckCustomPackID перевіряє, чи ID, згенерований з назви, уже зайнятий іншою збіркою.
func (a *App) CheckCustomPackID(name string) CustomPackIDCheck {
	id := custompack.SlugifyName(name)
	if id == "" {
		id = "pack"
	}
	_, exists := a.customPacks.Get(id)
	exists = exists || slices.Contains(a.shaurmaPackIDs(), id)
	return CustomPackIDCheck{
		ID:        id,
		Exists:    exists,
		Suggested: a.customPacks.UniqueID(name),
	}
}

// ChangeCustomPackID змінює ID (і відповідно теку) кастомної збірки.
func (a *App) ChangeCustomPackID(oldID, newID string) (custompack.Pack, error) {
	newID = strings.TrimSpace(newID)
	if newID == "" {
		return custompack.Pack{}, fmt.Errorf("ID не може бути порожнім")
	}
	if newID == oldID {
		p, ok := a.customPacks.Get(oldID)
		if !ok {
			return custompack.Pack{}, fmt.Errorf("збірку %q не знайдено", oldID)
		}
		return p, nil
	}
	if err := cmp.Or(cloudLockErr("build", oldID), variantJobErr(oldID)); err != nil {
		return custompack.Pack{}, err
	}
	old, _ := a.customPacks.Get(oldID)
	var variants []string
	if old.Multi != nil && old.Multi.Root {
		for _, m := range a.multiMembers(oldID) {
			if err := cmp.Or(cloudLockErr("build", m.ID), variantJobErr(m.ID)); err != nil {
				return custompack.Pack{}, err
			}
			if a.multiBusy(m.ID) {
				return custompack.Pack{}, fmt.Errorf("варіант «%s» зараз запущений — зупиніть його, щоб змінити ID", a.variantLabel(m.ID))
			}
			if m.ID != oldID {
				variants = append(variants, m.ID)
			}
		}
	} else if old.Multi != nil { // ID варіанта завжди починається з ID головної
		slug, ok := packdir.Slug(old.Multi.Group, newID)
		if !ok {
			slug = newID
		}
		newID = packdir.VariantID(old.Multi.Group, custompack.SlugifyName(slug))
		if newID == oldID {
			return old, nil
		}
	}
	if a.buildsReg.Exists(newID) {
		return custompack.Pack{}, fmt.Errorf("ID %q вже використовується іншою збіркою", newID)
	}
	if a.customPackIsRunning(oldID) {
		return custompack.Pack{}, fmt.Errorf("збірка «%s» зараз запущена — зупиніть її, щоб змінити ID", oldID)
	}
	instancesDir := a.cfg.InstancesDir()
	pack, err := a.renameCustomPackWithRetry(instancesDir, oldID, newID)
	if err != nil {
		return custompack.Pack{}, err
	}
	a.buildsReg.RenameID(oldID, newID)
	a.cfg.RenameInstanceConfig(oldID, newID)
	a.migratePackIDReferences(oldID, newID)
	if err := a.multiRenamed(oldID, newID, variants); err != nil {
		return pack, err
	}
	return pack, nil
}

// customPackIsRunning — чи запущена збірка (гра/лаунчер ще тримають теку)?
func (a *App) customPackIsRunning(buildID string) bool {
	if buildID == "" {
		return false
	}
	a.runningGamesMu.Lock()
	list := a.readRunningGamesLocked()
	a.runningGamesMu.Unlock()
	for _, e := range list {
		if e.BuildID == buildID && e.PID > 0 && isProcessAlive(e.PID) {
			return true
		}
	}
	return false
}

// renameCustomPackWithRetry перейменовує теку збірки, повторюючи спробу з невеликою паузою.
func (a *App) renameCustomPackWithRetry(instancesDir, oldID, newID string) (custompack.Pack, error) {
	const attempts = 5
	var lastErr error
	for i := 0; i < attempts; i++ {
		pack, err := a.customPacks.Rename(instancesDir, oldID, newID)
		if err == nil {
			return pack, nil
		}
		lastErr = err
		var linkErr *os.LinkError
		if !errors.As(err, &linkErr) {
			return custompack.Pack{}, err
		}
		time.Sleep(time.Duration(150*(i+1)) * time.Millisecond)
	}
	return custompack.Pack{}, fmt.Errorf("%w (переконайтеся, що збірка не запущена, і повторіть)", lastErr)
}

// migratePackIDReferences переносить всі локальні стани.
func (a *App) migratePackIDReferences(oldID, newID string) {
	s := a.cfg.GetSettings()
	dirty := false

	for i := range s.PackFolders {
		for j, pid := range s.PackFolders[i].PackIds {
			if pid == oldID {
				s.PackFolders[i].PackIds[j] = newID
				dirty = true
			}
		}
	}

	if slices.Contains(s.PackOrder, oldID) {
		s.PackOrder = replaceIDInList(s.PackOrder, oldID, newID)
		dirty = true
	}
	if slices.Contains(s.PackPinned, oldID) {
		s.PackPinned = replaceIDInList(s.PackPinned, oldID, newID)
		dirty = true
	}

	prefix := oldID + "|"
	for i, k := range s.PinnedServerOrder {
		if strings.HasPrefix(k, prefix) {
			s.PinnedServerOrder[i] = newID + strings.TrimPrefix(k, oldID)
			dirty = true
		}
	}

	if dirty {
		_ = a.cfg.UpdateSettings(s)
	}

	if st := a.cfg.Store(); st != nil {
		_ = st.RenamePlaytime(oldID, newID)
	}

	_ = a.renameShortcut(oldID, newID)
	a.packSync().RenamePack(oldID, newID)
	if hidden := a.GetHiddenPacks(); len(hidden) > 0 {
		_ = a.updateBuildLayout(func(l *store.BuildLayout) { l.PackHidden = replaceIDInList(hidden, oldID, newID) })
	}
}

// replaceIDInList повертає копію списку з усіма входженнями oldID, заміненими на newID (без зміни позицій).
func replaceIDInList(list []string, oldID, newID string) []string {
	out := make([]string, 0, len(list))
	changed := false
	for _, id := range list {
		if id == oldID {
			out = append(out, newID)
			changed = true
		} else {
			out = append(out, id)
		}
	}
	if !changed {
		return list
	}
	return out
}

// CheckCustomPackIDChange перевіряє новий ID збірки при редагуванні.
func (a *App) CheckCustomPackIDChange(oldID, newID string) CustomPackIDCheck {
	id := custompack.SlugifyName(newID)
	if id == "" {
		return CustomPackIDCheck{ID: "", Exists: false, Suggested: ""}
	}
	exists := a.buildsReg.Exists(id) && id != oldID
	suggested := id
	if exists {
		suggested = custompack.UniqueIDPackage(a.buildsReg.AllIDs(), id)
	}
	return CustomPackIDCheck{ID: id, Exists: exists, Suggested: suggested}
}
