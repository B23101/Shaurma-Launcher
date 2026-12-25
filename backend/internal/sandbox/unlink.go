// Package sandbox доповнює gameprocess/sandbox: відділяє файли збірки від спільних перед ізольованим запуском.
package sandbox

import (
	"io"
	"os"
	"path/filepath"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Detach перетворює жорсткі посилання в теках на окремі файли. Моди й ресурспаки можуть бути спільними з іншими
// збірками, і без цього мод у пісочниці, переписавши такий файл, змінив би його всюди.
func Detach(dirs []string) (int, error) {
	n := 0
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if links(p) < 2 {
				return nil
			}
			n++
			return detach(p)
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func detach(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	return atomicfile.WriteVia(path, func(tmp string) error {
		in, err := os.Open(path)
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
		if err == nil {
			err = os.Chtimes(tmp, fi.ModTime(), fi.ModTime())
		}
		return err
	})
}
