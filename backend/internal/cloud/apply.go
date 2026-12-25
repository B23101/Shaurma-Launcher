package cloud

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/safedel"
	shsync "shaurma-launcher-backend/internal/sync"
)

// Write — один крок застосування: From "" — видалити файл.
type Write struct {
	Path string
	From string // перевірений файл зі сцени
}

type journal struct {
	At    time.Time `json:"at"`
	Done  bool      `json:"done"`
	Saved []string  `json:"saved"` // були на диску: копії лежать у files/
	Added []string  `json:"added"` // не існували
}

const undoKeep = 14 * 24 * time.Hour

// Apply міняє файли в root, спершу зберігаючи точку відкату в undoRoot/<id>. Будь-яка помилка
// повертає все як було.
func Apply(root, undoRoot string, writes []Write) (string, error) {
	pruneUndo(undoRoot)
	id := time.Now().Format("20060102-150405.000000")
	dir := filepath.Join(undoRoot, id)
	j := journal{At: time.Now()}
	for _, w := range writes {
		full, err := shsync.SafeJoin(root, w.Path)
		if err != nil {
			return "", err
		}
		st, err := os.Lstat(full)
		switch {
		case errors.Is(err, os.ErrNotExist):
			if w.From != "" {
				j.Added = append(j.Added, w.Path)
			}
		case err != nil:
			return "", err
		case !st.Mode().IsRegular():
			return "", errors.New("на місці файлу стоїть тека або посилання: " + w.Path)
		default:
			if err := copyFile(full, filepath.Join(dir, "files", filepath.FromSlash(w.Path))); err != nil {
				return "", err
			}
			j.Saved = append(j.Saved, w.Path)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := writeJournal(dir, j); err != nil {
		return "", err
	}
	// Спершу видалення: на Windows «Mod.jar» і «mod.jar» — один файл, і видалення після запису прибрало б новий.
	ordered := append([]Write(nil), writes...)
	sort.SliceStable(ordered, func(i, k int) bool { return ordered[i].From == "" && ordered[k].From != "" })
	for _, w := range ordered {
		full, err := shsync.SafeJoin(root, w.Path)
		if err == nil {
			if w.From == "" {
				if err = os.Remove(full); errors.Is(err, os.ErrNotExist) {
					err = nil
				}
			} else {
				err = copyFile(w.From, full)
			}
		}
		if err != nil {
			if rerr := Undo(root, undoRoot, id); rerr != nil {
				return "", errors.Join(err, rerr)
			}
			return "", err
		}
	}
	j.Done = true
	return id, writeJournal(dir, j)
}

func writeJournal(dir string, j journal) error {
	return atomicfile.WriteJSONAtomic(filepath.Join(dir, "journal.json"), j)
}

func readJournal(dir string) (journal, error) {
	var j journal
	data, err := os.ReadFile(filepath.Join(dir, "journal.json"))
	if err != nil {
		return j, err
	}
	return j, json.Unmarshal(data, &j)
}

// Undo повертає стан до застосування.
func Undo(root, undoRoot, id string) error {
	if checkUndoID(id) != nil {
		return errors.New("некоректна точка відкату")
	}
	dir := filepath.Join(undoRoot, id)
	j, err := readJournal(dir)
	if err != nil {
		return errors.New("точки відкату вже немає")
	}
	for _, p := range j.Added {
		full, err := shsync.SafeJoin(root, p)
		if err != nil {
			return err
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, p := range j.Saved {
		full, err := shsync.SafeJoin(root, p)
		if err != nil {
			return err
		}
		if err := copyFile(filepath.Join(dir, "files", filepath.FromSlash(p)), full); err != nil {
			return err
		}
	}
	return safedel.RemoveAll(dir)
}

func checkUndoID(id string) error {
	if id == "" || id != filepath.Base(id) || id == "." || id == ".." {
		return errors.New("bad id")
	}
	return nil
}

// UndoPoint — точка відкату.
type UndoPoint struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Files int       `json:"files"`
}

// UndoPoints — нові першими.
func UndoPoints(undoRoot string) []UndoPoint {
	entries, _ := os.ReadDir(undoRoot)
	var out []UndoPoint
	for _, e := range entries {
		if j, err := readJournal(filepath.Join(undoRoot, e.Name())); err == nil {
			out = append(out, UndoPoint{ID: e.Name(), At: j.At, Files: len(j.Saved) + len(j.Added)})
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].At.After(out[k].At) })
	return out
}

// Recover відкочує застосування, обірване вимкненням ПК.
func Recover(root, undoRoot string) error {
	entries, _ := os.ReadDir(undoRoot)
	for _, e := range entries {
		j, err := readJournal(filepath.Join(undoRoot, e.Name()))
		if err == nil && !j.Done {
			if err := Undo(root, undoRoot, e.Name()); err != nil {
				return err
			}
		}
	}
	return nil
}

func pruneUndo(undoRoot string) {
	for _, p := range UndoPoints(undoRoot) {
		if time.Since(p.At) > undoKeep {
			_ = safedel.RemoveAll(filepath.Join(undoRoot, p.ID))
		}
	}
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteVia(dst, func(tmp string) (err error) {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}
