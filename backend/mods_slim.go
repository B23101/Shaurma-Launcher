package main

import "shaurma-launcher-backend/internal/model"

// uiModDescMax — довжина опису в tooltip (у рунах).
const uiModDescMax = 200

// uiSlimMethods — методи моста, що повертають список модів для UI-списку.
var uiSlimMethods = map[string]bool{
	"ScanModsFull":              true,
	"ScanModsWithCachedUpdates": true,
	"VerifyIncompatibleMods":    true,
	"CheckModUpdates":           true,
	"RefreshModUpdates":         true,
}

// slimModEntriesForUI повертає копію списку без важких, невидимих у UI полів.
func slimModEntriesForUI(in []model.ModEntry) []model.ModEntry {
	out := make([]model.ModEntry, len(in))
	copy(out, in)
	for i := range out {
		e := &out[i]
		e.DependsOn = nil
		e.Provides = nil
		e.MissingDeps = nil
		e.Loaders = nil
		e.Sha1 = ""
		if r := []rune(e.Description); len(r) > uiModDescMax {
			e.Description = string(r[:uiModDescMax]) + "…"
		}
	}
	return out
}

// slimBridgeResult застосовує slimModEntriesForUI до результатів відомих методів; усе інше повертає як є.
func slimBridgeResult(method string, result any) any {
	if !uiSlimMethods[method] {
		return result
	}
	if list, ok := result.([]model.ModEntry); ok {
		return slimModEntriesForUI(list)
	}
	return result
}
