// Package prefs читає налаштування лаунчера (не апдейтера) самостійно з JSON-файлу (shaurma.json у installDir).
package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// JSONFileName — ім'я JSON-файлу даних лаунчера (поруч із DLL).
const JSONFileName = "shaurma.json"

// globalData — спрощена структура для читання settings з JSON.
type globalData struct {
	Settings string `json:"settings,omitempty"`
}

// Prefs — підмножина налаштувань лаунчера, потрібна апдейтеру.
type Prefs struct {
	AutoUpdate    bool
	UpdateChannel string
}

// Defaults — застосовується, якщо JSON немає, рядок налаштувань відсутній або битий.
func Defaults() Prefs {
	return Prefs{AutoUpdate: true, UpdateChannel: "stable"}
}

// Load читає settings з JSON-файлу лаунчера в installDir.
func Load(installDir string) Prefs {
	p := Defaults()

	value, ok := Raw(installDir)
	if !ok {
		return p
	}

	var raw struct {
		AutoUpdate    *bool  `json:"autoUpdate"`
		UpdateChannel string `json:"updateChannel"`
	}
	if json.Unmarshal([]byte(value), &raw) != nil {
		return p
	}

	if raw.AutoUpdate != nil {
		p.AutoUpdate = *raw.AutoUpdate
	}
	if raw.UpdateChannel == "stable" || raw.UpdateChannel == "beta" {
		p.UpdateChannel = raw.UpdateChannel
	}
	return p
}

// Raw повертає сирий JSON-блоб налаштувань лаунчера з shaurma.json (без парсингу).
func Raw(installDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(installDir, JSONFileName))
	if err != nil {
		return rawFromDB(installDir)
	}

	var doc globalData
	if json.Unmarshal(data, &doc) != nil {
		return rawFromDB(installDir)
	}
	if doc.Settings == "" {
		return rawFromDB(installDir)
	}
	return doc.Settings, true
}

// rawFromDB — фолбек: читає settings зі старого shaurma.db (сумісність).
func rawFromDB(installDir string) (string, bool) {
	dbPath := filepath.Join(installDir, "shaurma.db")
	if _, err := os.Stat(dbPath); err != nil {
		return "", false
	}

	return readSettingsFromDB(dbPath)
}
