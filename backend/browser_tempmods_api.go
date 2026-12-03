package main

import (
	"fmt"
	"time"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
)

// TempModInfo — тимчасова мітка одного мода для фронтенду.
type TempModInfo struct {
	FileName          string `json:"fileName"`
	ExpiresAt         string `json:"expiresAt"`
	Action            string `json:"action"`
	AddedByDependency bool   `json:"addedByDependency,omitempty"`
	RequiredBy        string `json:"requiredBy,omitempty"`
	SecondsRemaining  int64  `json:"secondsRemaining"`
}

func toTempModInfo(fileName string, e custompack.TempModEntry) TempModInfo {
	return TempModInfo{
		FileName:          fileName,
		ExpiresAt:         e.ExpiresAt.Format(time.RFC3339),
		Action:            e.Action,
		AddedByDependency: e.AddedByDependency,
		RequiredBy:        e.RequiredBy,
		SecondsRemaining:  int64(time.Until(e.ExpiresAt).Seconds()),
	}
}

// GetTempMods повертає всі тимчасові мітки збірки.
func (a *App) GetTempMods(packID string) []TempModInfo {
	st := a.customPacks
	if st == nil {
		return []TempModInfo{}
	}
	m := st.GetTempMods(packID)
	out := make([]TempModInfo, 0, len(m))
	for fileName, e := range m {
		out = append(out, toTempModInfo(fileName, e))
	}
	return out
}

// resolveTempModAction визначає дію за замовчуванням, якщо гравець явно не вибрав.
func (a *App) resolveTempModAction(action string) string {
	if action == "delete" || action == "disable" {
		return action
	}
	if a.cfg.GetSettings().TempModsDeleteByDefault {
		return "delete"
	}
	return "disable"
}

// findModByProvidedID шукає серед просканованих модів той, чий ID або Provides містить шуканий modId.
func findModByProvidedID(all []model.ModEntry, modID string) *model.ModEntry {
	for i := range all {
		if all[i].ID == modID {
			return &all[i]
		}
		for _, p := range all[i].Provides {
			if p == modID {
				return &all[i]
			}
		}
	}
	return nil
}

// SetModExpiry ставить дату автоматичного видалення/вимкнення на мод.
func (a *App) SetModExpiry(packID, fileName, expiresAtRFC3339, action string, includeDependencies bool) error {
	if a.customPacks == nil {
		return fmt.Errorf("сховище збірок не ініціалізовано")
	}
	expiresAt, err := time.Parse(time.RFC3339, expiresAtRFC3339)
	if err != nil {
		return fmt.Errorf("некоректна дата: %w", err)
	}
	resolvedAction := a.resolveTempModAction(action)

	if err := a.customPacks.SetTempMod(packID, fileName, custompack.TempModEntry{
		ExpiresAt: expiresAt,
		Action:    resolvedAction,
	}); err != nil {
		return err
	}

	if includeDependencies {
		a.propagateTempModToDeps(packID, fileName, expiresAt, resolvedAction)
	}
	return nil
}

// propagateTempModToDeps позначає тимчасовими залежності мода fileName.
func (a *App) propagateTempModToDeps(packID, fileName string, expiresAt time.Time, action string) {
	all, err := a.modMgr.ScanModsFull(a.instanceModsDir(packID))
	if err != nil {
		return
	}
	var root *model.ModEntry
	for i := range all {
		if all[i].FileName == fileName {
			root = &all[i]
			break
		}
	}
	if root == nil {
		return
	}
	existing := a.customPacks.GetTempMods(packID)

	visited := map[string]bool{fileName: true}
	var walk func(depIDs []string, requiredBy string)
	walk = func(depIDs []string, requiredBy string) {
		for _, depID := range depIDs {
			dep := findModByProvidedID(all, depID)
			if dep == nil || visited[dep.FileName] {
				continue
			}
			visited[dep.FileName] = true
			if e, has := existing[dep.FileName]; has && !e.AddedByDependency {
				continue
			}
			_ = a.customPacks.SetTempMod(packID, dep.FileName, custompack.TempModEntry{
				ExpiresAt:         expiresAt,
				Action:            action,
				AddedByDependency: true,
				RequiredBy:        requiredBy,
			})
			walk(dep.DependsOn, requiredBy)
		}
	}
	walk(root.DependsOn, fileName)
}

// RemoveModExpiry знімає тимчасову мітку з мода — «зробити постійним».
func (a *App) RemoveModExpiry(packID, fileName string) error {
	if a.customPacks == nil {
		return fmt.Errorf("сховище збірок не ініціалізовано")
	}
	return a.customPacks.RemoveTempMod(packID, fileName)
}
