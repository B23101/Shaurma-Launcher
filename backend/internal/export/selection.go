package export

import (
	"strings"
)

// exportSelection — дерево правил вибору (шлях → включити/виключити).
type exportSelection struct {
	include map[string]bool
}

// PathFilter — публічна обгортка над деревом правил вибору.
type PathFilter struct {
	sel *exportSelection
}

// NewPathFilter будує фільтр за списками вибраних (included) і знятих (excluded) шляхів.
func NewPathFilter(included, excluded []string) *PathFilter {
	if len(included) == 0 && len(excluded) == 0 {
		return &PathFilter{}
	}
	return &PathFilter{sel: newExportSelection(included, excluded)}
}

// Includes — чи потрапляє шлях (файл) в експорт.
func (f *PathFilter) Includes(path string) bool {
	if f == nil || f.sel == nil {
		return true
	}
	return f.sel.included(path)
}

// newExportSelection будує дерево правил із списків включення/виключення.
func newExportSelection(included, excluded []string) *exportSelection {
	m := map[string]bool{}
	for _, p := range included {
		p = normPath(p)
		if p != "" {
			m[p] = true
		}
	}
	for _, p := range excluded {
		p = normPath(p)
		if p != "" {
			m[p] = false
		}
	}
	return &exportSelection{include: m}
}

// included визначає, чи шлях (файл) має потрапити в експорт.
func (s *exportSelection) included(path string) bool {
	path = normPath(path)
	if path == "" {
		return false
	}
	sel := false
	parts := strings.Split(path, "/")
	cur := ""
	for _, part := range parts {
		if cur == "" {
			cur = part
		} else {
			cur = cur + "/" + part
		}
		if v, ok := s.include[cur]; ok {
			sel = v
		}
	}
	return sel
}

// normPath нормалізує відносний шлях.
func normPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimPrefix(p, "./")
	return p
}
