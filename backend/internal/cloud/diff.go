package cloud

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"
)

// FileChange — чим файл однієї версії відрізняється від іншої.
type FileChange struct {
	Path    string `json:"path"`
	Action  string `json:"action"`
	Size    int64  `json:"size"`
	OldSize int64  `json:"oldSize,omitempty"`
	// From — попередня назва: той самий мод іншої версії.
	From string `json:"from,omitempty"`
}

// modKeys — за чим упізнати той самий мод у файлі з іншою назвою.
func modKeys(f File) []string {
	var out []string
	if f.Mod != "" {
		out = append(out, "id:"+strings.ToLower(f.Mod))
	}
	if f.Src != nil && f.Src.Modrinth != "" {
		out = append(out, "mr:"+f.Src.Modrinth)
	}
	return out
}

// IsMod — чи є файл модом або плагіном, зокрема вимкненим.
func IsMod(path string) bool {
	low := strings.TrimSuffix(strings.ToLower(path), ".disabled")
	return strings.HasSuffix(low, ".jar") && (strings.HasPrefix(low, "mods/") || strings.HasPrefix(low, "plugins/"))
}

func sharesKey(a, b []string) bool {
	return slices.ContainsFunc(a, func(k string) bool { return slices.Contains(b, k) })
}

// Diff — зміни від old до next. Оновлений мод показується одним рядком, а не «видалено» й «додано».
func Diff(old, next *Snapshot) []FileChange {
	was, now := old.Index(), next.Index()
	var out []FileChange
	var removed []File
	for _, p := range sortedKeys(was) {
		if _, ok := now[p]; !ok {
			removed = append(removed, was[p])
		}
	}
	for _, p := range sortedKeys(now) {
		f := now[p]
		o, had := was[p]
		switch {
		case had && o.Hash == f.Hash:
		case had:
			out = append(out, FileChange{Path: p, Action: ActionUpdate, Size: f.Size, OldSize: o.Size})
		default:
			c := FileChange{Path: p, Action: ActionAdd, Size: f.Size}
			if IsMod(p) {
				i := slices.IndexFunc(removed, func(x File) bool { return IsMod(x.Path) && sharesKey(modKeys(x), modKeys(f)) })
				if i >= 0 {
					c.Action, c.From, c.OldSize = ActionUpdate, removed[i].Path, removed[i].Size
					removed = slices.Delete(removed, i, i+1)
				}
			}
			out = append(out, c)
		}
	}
	for _, f := range removed {
		out = append(out, FileChange{Path: f.Path, Action: ActionDelete, OldSize: f.Size})
	}
	slices.SortFunc(out, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// LineChange — рядок порівняння тексту: Op " ", "+", "-" або "@" (пропущено Skip незмінених рядків).
type LineChange struct {
	Op   string `json:"op"`
	Text string `json:"text,omitempty"`
	Skip int    `json:"skip,omitempty"`
}

// MaxText — більші файли по рядках не порівнюються.
const MaxText = 1 << 20

// IsText — чи можна показати вміст рядками.
func IsText(data []byte) bool {
	return len(data) <= MaxText && !bytes.ContainsRune(data, 0) && utf8.Valid(data)
}

func splitLines(data []byte) []string {
	s := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// DiffText порівнює два тексти по рядках і лишає по три сусідні незмінені рядки навколо змін.
func DiffText(old, next []byte) []LineChange {
	const around, maxOut, maxCells = 3, 3000, 9_000_000
	a, b := splitLines(old), splitLines(next)
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	post := 0
	for post < len(a)-pre && post < len(b)-pre && a[len(a)-1-post] == b[len(b)-1-post] {
		post++
	}
	var all []LineChange
	keep := func(lines []string, op string) {
		for _, l := range lines {
			all = append(all, LineChange{Op: op, Text: l})
		}
	}
	keep(a[:pre], " ")
	x, y := a[pre:len(a)-post], b[pre:len(b)-post]
	if len(x)*len(y) > maxCells {
		keep(x, "-")
		keep(y, "+")
	} else {
		w := len(y) + 1
		lcs := make([]uint32, (len(x)+1)*w)
		for i := len(x) - 1; i >= 0; i-- {
			for j := len(y) - 1; j >= 0; j-- {
				if x[i] == y[j] {
					lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
				} else {
					lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(x) && j < len(y) {
			switch {
			case x[i] == y[j]:
				keep(x[i:i+1], " ")
				i, j = i+1, j+1
			case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
				keep(x[i:i+1], "-")
				i++
			default:
				keep(y[j:j+1], "+")
				j++
			}
		}
		keep(x[i:], "-")
		keep(y[j:], "+")
	}
	keep(a[len(a)-post:], " ")

	near := make([]bool, len(all))
	for i, l := range all {
		if l.Op != " " {
			for k := max(0, i-around); k <= min(len(all)-1, i+around); k++ {
				near[k] = true
			}
		}
	}
	out := []LineChange{}
	for i := 0; i < len(all) && len(out) < maxOut; i++ {
		if near[i] {
			out = append(out, all[i])
			continue
		}
		if n := len(out); n > 0 && out[n-1].Op == "@" {
			out[n-1].Skip++
		} else {
			out = append(out, LineChange{Op: "@", Skip: 1})
		}
	}
	if len(out) == 1 && out[0].Op == "@" {
		return []LineChange{}
	}
	return out
}
