package cloud

import "slices"

// Дії плану оновлення.
const (
	ActionAdd    = "add"
	ActionUpdate = "update"
	ActionDelete = "delete"
)

// Change — що станеться з одним файлом, якщо прийняти хмарну версію.
type Change struct {
	Path     string `json:"path"`
	Action   string `json:"action"`
	Conflict bool   `json:"conflict"` // змінено і тут, і в хмарі
	Size     int64  `json:"size"`
	Remote   File   `json:"-"`
	// Replaces — той самий мод іншої версії під іншою назвою, який поступиться місцем.
	Replaces string `json:"replaces,omitempty"`
	// Removed — цей мод прибрали на цьому ПК, а в хмарі він оновився.
	Removed bool `json:"removed,omitempty"`
	// Mergeable — файл із параметрами: можна взяти хмарний і лишити власні зміни.
	Mergeable bool `json:"mergeable,omitempty"`
}

// Merge — тристороннє злиття. base — стан останньої згоди (шлях -> хеш), local — те, що на диску
// зараз (лише для шляхів із base і remote), remote — хмарний знімок. Власні зміни, яких хмара не
// торкалась, у план не входять.
func Merge(base map[string]string, local map[string]string, remote *Snapshot) []Change {
	files := remote.Index()
	all := map[string]bool{}
	for p := range base {
		all[p] = true
	}
	for p := range files {
		all[p] = true
	}
	var out []Change
	for _, p := range sortedKeys(all) {
		f, inRemote := files[p]
		// Шлях, якого інший пристрій не вибирав у копію, не вважається видаленим.
		if !inRemote && (p[0] == '@' || len(remote.Selection.Included) == 0 || !remote.Selection.Has(p)) {
			continue
		}
		b, r, l := base[p], f.Hash, local[p]
		if r == l || r == b {
			continue
		}
		c := Change{Path: p, Conflict: l != b, Size: f.Size, Remote: f}
		switch {
		case r == "":
			c.Action = ActionDelete
		case l == "":
			c.Action = ActionAdd
		default:
			c.Action = ActionUpdate
		}
		out = append(out, c)
	}
	return out
}

// MarkMods узгоджує нові моди з тими, що вже є: у моду нової версії інша назва файлу, тож просте додавання дало б
// дві версії одного мода або повернуло б той, який гравець прибрав. have — моди цього ПК, base — спільна версія.
func MarkMods(changes []Change, have []File, base []File) []Change {
	going := map[string]int{} // видалення з плану за шляхом
	for i, c := range changes {
		if c.Action == ActionDelete {
			going[c.Path] = i
		}
	}
	drop := map[int]bool{}
	for i := range changes {
		c := &changes[i]
		if c.Action != ActionAdd || !IsMod(c.Path) {
			continue
		}
		keys := modKeys(c.Remote)
		if len(keys) == 0 {
			continue
		}
		mine := slices.IndexFunc(have, func(f File) bool { return f.Path != c.Path && sharesKey(modKeys(f), keys) })
		if mine >= 0 {
			c.Action, c.Replaces = ActionUpdate, have[mine].Path
			if d, ok := going[c.Replaces]; ok {
				c.Conflict = c.Conflict || changes[d].Conflict
				drop[d] = true
			} else {
				c.Conflict = true
			}
			continue
		}
		if slices.ContainsFunc(base, func(f File) bool { return IsMod(f.Path) && sharesKey(modKeys(f), keys) }) {
			c.Conflict, c.Removed = true, true
		}
	}
	var out []Change
	for i, c := range changes {
		if !drop[i] {
			out = append(out, c)
		}
	}
	return out
}
