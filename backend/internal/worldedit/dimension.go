package worldedit

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/anvil"
)

// DeleteDim прибирає вимір повністю: гра згенерує його з нуля. У Верхнього світу стираються лише чанки,
// істоти й точки інтересу — гравці, налаштування й дані мап лишаються.
func (w World) DeleteDim(s *Stage, d Dim) error {
	for _, pos := range w.Regions(d) {
		if h, err := anvil.ReadHeader(w.RegionPath(d, pos)); err == nil {
			s.Chunks += h.Count
		}
	}
	roots := []string{d.Dir}
	if d.ID == "minecraft:overworld" {
		roots = roots[:0]
		for _, kind := range chunkKinds {
			roots = append(roots, filepath.Join(d.Dir, kind))
		}
	}
	for _, root := range roots {
		err := filepath.WalkDir(filepath.Join(w.Dir, root), func(p string, e fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil || e.IsDir() || !e.Type().IsRegular() {
				return err
			}
			rel, err := filepath.Rel(w.Dir, p)
			if err != nil {
				return err
			}
			return s.put(filepath.ToSlash(rel), nil)
		})
		if err != nil {
			return err
		}
	}
	if d.ID != "minecraft:the_end" {
		return nil
	}
	// Бій із драконом записано окремо: без скидання новий Край лишився б без дракона.
	files := []string{fileLevel}
	if dir := filepath.ToSlash(d.Dir); strings.HasPrefix(dir, "../") {
		files = append(files, path.Join(path.Dir(dir), fileLevel))
	}
	for _, file := range files {
		doc, err := w.OpenDoc(file)
		if err != nil {
			continue
		}
		data := doc.Root.Compound.Compound("Data")
		changed := false
		if data != nil && data.Has("DragonFight") {
			data.Delete("DragonFight")
			changed = true
		}
		if old := data.Compound("DimensionData").Compound("1"); old != nil && old.Has("DragonFight") {
			old.Delete("DragonFight")
			changed = true
		}
		if changed {
			if err := s.Put(file, doc); err != nil {
				return err
			}
		}
	}
	return nil
}
