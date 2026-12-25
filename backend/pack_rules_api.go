package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/packrules"
	"shaurma-launcher-backend/internal/sync"
)

// packRulesPath — правила, що діють у збірці (з маніфесту Shaurma або з імпортованого паку друга).
func (a *App) packRulesPath(packID string) string {
	return filepath.Join(packrules.Dir(a.gameDir(packID)), packrules.FileName)
}

// exportRulesPath — правила автора «для друзів»: на його власну гру не діють.
func (a *App) exportRulesPath(packID string) string {
	return filepath.Join(packrules.Dir(a.gameDir(packID)), packrules.ExportFileName)
}

// applyPackRulesBeforeLaunch — крок запуску: правила збірки змінюють options.txt і конфіги гравця.
func (a *App) applyPackRulesBeforeLaunch(packID string, buf *console.Buffer) {
	r, err := packrules.Load(a.packRulesPath(packID))
	if err != nil {
		if buf != nil {
			buf.AppendLevel(console.LevelWarn, "Правила збірки: "+err.Error())
		}
		return
	}
	r = packrules.Without(r, a.packRulesOff(packID))
	if r.Empty() {
		return
	}
	res := packrules.Apply(a.gameDir(packID), r)
	if buf == nil {
		return
	}
	if len(res.Changed) > 0 {
		buf.AppendLevel(console.LevelInfo, "Правила збірки оновили: "+strings.Join(res.Changed, ", "))
	}
	for _, e := range res.Errors {
		buf.AppendLevel(console.LevelWarn, "Правило збірки не застосовано: "+e)
	}
}

func (a *App) packRulesOffPath(packID string) string {
	return filepath.Join(packrules.Dir(a.gameDir(packID)), packrules.OffFileName)
}

func (a *App) packRulesOff(packID string) []string {
	var off []string
	if data, err := os.ReadFile(a.packRulesOffPath(packID)); err == nil {
		_ = json.Unmarshal(data, &off)
	}
	return off
}

// GetPackLockedRules — що збірка packID повертає при кожному запуску.
func (a *App) GetPackLockedRules(packID string) ([]packrules.Locked, error) {
	r, err := packrules.Load(a.packRulesPath(packID))
	if err != nil {
		return []packrules.Locked{}, err
	}
	return packrules.LockedList(r, a.packRulesOff(packID)), nil
}

// SetPackLockedRules вимикає (off) або повертає правила за їхніми ID.
func (a *App) SetPackLockedRules(packID string, ids []string, off bool) error {
	list := slices.DeleteFunc(a.packRulesOff(packID), func(id string) bool { return slices.Contains(ids, id) })
	if off {
		list = append(list, ids...)
	}
	return atomicfile.WriteJSONAtomic(a.packRulesOffPath(packID), list)
}

// storeManifestRules зберігає правила з маніфесту Shaurma-збірки й чистить теки з правилом «прибирати зайве».
func (a *App) storeManifestRules(packID string, m *sync.PackManifest, st *sync.InstallState) {
	gameDir := a.gameDir(packID)
	var r packrules.Rules
	if m != nil && m.SettingsRules != nil {
		r = packrules.Normalize(*m.SettingsRules)
	}
	if err := packrules.Save(a.packRulesPath(packID), r); err != nil {
		log.Printf("pack-rules %s: %v", packID, err)
	}
	if len(r.Folders) == 0 {
		return
	}
	known, roots := st.KnownPaths()
	maps.Copy(known, m.ListedPaths())
	roots = append(roots, m.FullRoots()...)
	// Чистимо лише всередині тек, повний вміст яких відомий з архівів збірки: інакше зникли б файли гравця.
	var safe []packrules.FolderRule
	for _, d := range r.Folders {
		for _, root := range roots {
			if d.Path == root || strings.HasPrefix(d.Path, root+"/") {
				safe = append(safe, d)
				break
			}
		}
	}
	if len(safe) == 0 {
		return
	}
	r.Folders = safe
	if removed := packrules.CleanFolders(gameDir, r, known); len(removed) > 0 {
		log.Printf("pack-rules %s: прибрано застарілих файлів: %d", packID, len(removed))
		a.emit("installer:log", fmt.Sprintf("Прибрано застарілих файлів: %d", len(removed)))
	}
}

// PackRulesView — правила і що є в грі для підказок редактора.
type PackRulesView struct {
	Rules   packrules.Rules `json:"rules"`
	Options []string        `json:"options"`
	Configs []string        `json:"configs"`
	Folders []string        `json:"folders"`
}

// GetPackExportRules — правила «для друзів» збірки packID + ключі з options.txt і список конфігів.
func (a *App) GetPackExportRules(packID string) (PackRulesView, error) {
	r, err := packrules.Load(a.exportRulesPath(packID))
	if err != nil {
		return PackRulesView{}, err
	}
	gameDir := a.gameDir(packID)
	v := PackRulesView{Rules: r}
	v.Options = docKeys(filepath.Join(gameDir, packrules.OptionsFile), packrules.OptionsFile)
	v.Configs, v.Folders = listGameFiles(gameDir)
	return v, nil
}

