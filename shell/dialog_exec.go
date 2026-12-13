package main

import (
	"encoding/json"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// dialogOpts — формат options_json (bridge.h).
type dialogOpts struct {
	Title       string `json:"title"`
	Directories bool   `json:"directories"`
	DefaultName string `json:"defaultName"`
	Filters     []struct {
		Name       string   `json:"name"`
		Extensions []string `json:"extensions"`
	} `json:"filters"`
}

func parseDialogOpts(optsJSON string) dialogOpts {
	var o dialogOpts
	_ = json.Unmarshal([]byte(optsJSON), &o)
	return o
}

// filterPattern перетворює ["png","jpg"] -> "*.png;*.jpg" (формат Wails).
// Приймає і вже готові маски ("*.cert", ".cert"): без цього вийшло б "*.*.cert",
// і діалог не показував жодного файлу.
func filterPattern(exts []string) string {
	if len(exts) == 0 {
		return ""
	}
	out := make([]string, len(exts))
	for i, e := range exts {
		e = strings.TrimPrefix(strings.TrimSpace(e), "*.")
		out[i] = "*." + strings.TrimPrefix(e, ".")
	}
	return strings.Join(out, ";")
}

// dialogOpenFile — один файл або тека ("directories":true).
func dialogOpenFile(optsJSON string) string {
	o := parseDialogOpts(optsJSON)
	app := application.Get()
	if app == nil {
		return ""
	}
	dlg := app.Dialog.OpenFile()
	if o.Title != "" {
		dlg.SetTitle(o.Title)
	}
	dlg.CanChooseDirectories(o.Directories)
	for _, f := range o.Filters {
		if p := filterPattern(f.Extensions); p != "" {
			dlg.AddFilter(f.Name, p)
		}
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}

// dialogOpenFiles — кілька файлів (масив шляхів у JSON).
func dialogOpenFiles(optsJSON string) string {
	o := parseDialogOpts(optsJSON)
	app := application.Get()
	if app == nil {
		return "[]"
	}
	dlg := app.Dialog.OpenFile()
	if o.Title != "" {
		dlg.SetTitle(o.Title)
	}
	for _, f := range o.Filters {
		if p := filterPattern(f.Extensions); p != "" {
			dlg.AddFilter(f.Name, p)
		}
	}
	files, err := dlg.PromptForMultipleSelection()
	if err != nil || files == nil {
		files = []string{}
	}
	b, _ := json.Marshal(files)
	return string(b)
}

// dialogSaveFile — збереження файлу (defaultName — підставлене ім'я).
func dialogSaveFile(optsJSON string) string {
	o := parseDialogOpts(optsJSON)
	app := application.Get()
	if app == nil {
		return ""
	}
	dlg := app.Dialog.SaveFile()
	if o.DefaultName != "" {
		dlg.SetFilename(o.DefaultName)
	}
	for _, f := range o.Filters {
		if p := filterPattern(f.Extensions); p != "" {
			dlg.AddFilter(f.Name, p)
		}
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}
