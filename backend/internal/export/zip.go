package export

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
)

// writeZip створює .zip архів з усіма включеними файлами.
func writeZip(outPath, gameDir string, allFiles []string, progress ProgressFn) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for i, p := range allFiles {
		entry := p
		if err := zipAddFile(zw, entry, filepath.Join(gameDir, filepath.FromSlash(p))); err != nil {
			return fmt.Errorf("zip %s: %w", p, err)
		}
		if progress != nil {
			progress(Progress{Stage: "pack", Current: i + 1, Total: len(allFiles), FileName: p})
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return f.Close()
}
