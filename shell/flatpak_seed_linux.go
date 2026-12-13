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
	// Shell у /app і набір у теці даних мають бути з однієї збірки. Commit пакета змінюється при
	// кожному оновленні й відкаті (flatpak update/install --reinstall/update --commit), тож розкладаємо
	// набір заново щоразу, коли він інший, а не лише коли версія в маніфесті вища.
	commit := flatpakAppCommit()
	if commit != "" && commit != readTrimmed(filepath.Join(dir, flatpakSeedCommitFile)) {
		needCore, needManifest, needUpdaterUI = true, true, true
	}
	if seedNewerThan(filepath.Join(flatpakSeedDir, "launcher-version.json"), filepath.Join(dir, "launcher-version.json")) {
		needCore, needManifest, needUpdaterUI = true, true, true
	}
	cleanupFlatpakLeftovers(dir)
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

	if commit != "" {
		_ = writeFileAtomic(filepath.Join(dir, flatpakSeedCommitFile), []byte(commit+"\n"))
	}
	bootstrapLog(dir, "flatpak seed: скопійовано з %s у %s (core=%v manifest=%v updater-ui=%v commit=%.12s)", flatpakSeedDir, dir, needCore, needManifest, needUpdaterUI, commit)
}

// flatpakSeedCommitFile — commit пакета, з якого розкладено поточний набір у теці даних.
const flatpakSeedCommitFile = ".flatpak-seed-commit"

// flatpakAppCommit — app-commit запущеного пакета з /.flatpak-info (його пише flatpak, не застосунок).
func flatpakAppCommit() string {
	raw, err := os.ReadFile("/.flatpak-info")
	if err != nil {
		return ""
	}
	inInstance := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inInstance = line == "[Instance]"
			continue
		}
		if v, ok := strings.CutPrefix(line, "app-commit="); ok && inInstance && len(v) == 64 {
			return v
		}
	}
	return ""
}

func readTrimmed(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// cleanupFlatpakLeftovers прибирає те, що лишили старі версії оновлювача: пакет .flatpak, скачаний
// у теку даних замість встановлення, і тимчасові теки обірваних оновлень.
func cleanupFlatpakLeftovers(dir string) {
	_ = os.Remove(filepath.Join(dir, "ShaurmaLauncher.flatpak"))
	if matches, _ := filepath.Glob(filepath.Join(dir, ".update-tmp-*")); len(matches) > 0 {
		for _, m := range matches {
			_ = os.RemoveAll(m)
		}
	}
}

func writeFileAtomic(dst string, data []byte) error {
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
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

// copyFile копіює файл через тимчасовий і rename: обрив посередині (вимкнули ПК, закінчилось місце)
// не лишає напівзаписаний backend.so, з яким лаунчер не стартує.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".seed-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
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
