// Package multibuild — варіанти збірки: успадкування файлів від батька,
// спільне сховище за хешем і двостороння синхронізація налаштувань.
package multibuild

import (
	"path"
	"strings"
)

// Ref — місце збірки в мультизбірці (поле multi в instance.json).
type Ref struct {
	Group  string `json:"group"`
	Parent string `json:"parent,omitempty"`
	Label  string `json:"label,omitempty"`
	Root   bool   `json:"root,omitempty"`
	Order  int    `json:"order,omitempty"`
	// CopiedFrom — «створено з», коли все взято один раз і зв'язку вже немає.
	CopiedFrom string `json:"copiedFrom,omitempty"`
	// ExportID, ShareID — який учасник береться типово для експорту й для друзів (лише в головної).
	ExportID string `json:"exportId,omitempty"`
	ShareID  string `json:"shareId,omitempty"`
	// Sidebar — показувати варіант у бічній панелі поруч зі звичайними збірками.
	Sidebar bool `json:"sidebar,omitempty"`
}

const (
	ModeSync = "sync"
	ModeOnce = "once"
	ModeOff  = "off"

	EditKeepMine   = "keep-mine"
	EditParentWins = "parent-wins"
	EditMerge      = "merge"

	StorageShared = "shared"
	StorageCopy   = "full-folder"

	CatMods          = "mods"
	CatShaders       = "shaderpacks"
	CatResourcepacks = "resourcepacks"
	CatConfig        = "config"
	CatOther         = "other"

	// ServiceDir — службова тека лаунчера всередині .minecraft.
	ServiceDir = ".shaurma"
)

// Categories — порядок категорій в інтерфейсі.
var Categories = []string{CatMods, CatShaders, CatResourcepacks, CatConfig, CatOther}

type Rule struct {
	Mode string `json:"mode"`
	Edit string `json:"edit,omitempty"`
}

type PathRule struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Edit string `json:"edit,omitempty"`
}

type ModRule struct {
	ModID string `json:"modId"`
	Mode  string `json:"mode"`
}

// Launch — які групи параметрів запуску беруться від батька.
type Launch struct {
	RAM      bool `json:"ram"`
	Java     bool `json:"java"`
	JVMArgs  bool `json:"jvmArgs"`
	Window   bool `json:"window"`
	Commands bool `json:"commands"`
	Account  bool `json:"account"`
	AutoJoin bool `json:"autoJoin"`
}

func (l Launch) Any() bool {
	return l.RAM || l.Java || l.JVMArgs || l.Window || l.Commands || l.Account || l.AutoJoin
}

type OnceRecord struct {
	What string `json:"what"`
	From string `json:"from"`
	At   string `json:"at"`
}

type Rules struct {
	Schema     int             `json:"schema"`
	Parent     string          `json:"parent"`
	Storage    string          `json:"storage"`
	Categories map[string]Rule `json:"categories"`
	Paths      []PathRule      `json:"paths,omitempty"`
	Mods       []ModRule       `json:"mods,omitempty"`
	Launch     Launch          `json:"launch"`
	Once       []OnceRecord    `json:"once,omitempty"`
}

// DefaultRules — моди, шейдери, ресурспаки й конфіги синхронізуються, решта не береться.
func DefaultRules(parent string) Rules {
	return Rules{
		Schema: 1, Parent: parent, Storage: StorageShared,
		Categories: map[string]Rule{
			CatMods:          {Mode: ModeSync},
			CatShaders:       {Mode: ModeSync},
			CatResourcepacks: {Mode: ModeSync},
			CatConfig:        {Mode: ModeSync, Edit: EditKeepMine},
			CatOther:         {Mode: ModeOff},
		},
	}
}

// Inherits — чи лишається зв'язок із батьком (хоч одне правило sync).
func (r Rules) Inherits() bool {
	if r.Parent == "" {
		return false
	}
	if r.Launch.Any() {
		return true
	}
	for _, c := range r.Categories {
		if c.Mode == ModeSync {
			return true
		}
	}
	for _, p := range r.Paths {
		if p.Mode == ModeSync {
			return true
		}
	}
	for _, m := range r.Mods {
		if m.Mode == ModeSync {
			return true
		}
	}
	return false
}

// Шляхи, які ніколи не успадковуються.
var neverInherit = []string{
	ServiceDir, "saves", "screenshots", "logs", "crash-reports", "backups", "session.lock",
	"profile.json", "modrinth_logs", "mods/.connector", ".sable", "local/crash_assistant",
	"mods/mcef-libraries", "mods/mcef-cache", "config/super_resolution/libraries",
	"config/epicfight/native", "essential", ".mixin.out", ".fabric", ".quilt", "__MACOSX",
	".cache", "libraries", "versions", "assets", "natives", "usercache.json", "usernamecache.json",
}

func under(rel, prefix string) bool {
	return rel == prefix || strings.HasPrefix(rel, prefix+"/")
}

// Forbidden — шлях, що не потрапляє в успадкування за жодних правил.
func Forbidden(rel string) bool {
	low := strings.ToLower(rel)
	for _, p := range neverInherit {
		if under(low, strings.ToLower(p)) {
			return true
		}
	}
	return strings.HasSuffix(low, ".log") || strings.HasSuffix(low, ".part") ||
		strings.HasSuffix(low, ".tmp") || strings.HasSuffix(low, tmpSuffix)
}

// Category — до якої категорії належить файл.
func Category(rel string) string {
	switch {
	case under(rel, "mods"):
		return CatMods
	case under(rel, "shaderpacks"):
		return CatShaders
	case under(rel, "resourcepacks"):
		return CatResourcepacks
	case under(rel, "config"), under(rel, "defaultconfigs"), rel == "options.txt",
		strings.HasPrefix(rel, "options") && !strings.Contains(rel, "/"):
		return CatConfig
	}
	return CatOther
}

// Effective — режим для файлу: категорія → тека → файл → правило за модом.
func (r Rules) Effective(rel, modID string) Rule {
	res := r.Categories[Category(rel)]
	if res.Mode == "" {
		res.Mode = ModeOff
	}
	best := -1
	for _, p := range r.Paths {
		clean := strings.Trim(path.Clean("/"+strings.ReplaceAll(p.Path, "\\", "/")), "/")
		if clean != "" && under(rel, clean) && len(clean) > best {
			best = len(clean)
			res.Mode = p.Mode
			if p.Edit != "" {
				res.Edit = p.Edit
			}
		}
	}
	if modID != "" {
		for _, m := range r.Mods {
			if strings.EqualFold(m.ModID, modID) {
				res.Mode = m.Mode
			}
		}
	}
	if res.Edit == "" {
		res.Edit = EditKeepMine
	}
	return res
}

// Linkable — лише jar і zip: їх ніхто не редагує на місці, тож посилання безпечне.
// Розпаковані паки й шейдери копіюються: правка файлу у варіанті не повинна міняти основу.
func Linkable(rel string) bool {
	low := strings.ToLower(rel)
	for _, ext := range []string{".jar", ".jar.disabled", ".zip", ".zip.disabled"} {
		if strings.HasSuffix(low, ext) {
			return Category(low) != CatConfig
		}
	}
	return false
}
