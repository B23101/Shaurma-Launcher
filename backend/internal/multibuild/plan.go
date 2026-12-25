package multibuild

import "sort"

// File — стан одного файлу батька або варіанта.
type File struct {
	SHA   string `json:"sha256"`
	Size  int64  `json:"size"`
	ModID string `json:"modId,omitempty"`
}

// Entry — успадкований файл у lock («що я отримав минулого разу»).
type Entry struct {
	SHA   string `json:"sha256"`
	Local string `json:"local,omitempty"` // що записано у варіант, якщо це не копія батька (злиття параметрів)
	Size  int64  `json:"size"`
	From  string `json:"from"`
	How   string `json:"how"` // link | copy
	ModID string `json:"modId,omitempty"`
	// Missing — файл прибрали вручну; лаунчер чекає рішення гравця.
	Missing bool `json:"missing,omitempty"`
}

func (e Entry) written() string {
	if e.Local != "" {
		return e.Local
	}
	return e.SHA
}

// Mine — файл за шляхом батька, який належить варіанту.
type Mine struct {
	Reason string `json:"reason"` // edited | own | once | parent-removed | kept | taken
	// Seen — версія батька, про яку гравець уже знає. Інша = «у батька новіша».
	Seen   string `json:"seen,omitempty"`
	Parent string `json:"parent,omitempty"`
}

// Conflict — у батька версія, відмінна від тієї, яку бачив гравець.
func (m Mine) Conflict() bool { return m.Parent != "" && m.Parent != m.Seen }

const (
	ActAdd    = "add"    // поставити файл батька
	ActUpdate = "update" // замінити незмінений файл новою версією
	ActRemove = "remove" // прибрати незмінений успадкований
	ActDetach = "detach" // зробити власною копією (розірвати посилання)
	ActMerge  = "merge"  // записати злитий вміст
)

type Action struct {
	Kind string
	Path string
	SHA  string
	How  string
	Data []byte
}

type PlanInput struct {
	Rules  Rules
	From   string
	Parent map[string]File
	Local  map[string]File
	Files  map[string]Entry
	Mine   map[string]Mine
	// Merge зливає параметри (base, parent, local). nil або false — злиття неможливе.
	Merge func(path, baseSHA, parentSHA, localSHA string) ([]byte, string, bool)
}

type PlanResult struct {
	Actions []Action
	Files   map[string]Entry
	Mine    map[string]Mine
	Skipped []string // мод уже є у варіанті власним файлом
}

