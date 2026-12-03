//go:build linux

package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// flatpakSeedDir — тека всередині Flatpak-образу.
const flatpakSeedDir = "/app/shaurma-seed"

func runningInsideFlatpak() bool {
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

// seedFromFlatpakIfNeeded копіює запечений набір компонентів у exeDir().
func seedFromFlatpakIfNeeded() {
	if !runningInsideFlatpak() {
		return
	}
	dir := exeDir()

	needCore := launcherIncomplete()
	needManifest := !fileExists(filepath.Join(dir, "launcher-version.json"))
	needUpdaterUI := !dirHasFiles(filepath.Join(dir, "updater-frontend"))
	if seedNewerThan(filepath.Join(flatpakSeedDir, "launcher-version.json"), filepath.Join(dir, "launcher-version.json")) {
		needCore, needManifest, needUpdaterUI = true, true, true
	}
	if !needCore && !needManifest && !needUpdaterUI {
		return
	}
	if _, err := os.Stat(flatpakSeedDir); err != nil {
		return
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		bootstrapLog(dir, "flatpak seed: не вдалось створити %s: %v", dir, err)
		return
	}

	if needCore {
		if err := copyFile(filepath.Join(flatpakSeedDir, backendLibraryName()), filepath.Join(dir, backendLibraryName())); err != nil {
			bootstrapLog(dir, "flatpak seed: %s: %v", backendLibraryName(), err)
			return
		}
		if err := copyFile(filepath.Join(flatpakSeedDir, updaterLibraryName()), filepath.Join(dir, updaterLibraryName())); err != nil {
			bootstrapLog(dir, "flatpak seed: %s: %v", updaterLibraryName(), err)
			return
		}
		if err := copyDirRecursive(filepath.Join(flatpakSeedDir, "frontend"), filepath.Join(dir, "frontend")); err != nil {
			bootstrapLog(dir, "flatpak seed: frontend/: %v", err)
			return
		}
	}

	if needUpdaterUI {
		if err := copyDirRecursive(filepath.Join(flatpakSeedDir, "updater-frontend"), filepath.Join(dir, "updater-frontend")); err != nil {
			bootstrapLog(dir, "flatpak seed: updater-frontend/: %v", err)
			return
		}
	}

	if needManifest {
		if err := copyFile(filepath.Join(flatpakSeedDir, "launcher-version.json"), filepath.Join(dir, "launcher-version.json")); err != nil {
			bootstrapLog(dir, "flatpak seed: launcher-version.json: %v", err)
			return
		}
	}

	bootstrapLog(dir, "flatpak seed: скопійовано з %s у %s (core=%v manifest=%v updater-ui=%v)", flatpakSeedDir, dir, needCore, needManifest, needUpdaterUI)
}

// fileExists — чи існує шлях (файл або тека).
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// dirHasFiles — чи тека існує і не порожня.
func dirHasFiles(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) > 0
}

// copyFile — просте побайтове копіювання одного файлу (з правами 0644).
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

// copyDirRecursive копіює всю теку (розпакований frontend/ з index.html та рештою статики) з src у dst.
func copyDirRecursive(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

// seedNewerThan — версія запеченого маніфесту новіша за маніфест у теці даних.
func seedNewerThan(seedManifest, dataManifest string) bool {
	seed := manifestVersion(seedManifest)
	if seed == "" {
		return false
	}
	data := manifestVersion(dataManifest)
	return data == "" || compareVersions(seed, data) > 0
}

func manifestVersion(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
}

// compareVersions — числове порівняння X.Y.Z[.W].
func compareVersions(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			q, _ = strconv.Atoi(y[i])
		}
		if p != q {
			if p > q {
				return 1
			}
			return -1
		}
	}
	return 0
}
