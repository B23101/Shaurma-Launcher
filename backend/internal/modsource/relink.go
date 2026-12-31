package modsource

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Find повертає джерело за номером.
func (s Store) Find(id string) (Source, error) {
	cfg, err := s.Load()
	if err != nil {
		return Source{}, err
	}
	for _, x := range cfg.Sources {
		if x.ID == id {
			return x, nil
		}
	}
	return Source{}, errNoSource
}

// Copies — імена файлів, які джерело поставило в mods.
func (s Store) Copies(id string) []string {
	x, err := s.Find(id)
	switch {
	case err != nil:
		return nil
	case x.Kind == KindFile:
		return []string{x.FileName}
	case x.Kind == KindPick:
		return x.Files
	}
	st, _ := s.loadState()
	return st.Managed
}

// Relink міняє місце джерела: вибір модів і порядок лишаються. Файл з іншою назвою замінює стару копію новою.
func (s Store) Relink(id, path, modsDir string, live bool) error {
	src, err := s.Find(id)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if info.IsDir() == (src.Kind == KindFile) {
		if src.Kind == KindFile {
			return errors.New("оберіть файл .jar, а не теку")
		}
		return errors.New("оберіть теку, а не файл")
	}
	if sameDir(abs, modsDir) || isInside(abs, modsDir) || (src.Kind == KindFolder && isInside(modsDir, abs)) {
		return errors.New("джерело не може лежати в теці модів цієї ж збірки")
	}
	if src.Kind == KindFile && !strings.EqualFold(strings.TrimSuffix(filepath.Base(abs), disabledSuffix), src.FileName) {
		if _, err := s.Add(KindFile, abs, modsDir); err != nil {
			return err
		}
		return s.Detach(id, modsDir, live)
	}
	forget(src)
	return s.change(id, func(x *Source) { x.Path = abs })
}

// Forget відкріплює джерело й нічого не видаляє: його копії стають звичайними модами.
func (s Store) Forget(id string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	for i, x := range cfg.Sources {
		if x.ID != id {
			continue
		}
		if x.Kind == KindFolder {
			_ = os.Remove(s.statePath())
		}
		forget(x)
		cfg.Sources = append(cfg.Sources[:i:i], cfg.Sources[i+1:]...)
		return s.save(cfg)
	}
	return errNoSource
}
