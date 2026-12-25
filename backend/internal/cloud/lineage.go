package cloud

import (
	"context"
	"slices"
	"strings"
)

// Родовід версій: із нього видно, чи одна версія продовжує іншу, чи вони розійшлися на різних ПК.

const (
	maxLine = 200 // скільки попередніх версій пам'ятає знімок
	maxWalk = 40  // скільки знімків читається, якщо родовід у них не записано
)

// Relation — як чужа версія співвідноситься з тією, на якій стоїть збірка.
type Relation string

const (
	RelSame     Relation = "same"
	RelAhead    Relation = "ahead"    // продовжує нашу: її можна просто взяти
	RelBehind   Relation = "behind"   // уже входить у нашу
	RelDiverged Relation = "diverged" // обидві мають своє: потрібне злиття
)

// Lineage — попередники версії, нові першими. Без записаного родоводу він відновлюється за батьками.
func (r *Repo) Lineage(ctx context.Context, cloudID string, s *Snapshot) []string {
	if s == nil {
		return nil
	}
	if len(s.Line) > 0 || s.Parent == "" {
		return s.Line
	}
	return r.lineOf(ctx, cloudID, append([]string{s.Parent}, s.Merged...))
}

// lineOf — вказані версії разом з усіма їхніми попередниками. Прибрану з Диска версію пропускаємо: далі неї
// родовід невідомий, і злиття поводитиметься обережніше.
func (r *Repo) lineOf(ctx context.Context, cloudID string, ids []string) []string {
	seen := map[string]bool{}
	queue := slices.Clone(ids)
	for reads := 0; len(queue) > 0; {
		id := queue[0]
		queue = queue[1:]
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if reads >= maxWalk {
			continue
		}
		reads++
		s, err := r.Snapshot(ctx, cloudID, id)
		if err != nil {
			continue
		}
		if len(s.Line) > 0 {
			for _, x := range s.Line {
				seen[x] = true
			}
			continue
		}
		queue = append(append(queue, s.Parent), s.Merged...)
	}
	delete(seen, "")
	return newestFirst(sortedKeys(seen))
}

// newestFirst впорядковує версії за часом, записаним у їхніх ID.
func newestFirst(ids []string) []string {
	slices.SortStableFunc(ids, func(a, b string) int {
		x, _ := snapshotTime(a)
		y, _ := snapshotTime(b)
		if c := y.Compare(x); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return ids[:min(len(ids), maxLine)]
}

// Relate порівнює версію other з родоводом otherLine і нашу версію base з родоводом line. ancestor — найновіша
// спільна версія; "" — її не знайдено.
func Relate(base string, line []string, other string, otherLine []string) (rel Relation, ancestor string) {
	switch {
	case other == base:
		return RelSame, base
	case base == "" || slices.Contains(otherLine, base):
		return RelAhead, base
	case slices.Contains(line, other):
		return RelBehind, other
	}
	var common []string
	for _, id := range otherLine {
		if slices.Contains(line, id) {
			common = append(common, id)
		}
	}
	if len(common) == 0 {
		return RelDiverged, ""
	}
	return RelDiverged, newestFirst(common)[0]
}
