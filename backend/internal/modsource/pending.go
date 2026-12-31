package modsource

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Дії, які чекають зупинки гри чи сервера: запущений процес тримає свої jar відкритими.
const (
	PendingRemove  = "remove"
	PendingDisable = "disable"
)

// pendingItem — відкладена дія над одним файлом. Розмір і час зміни відрізняють той самий файл від нового з такою ж назвою.
type pendingItem struct {
	Name   string `json:"name"` // без .disabled
	Action string `json:"action"`
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"`
}

func (s Store) pendingPath() string { return filepath.Join(s.dir(), s.name()+"-pending.json") }

func (s Store) loadPending() []pendingItem {
	var list []pendingItem
	data, err := os.ReadFile(s.pendingPath())
	if err != nil || json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

func (s Store) savePending(list []pendingItem) error {
	if len(list) == 0 {
		if err := os.Remove(s.pendingPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return atomicfile.WriteJSONAtomic(s.pendingPath(), list)
}

func baseName(fileName string) string {
	return strings.TrimSuffix(filepath.Base(fileName), disabledSuffix)
}

// statCopy знаходить файл мода, увімкнений або вимкнений.
func statCopy(modsDir, base string) (path string, info os.FileInfo) {
	for _, n := range []string{base, base + disabledSuffix} {
		p := filepath.Join(modsDir, n)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, fi
		}
	}
	return "", nil
}

// Postpone запам'ятовує дію над файлом до зупинки гри. Нова дія замінює попередню для цього ж файлу.
func (s Store) Postpone(modsDir, fileName, action string) error {
	base := baseName(fileName)
	_, info := statCopy(modsDir, base)
	if info == nil {
		return nil
	}
	list := without(s.loadPending(), func(x pendingItem) bool { return strings.EqualFold(x.Name, base) })
	return s.savePending(append(list, pendingItem{Name: base, Action: action, Size: info.Size(), MTime: info.ModTime().UnixNano()}))
}

// CancelPending скасовує відкладену дію над файлом. Повертає false, якщо її не було.
func (s Store) CancelPending(fileName string) (bool, error) {
	base := baseName(fileName)
	list := s.loadPending()
	rest := without(list, func(x pendingItem) bool { return strings.EqualFold(x.Name, base) })
	if len(rest) == len(list) {
		return false, nil
	}
	return true, s.savePending(rest)
}

// Pending — відкладені дії: назва файлу без .disabled у нижньому регістрі -> дія.
func (s Store) Pending() map[string]string {
	out := map[string]string{}
	for _, x := range s.loadPending() {
		out[strings.ToLower(x.Name)] = x.Action
	}
	return out
}

// PendingAction повертає відкладену дію для файлу з уже прочитаного переліку.
func PendingAction(pending map[string]string, fileName string) string {
	return pending[strings.ToLower(baseName(fileName))]
}

// ApplyPending виконує відкладені дії. Викликати лише тоді, коли гра чи сервер не працює.
// Файл, який не вдалося змінити, лишається в черзі; замінений іншим файл не чіпається.
func (s Store) ApplyPending(modsDir string) (changed int, err error) {
	list := s.loadPending()
	if len(list) == 0 {
		return 0, nil
	}
	var left []pendingItem
	for _, x := range list {
		base := baseName(x.Name)
		path, info := statCopy(modsDir, base)
		if info == nil || info.Size() != x.Size || info.ModTime().UnixNano() != x.MTime {
			continue
		}
		var e error
		switch x.Action {
		case PendingRemove:
			e = removeCopy(modsDir, base)
		case PendingDisable:
			if strings.HasSuffix(path, disabledSuffix) {
				continue
			}
			e = os.Rename(path, path+disabledSuffix)
		default:
			continue
		}
		if e != nil {
			left = append(left, x)
			err = errors.Join(err, fmt.Errorf("%s: %w", base, e))
			continue
		}
		changed++
	}
	return changed, errors.Join(err, s.savePending(left))
}

// keepWanted знімає з черги видалення файлів, які знову потрібні джерелам.
func (s Store) keepWanted(items []item) error {
	list := s.loadPending()
	if len(list) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, it := range items {
		want[strings.ToLower(it.name)] = true
	}
	rest := without(list, func(x pendingItem) bool {
		return x.Action == PendingRemove && want[strings.ToLower(x.Name)]
	})
	if len(rest) == len(list) {
		return nil
	}
	return s.savePending(rest)
}

func without(list []pendingItem, drop func(pendingItem) bool) []pendingItem {
	out := make([]pendingItem, 0, len(list))
	for _, x := range list {
		if !drop(x) {
			out = append(out, x)
		}
	}
	return out
}