// SavePackExportRules зберігає правила «для друзів».
func (a *App) SavePackExportRules(packID string, r packrules.Rules) error {
	return packrules.Save(a.exportRulesPath(packID), r)
}

// GetPackFileKeys — параметри файлу гри (для підказок) і їхні поточні значення.
func (a *App) GetPackFileKeys(packID, rel string) map[string]string {
	rel = packrules.CleanRel(rel)
	if rel == "" {
		rel = packrules.OptionsFile
	}
	p := filepath.Join(a.gameDir(packID), filepath.FromSlash(rel))
	data, err := os.ReadFile(p)
	if err != nil {
		return map[string]string{}
	}
	d := packrules.Parse(packrules.FormatOf(rel), string(data))
	out := map[string]string{}
	for _, k := range d.Keys() {
		if len(out) >= 2000 {
			break
		}
		v, _ := d.Get(k)
		out[k] = v
	}
	return out
}

func docKeys(p, rel string) []string {
	data, err := os.ReadFile(p)
	if err != nil {
		return []string{}
	}
	keys := packrules.Parse(packrules.FormatOf(rel), string(data)).Keys()
	sort.Strings(keys)
	return keys
}

// listGameFiles — конфіги (config/, defaultconfigs/, *.txt у корені) і теки верхніх двох рівнів.
func listGameFiles(gameDir string) (configs, folders []string) {
	configs, folders = []string{}, []string{}
	skip := map[string]bool{"saves": true, "logs": true, "crash-reports": true, "screenshots": true, ".shaurma": true,
		"mods": false, "versions": true, "libraries": true, "assets": true, "natives": true}
	_ = filepath.WalkDir(gameDir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(gameDir, p)
		if rerr != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		depth := strings.Count(rel, "/")
		if e.IsDir() {
			if skip[strings.Split(rel, "/")[0]] || depth > 4 {
				return filepath.SkipDir
			}
			if depth <= 1 {
				folders = append(folders, rel)
			}
			return nil
		}
		if len(configs) >= 3000 {
			return filepath.SkipAll
		}
		ext := strings.ToLower(filepath.Ext(rel))
		top := strings.Split(rel, "/")[0]
		switch {
		case top == "config" || top == "defaultconfigs" || top == "kubejs":
			if ext == ".toml" || ext == ".json" || ext == ".cfg" || ext == ".properties" || ext == ".yml" || ext == ".yaml" || ext == ".txt" || ext == ".ini" {
				configs = append(configs, rel)
			}
		case depth == 0 && (ext == ".txt" || ext == ".properties" || ext == ".json"):
			configs = append(configs, rel)
		}
		return nil
	})
	sort.Strings(configs)
	sort.Strings(folders)
	return configs, folders
}

// exportRulesFiles — що вбудувати в експорт: правила «для друзів» (діють у лаунчері Shaurma) і options.txt,
// уже підправлений цими правилами (діє й без файлу правил). Свій options.txt автора не змінюється.
func (a *App) exportRulesFiles(packID string) map[string][]byte {
	r, err := packrules.Load(a.exportRulesPath(packID))
	if err != nil || r.Empty() {
		return nil
	}
	r = packrules.Normalize(r)
	out := map[string][]byte{}
	if data, err := json.MarshalIndent(r, "", "  "); err == nil {
		out[".shaurma/"+packrules.FileName] = data
	}
	gameDir := a.gameDir(packID)
	tmp, err := os.MkdirTemp("", "shaurma-export-rules-")
	if err != nil {
		return out
	}
	defer os.RemoveAll(tmp)
	// Копіюємо файли, яких стосуються правила, у тимчасову теку й застосовуємо правила там.
	touched := map[string]bool{}
	for _, v := range r.Values {
		f := v.File
		if f == "" {
			f = packrules.OptionsFile
		}
		touched[f] = true
	}
	for _, f := range r.Files {
		touched[f.File] = true
	}
	for rel := range touched {
		if data, err := os.ReadFile(filepath.Join(gameDir, filepath.FromSlash(rel))); err == nil {
			dst := filepath.Join(tmp, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	// Для файлів експорту «типово» (лише якщо параметра ще немає) означає «взяти значення автора»:
	// у свіжій копії файлу параметр уже є, тому застосовуємо такі правила як «завжди».
	forExport := r
	forExport.Values = append([]packrules.ValueRule(nil), r.Values...)
	for i := range forExport.Values {
		if forExport.Values[i].Mode == packrules.ModeDefault {
			forExport.Values[i].Mode = packrules.ModeForce
		}
	}
	forExport.Files = append([]packrules.FileRule(nil), r.Files...)
	for i := range forExport.Files {
		if forExport.Files[i].Mode == packrules.ModeDefault {
			forExport.Files[i].Mode = packrules.ModeForce
		}
	}
	res := packrules.Apply(tmp, forExport)
	for _, rel := range res.Changed {
		if data, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(rel))); err == nil {
			out[rel] = data
		}
	}
	return out
}
