package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BrowseFontFile відкриває діалог вибору кастомного шрифту (.ttf/.otf).
func (a *App) BrowseFontFile() (string, error) {
	return bridgeDialogOpenFile("Виберіть файл шрифту", false, map[string][]string{
		"Шрифти (*.ttf;*.otf)": {"ttf", "otf"},
	}), nil
}

// BrowseLanguageFile відкриває діалог вибору JSON-файлу мови (спільнотний переклад лаунчера).
func (a *App) BrowseLanguageFile() (string, error) {
	return bridgeDialogOpenFile("Виберіть файл мови (JSON)", false, map[string][]string{
		"Мови (*.json)": {"json"},
	}), nil
}

// LoadLanguageFile повертає вміст JSON-файлу мови як рядок.
func (a *App) LoadLanguageFile(path string) string {
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return ""
	}
	data, ok := readSmallFile(path, 5<<20)
	if !ok || !json.Valid(data) {
		return ""
	}
	return string(data)
}

// ExportLanguageFile відкриває діалог «Зберегти як» і записує шаблон мови (JSON з фронтенду) для редагування.
func (a *App) ExportLanguageFile(defaultName, content string) (string, error) {
	if len(content) == 0 || len(content) > 5*1024*1024 || !json.Valid([]byte(content)) {
		return "", fmt.Errorf("некоректний вміст файлу мови")
	}
	name := filepath.Base(defaultName)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "language.json"
	}
	path := bridgeDialogSaveFile("Зберегти шаблон мови", name, map[string][]string{
		"Мови (*.json)": {"json"},
	})
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", err
	}
	return path, nil
}

// FontFile — один шрифт із теки шрифтів лаунчера (dataDir/fonts).
type FontFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// FontsDir повертає теку шрифтів лаунчера (<dataDir>/fonts), створюючи її за потреби.
func (a *App) FontsDir() string {
	dir := filepath.Join(a.cfg.ConfigDir(), "fonts")
	os.MkdirAll(dir, 0755)
	return dir
}

// ListFonts сканує теку шрифтів лаунчера (dataDir/fonts) на .ttf/.otf/ .woff/.woff2 і повертає список для UI.
func (a *App) ListFonts() []FontFile {
	dir := a.FontsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	exts := map[string]bool{".ttf": true, ".otf": true, ".woff": true, ".woff2": true}
	out := make([]FontFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !exts[ext] {
			continue
		}
		out = append(out, FontFile{
			Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())),
			Path: filepath.Join(dir, e.Name()),
		})
	}
	return out
}

// OpenFontsFolder відкриває теку шрифтів лаунчера у Провіднику.
func (a *App) OpenFontsFolder() error {
	return openPathInExplorer(a.FontsDir())
}

// LoadFontFile повертає файл шрифту як data: URL (base64) для @font-face.
func (a *App) LoadFontFile(path string) string {
	mime, ok := fontMIME[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return ""
	}
	data, ok := readSmallFile(path, 20<<20)
	if !ok {
		return ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// fontMIME — дозволені розширення шрифтів і їхні MIME-типи.
var fontMIME = map[string]string{
	".ttf":   "application/font-sfnt",
	".otf":   "application/vnd.ms-opentype",
	".woff":  "font/woff2",
	".woff2": "font/woff2",
}

// readSmallFile читає звичайний файл, не більший за limit байтів.
func readSmallFile(path string, limit int64) ([]byte, bool) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, false
	}
	data, err := os.ReadFile(path)
	return data, err == nil
}
