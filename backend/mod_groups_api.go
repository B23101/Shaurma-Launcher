package main

import (
	"shaurma-launcher-backend/internal/modstore"
	"shaurma-launcher-backend/internal/store"
)

// GetModGroups — групи модів збірки.
func (a *App) GetModGroups(packID string) []modstore.Group {
	return modstore.ReadGroups(a.gameDir(packID))
}

// SaveModGroups зберігає групи модів збірки й повертає очищений список.
func (a *App) SaveModGroups(packID string, groups []modstore.Group) ([]modstore.Group, error) {
	return modstore.WriteGroups(a.gameDir(packID), groups)
}

// GetHiddenPacks — ID збірок, яких немає в списку за вибором гравця.
func (a *App) GetHiddenPacks() []string {
	if ids := a.migrateLayoutFromSettingsOnce().PackHidden; ids != nil {
		return ids
	}
	return []string{}
}

// SetPackHidden ховає збірку зі списку або повертає її. Файли збірки не змінюються.
func (a *App) SetPackHidden(packID string, hidden bool) error {
	return a.updateBuildLayout(func(l *store.BuildLayout) {
		kept := []string{}
		for _, id := range l.PackHidden {
			if id != packID {
				kept = append(kept, id)
			}
		}
		if hidden && packID != "" {
			kept = append(kept, packID)
		}
		l.PackHidden = kept
	})
}

// GetPackSizes — розмір тек указаних збірок у байтах.
func (a *App) GetPackSizes(ids []string) map[string]int64 {
	out := map[string]int64{}
	for _, id := range ids {
		if a.packIDExists(id) {
			out[id] = packSize(a.packDir(id, ""))
		}
	}
	return out
}