// Plan — тристороннє злиття. Чиста функція: файлову систему не чіпає.
// Видаляється лише успадкований файл, чий вміст дорівнює записаному в lock.
func Plan(in PlanInput) PlanResult {
	res := PlanResult{Files: map[string]Entry{}, Mine: map[string]Mine{}}
	paths := map[string]bool{}
	for p := range in.Parent {
		paths[p] = true
	}
	for p := range in.Files {
		paths[p] = true
	}
	for p := range in.Mine {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)

	// Моди, що вже стоять у варіанті власними файлами.
	ownMods := map[string]bool{}
	for p, f := range in.Local {
		if f.ModID != "" && Category(p) == CatMods {
			if _, inherited := in.Files[p]; !inherited {
				if pf, ok := in.Parent[p]; !ok || pf.SHA != f.SHA {
					ownMods[f.ModID] = true
				}
			}
		}
	}

	how := func(p string) string {
		if in.Rules.Storage != StorageCopy && Linkable(p) {
			return "link"
		}
		return "copy"
	}

	for _, p := range sorted {
		if Forbidden(p) {
			continue
		}
		pf, hasP := in.Parent[p]
		b, hasB := in.Files[p]
		l, hasL := in.Local[p]
		m, hasM := in.Mine[p]
		modID := pf.ModID
		if modID == "" {
			modID = b.ModID
		}
		if modID == "" {
			modID = l.ModID
		}
		rule := in.Rules.Effective(p, modID)
		unchanged := hasB && hasL && l.SHA == b.written()

		release := func(reason, seen, parent string) {
			if b.How == "link" {
				res.Actions = append(res.Actions, Action{Kind: ActDetach, Path: p})
			}
			res.Mine[p] = Mine{Reason: reason, Seen: seen, Parent: parent}
		}
		put := func(kind string) {
			h := how(p)
			res.Actions = append(res.Actions, Action{Kind: kind, Path: p, SHA: pf.SHA, How: h})
			res.Files[p] = Entry{SHA: pf.SHA, Size: pf.Size, From: in.From, How: h, ModID: pf.ModID}
		}
		remove := func() { res.Actions = append(res.Actions, Action{Kind: ActRemove, Path: p}) }

		switch rule.Mode {
		case ModeOff:
			if unchanged {
				remove()
			} else if hasB && hasL {
				release("kept", "", "")
			} else if hasM {
				res.Mine[p] = Mine{Reason: m.Reason}
			}
			continue
		case ModeOnce:
			switch {
			case hasB && hasL:
				release("once", "", "")
			case hasM:
				res.Mine[p] = Mine{Reason: m.Reason}
			case hasP && !hasL && !(modID != "" && ownMods[modID]):
				res.Actions = append(res.Actions, Action{Kind: ActAdd, Path: p, SHA: pf.SHA, How: "copy"})
				res.Mine[p] = Mine{Reason: "once"}
			}
			continue
		}

		if !hasP {
			switch {
			case unchanged:
				remove()
			case hasB && hasL:
				release("parent-removed", "", "")
			case hasM && hasL:
				res.Mine[p] = Mine{Reason: m.Reason}
			}
			continue
		}

		switch {
		case hasM && m.Reason == "taken" && hasL: // «зробити своїм»
			m.Parent = pf.SHA
			res.Mine[p] = m
		case hasL && l.SHA == pf.SHA:
			// Уже як у батька (зокрема після перерваного збирання).
			h := how(p)
			if h == "copy" && b.How == "link" {
				res.Actions = append(res.Actions, Action{Kind: ActDetach, Path: p})
			}
			if h == "link" {
				res.Actions = append(res.Actions, Action{Kind: ActUpdate, Path: p, SHA: pf.SHA, How: h})
			}
			res.Files[p] = Entry{SHA: pf.SHA, Size: pf.Size, From: in.From, How: h, ModID: pf.ModID}
		case hasB && !hasL:
			b.Missing = true
			res.Files[p] = b
		case hasB && l.SHA == b.written():
			if b.SHA == pf.SHA && (b.Local != "" || b.How == how(p)) { // нічого не змінилось
				res.Files[p] = b
			} else {
				put(ActUpdate)
			}
		case hasB: // гравець змінив файл
			switch {
			case rule.Edit == EditParentWins:
				put(ActUpdate)
			case rule.Edit == EditMerge && in.Merge != nil:
				data, sha, ok := in.Merge(p, b.SHA, pf.SHA, l.SHA)
				if ok {
					res.Actions = append(res.Actions, Action{Kind: ActMerge, Path: p, SHA: sha, Data: data})
					res.Files[p] = Entry{SHA: pf.SHA, Local: sha, Size: int64(len(data)), From: in.From, How: "copy"}
				} else {
					release("edited", b.SHA, pf.SHA)
				}
			default:
				release("edited", b.SHA, pf.SHA)
			}
		case hasM:
			if rule.Edit == EditParentWins && m.Reason == "edited" {
				put(ActUpdate)
			} else if !hasL && (m.Reason == "parent-removed" || m.Reason == "kept") {
				put(ActAdd)
			} else {
				m.Parent = pf.SHA
				res.Mine[p] = m
			}
		case hasL:
			res.Mine[p] = Mine{Reason: "own", Parent: pf.SHA}
		case pf.ModID != "" && Category(p) == CatMods && ownMods[pf.ModID]:
			res.Skipped = append(res.Skipped, p)
		default:
			put(ActAdd)
		}
	}
	// Спершу прибирання: оновлений мод не повинен ні на мить стояти двома jar.
	order := map[string]int{ActRemove: 0, ActDetach: 1, ActUpdate: 2, ActMerge: 2, ActAdd: 3}
	sort.SliceStable(res.Actions, func(i, j int) bool { return order[res.Actions[i].Kind] < order[res.Actions[j].Kind] })
	return res
}
