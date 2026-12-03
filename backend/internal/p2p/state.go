// state.go — стан tsnet-ноди на диску.
package p2p

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// nodeStateKeep — скільки останніх тек сесій лишаємо на диску.
const nodeStateKeep = 2

// freshNodeStateDir створює нову (унікальну) теку стану tsnet для однієї сесії.
func freshNodeStateDir(base, prefix string) (string, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", fmt.Errorf("p2p: не вдалося створити %s: %w", base, err)
	}

	dir := filepath.Join(base, prefix+"-"+randomSuffix())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("p2p: не вдалося створити %s: %w", dir, err)
	}
	pruneNodeStateDirs(base, prefix, nodeStateKeep, filepath.Base(dir))
	return dir, nil
}

// dropNodeStateDir прибирає теку сесії (best-effort).
func dropNodeStateDir(dir string) {
	if dir == "" {
		return
	}
	_ = os.RemoveAll(dir)
}

// pruneNodeStateDirs лишає теку keepName і (keep-1) найновіших інших тек із тим самим префіксом — решту видаляє.
func pruneNodeStateDirs(base, prefix string, keep int, keepName string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix+"-") {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) <= keep {
		return
	}
	sort.Slice(dirs, func(i, j int) bool {
		fi, errI := os.Stat(filepath.Join(base, dirs[i]))
		fj, errJ := os.Stat(filepath.Join(base, dirs[j]))
		if errI != nil || errJ != nil {
			return dirs[i] < dirs[j]
		}
		return fi.ModTime().After(fj.ModTime())
	})

	kept := 1
	for _, name := range dirs {
		if name == keepName {
			continue
		}
		if kept < keep {
			kept++
			continue
		}
		_ = os.RemoveAll(filepath.Join(base, name))
	}
}
