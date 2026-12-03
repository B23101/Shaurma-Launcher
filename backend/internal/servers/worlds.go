// worlds.go — управління світами сервера: бекапи, відновлення, експорт/імпорт, регенерація.
package servers

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/safedel"
	shsync "shaurma-launcher-backend/internal/sync"
	"sort"
	"strings"
	"time"
)

// WorldInfo — інформація про світ.
type WorldInfo struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	SizeMB   float64   `json:"sizeMB"`
	Modified time.Time `json:"modified"`
	Active   bool      `json:"active"`
}

// BackupInfo — інформація про бекап.
type BackupInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	SizeMB    float64   `json:"sizeMB"`
	Created   time.Time `json:"created"`
	World     string    `json:"world"`
	Files     int       `json:"files,omitempty"`
	Auto      bool      `json:"auto,omitempty"`
	CreatedBy string    `json:"createdBy,omitempty"`
}

// BackupProgress — стан створення бекапу для UI (прогрес-бар).
type BackupProgress struct {
	World   string `json:"world"`
	Stage   string `json:"stage"`
	Files   int    `json:"files"`
	Done    int    `json:"done"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
	Error   string `json:"error,omitempty"`
	Auto    bool   `json:"auto,omitempty"`
}

// ListWorlds повертає список світів сервера.
func ListWorlds(serverDir string) []WorldInfo {
	var worlds []WorldInfo

	levelName := "world"
	data, err := os.ReadFile(filepath.Join(serverDir, "server.properties"))
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "level-name=") {
				levelName = strings.TrimPrefix(line, "level-name=")
				break
			}
		}
	}

	activeName := readLevelName(serverDir)

	entries, err := os.ReadDir(serverDir)
	if err != nil {
		return worlds
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		dirPath := filepath.Join(serverDir, name)
		if isWorldDir(dirPath) {
			size := dirSizeMB(dirPath)
			modTime := dirModTime(dirPath)
			worlds = append(worlds, WorldInfo{
				Name:     name,
				Path:     dirPath,
				SizeMB:   size,
				Modified: modTime,
				Active:   name == activeName,
			})
		}
	}

	sort.Slice(worlds, func(i, j int) bool {
		if worlds[i].Name == levelName {
			return true
		}
		if worlds[j].Name == levelName {
			return false
		}
		return worlds[i].Name < worlds[j].Name
	})

	return worlds
}

// backupsDirFor — єдина точка правди для теки бекапів: <serverDir>/.shaurma/backups.
func backupsDirFor(serverDir, backupsDir string) string {
	if strings.TrimSpace(backupsDir) != "" {
		return backupsDir
	}
	return filepath.Join(serverDir, ".shaurma", "backups")
}

// CreateBackup створює бекап світу у zip (без звітування про прогрес).
func CreateBackup(serverDir, worldName, backupsDir string) (string, error) {
	return CreateBackupWithProgress(serverDir, worldName, backupsDir, false, nil)
}

// CreateBackupWithProgress створює бекап світу у zip і, якщо передано onProgress, звітує про кожен крок.
func CreateBackupWithProgress(serverDir, worldName, backupsDir string, auto bool, onProgress func(BackupProgress)) (string, error) {
	report := func(p BackupProgress) {
		p.Auto = auto
		if onProgress != nil {
			onProgress(p)
		}
	}

	worldName = filepath.Base(strings.TrimSpace(worldName))
	if worldName == "" || worldName == "." || worldName == ".." {
		return "", fmt.Errorf("не вказано світ для бекапу")
	}
	worldDir, pathErr := shsync.SafeJoin(serverDir, worldName)
	if pathErr != nil {
		return "", pathErr
	}
	if _, err := os.Stat(worldDir); os.IsNotExist(err) {
		return "", fmt.Errorf("світ %s не знайдено", worldName)
	}

	backupsDir = backupsDirFor(serverDir, backupsDir)
	if err := os.MkdirAll(backupsDir, 0755); err != nil {
		return "", err
	}

	entries := collectZipEntries(worldDir)
	report(BackupProgress{
		World: worldName, Stage: "packing", Files: len(entries), Done: 0,
		Percent: 0, Message: fmt.Sprintf("Пакування %d файлів…", len(entries)),
	})

	timestamp := time.Now().Format("20060102-150405")
	backupName := fmt.Sprintf("%s-%s.zip", worldName, timestamp)
	backupPath := filepath.Join(backupsDir, backupName)
	for i := 1; ; i++ {
		if _, err := os.Stat(backupPath); os.IsNotExist(err) {
			break
		}
		backupName = fmt.Sprintf("%s-%s-%d.zip", worldName, timestamp, i)
		backupPath = filepath.Join(backupsDir, backupName)
	}

	var lastPct = -1
	if err := zipEntries(worldDir, backupPath, entries, func(done, total int) {
		pct := -1
		if total > 0 {
			pct = done * 100 / total
		}
		if pct == lastPct {
			return
		}
		lastPct = pct
		report(BackupProgress{
			World: worldName, Stage: "packing", Files: total, Done: done,
			Percent: pct, Message: fmt.Sprintf("Пакування… %d/%d", done, total),
		})
	}); err != nil {
		_ = os.Remove(backupPath)
		report(BackupProgress{World: worldName, Stage: "error", Files: len(entries), Percent: -1, Error: err.Error()})
		return "", err
	}

	backupID := strings.TrimSuffix(backupName, ".zip")
	writeBackupMeta(backupsDir, backupID, len(entries), auto)

	report(BackupProgress{
		World: worldName, Stage: "done", Files: len(entries), Done: len(entries),
		Percent: 100, Message: "Бекап створено", Path: backupPath,
	})
	return backupPath, nil
}

// ListBackups повертає список бекапів для світу.
func ListBackups(serverDir, worldName, backupsDir string) []BackupInfo {
	backupsDir = backupsDirFor(serverDir, backupsDir)

	var backups []BackupInfo
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		return backups
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		name := e.Name()
		if worldName != "" {
			id := strings.TrimSuffix(name, ".zip")
			if reBackupDateSuffix.MatchString(id) {
				if worldFromBackupID(id, "") != worldName {
					continue
				}
			} else if !strings.HasPrefix(name, worldName+"-") {
				continue
			}
		}

		info, _ := e.Info()
		sizeMB := float64(0)
		var created time.Time
		if info != nil {
			sizeMB = float64(info.Size()) / (1024 * 1024)
			created = info.ModTime()
		}

		id := strings.TrimSuffix(name, ".zip")
		bi := BackupInfo{
			ID:      id,
			Name:    name,
			SizeMB:  sizeMB,
			Created: created,
			World:   worldFromBackupID(id, worldName),
		}
		if meta, err := readBackupMeta(backupsDir, id); err == nil {
			bi.Files = meta.Files
			bi.Auto = meta.Auto
		}
		backups = append(backups, bi)
	}

	sort.Slice(backups, func(i, j int) bool {
		return backups[i].Created.After(backups[j].Created)
	})

	return backups
}

// backupMeta — супутній файл <id>.meta.json поруч із zip.
type backupMeta struct {
	Files int  `json:"files"`
	Auto  bool `json:"auto"`
}

func backupMetaPath(backupsDir, backupID string) string {
	return filepath.Join(backupsDir, backupID+".meta.json")
}

func readBackupMeta(backupsDir, backupID string) (backupMeta, error) {
	var m backupMeta
	data, err := os.ReadFile(backupMetaPath(backupsDir, backupID))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return backupMeta{}, err
	}
	return m, nil
}

// writeBackupMeta — best-effort.
func writeBackupMeta(backupsDir, backupID string, files int, auto bool) {
	data, err := json.Marshal(backupMeta{Files: files, Auto: auto})
	if err != nil {
		return
	}
	_ = os.WriteFile(backupMetaPath(backupsDir, backupID), data, 0644)
}

// reBackupDateSuffix — хвіст імені бекапу.
var reBackupDateSuffix = regexp.MustCompile(`-(\d{8})-(\d{6})(?:-\d+)?$`)

// worldFromBackupID витягує ім'я світу з ідентифікатора бекапу.
func worldFromBackupID(id, fallback string) string {
	loc := reBackupDateSuffix.FindStringIndex(id)
	if loc == nil || loc[0] == 0 {
		return fallback
	}
	head := id[:loc[0]]
	head = strings.TrimSuffix(head, "-pre-restore")
	head = strings.TrimSuffix(head, "-imported")
	if head != "" {
		return head
	}
	return fallback
}

// DeleteBackup видаляє бекап (zip + метафайл, якщо є).
func DeleteBackup(backupsDir, backupID string) error {
	if backupID == "" || backupID == "." || backupID == ".." || strings.ContainsAny(backupID, "/\\:") {
		return fmt.Errorf("invalid backup ID")
	}
	zipPath := filepath.Join(backupsDir, backupID+".zip")
	err := os.Remove(zipPath)
	_ = os.Remove(backupMetaPath(backupsDir, backupID))
	return err
}

// DeleteBackupForServer — видалення бекапу конкретного сервера.
func DeleteBackupForServer(serverDir, backupID string) error {
	backupID = filepath.Base(strings.TrimSpace(backupID))
	if backupID == "" || backupID == "." {
		return fmt.Errorf("не вказано бекап")
	}
	backupsDir := backupsDirFor(serverDir, "")
	zipPath := filepath.Join(backupsDir, backupID+".zip")
	if _, err := os.Stat(zipPath); err != nil {
		return fmt.Errorf("бекап %s не знайдено", backupID)
	}
	return DeleteBackup(backupsDir, backupID)
}

// RestoreBackup відновлює світ з бекапу.
func RestoreBackup(serverDir, worldName, backupsDir, backupID string) error {
	backupID = filepath.Base(strings.TrimSpace(backupID))
	if backupID == "" || backupID == "." {
		return fmt.Errorf("не вказано бекап для відновлення")
	}
	backupsDir = backupsDirFor(serverDir, backupsDir)
	zipPath := filepath.Join(backupsDir, backupID+".zip")
	if _, err := os.Stat(zipPath); err != nil {
		return fmt.Errorf("бекап %s не знайдено", backupID)
	}

	worldName = filepath.Base(strings.TrimSpace(worldName))
	if worldName == "" || worldName == "." || worldName == ".." {
		return fmt.Errorf("не вказано світ для відновлення")
	}
	worldDir, pathErr := shsync.SafeJoin(serverDir, worldName)
	if pathErr != nil {
		return pathErr
	}

	staged, err := os.MkdirTemp(serverDir, ".shaurma-restore-")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = safedel.RemoveAll(staged)
		}
	}()
	if err := unzipTo(zipPath, staged); err != nil {
		return fmt.Errorf("розпакування: %w", err)
	}
	entries, err := os.ReadDir(staged)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != worldName || !entries[0].IsDir() {
		return fmt.Errorf("бекап має містити лише світ %s", worldName)
	}

	if _, err := os.Stat(worldDir); err == nil {
		backupName := fmt.Sprintf("%s-pre-restore-%s.zip", worldName, time.Now().Format("20060102-150405"))
		preBackup := filepath.Join(backupsDir, backupName)
		if err := zipDir(worldDir, preBackup); err != nil {
			return fmt.Errorf("бекап перед відновленням: %w", err)
		}
		writeBackupMeta(backupsDir, strings.TrimSuffix(backupName, ".zip"), 0, false)
	}

	old := filepath.Join(staged, ".previous-world")
	if worldName == ".previous-world" {
		old = filepath.Join(staged, ".previous-world-backup")
	}
	hadOld := false
	if _, err := os.Lstat(worldDir); err == nil {
		if err := os.Rename(worldDir, old); err != nil {
			return err
		}
		hadOld = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(filepath.Join(staged, worldName), worldDir); err != nil {
		if hadOld {
			if rollbackErr := os.Rename(old, worldDir); rollbackErr != nil {
				cleanup = false
				return fmt.Errorf("відновлення: %v; оригінал збережено в %s: %w", err, old, rollbackErr)
			}
		}
		return err
	}

	return nil
}

// ExportBackup копіює бекап у вказану директорію.
func ExportBackup(backupsDir, backupID, destPath string) error {
	if backupID == "" || backupID == "." || backupID == ".." || strings.ContainsAny(backupID, "/\\:") {
		return fmt.Errorf("invalid backup ID")
	}
	src := filepath.Join(backupsDir, backupID+".zip")
	return copyFile(src, filepath.Join(destPath, backupID+".zip"))
}

// ImportBackup імпортує zip-бекап.
func ImportBackup(backupsDir, zipPath, worldName string) (string, error) {
	if strings.TrimSpace(backupsDir) == "" {
		return "", fmt.Errorf("не вказано теку бекапів")
	}
	if err := os.MkdirAll(backupsDir, 0755); err != nil {
		return "", err
	}
	destName := fmt.Sprintf("%s-imported-%s.zip", worldName, time.Now().Format("20060102-150405"))
	dest := filepath.Join(backupsDir, destName)
	if err := copyFile(zipPath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func isWorldDir(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "level.dat")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "region")); err == nil {
		return true
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "DIM") {
			return true
		}
	}
	return false
}

func dirSizeMB(path string) float64 {
	var size int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return float64(size) / (1024 * 1024)
}

func dirModTime(path string) time.Time {
	var latest time.Time
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	return latest
}

// zipEntry — один файл для пакування (шлях на диску + шлях у архіві).
type zipEntry struct {
	path string
	rel  string
}

// collectZipEntries збирає всі файли світу одним проходом.
func collectZipEntries(srcDir string) []zipEntry {
	var out []zipEntry
	base := filepath.Dir(srcDir)
	_ = filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(base, path)
		if relErr != nil {
			return nil
		}
		out = append(out, zipEntry{path: path, rel: filepath.ToSlash(rel)})
		return nil
	})
	return out
}

// zipEntries пише передані файли в zip, повідомляючи про прогрес після кожного файлу.
func zipEntries(srcDir, destZip string, entries []zipEntry, onFile func(done, total int)) error {
	f, err := os.Create(destZip)
	if err != nil {
		return err
	}
	defer f.Close()

	w := zip.NewWriter(f)
	total := len(entries)
	for i, e := range entries {
		fw, err := w.Create(e.rel)
		if err != nil {
			_ = w.Close()
			return err
		}
		src, err := os.Open(e.path)
		if err != nil {
			if onFile != nil {
				onFile(i+1, total)
			}
			continue
		}
		_, copyErr := io.Copy(fw, src)
		src.Close()
		if copyErr != nil {
			_ = w.Close()
			return copyErr
		}
		if onFile != nil {
			onFile(i+1, total)
		}
	}
	return w.Close()
}

func zipDir(srcDir, destZip string) error {
	f, err := os.Create(destZip)
	if err != nil {
		return err
	}
	defer f.Close()

	w := zip.NewWriter(f)
	defer w.Close()

	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(filepath.Dir(srcDir), path)
		rel = filepath.ToSlash(rel)
		fw, err := w.Create(rel)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(fw, src)
		return err
	})
}

func unzipTo(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		rel := strings.TrimSuffix(f.Name, "/")
		if _, err := shsync.SafeJoin(destDir, rel); err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("backup symlink: %s", f.Name)
		}
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range r.File {
		rel := filepath.FromSlash(strings.ReplaceAll(f.Name, "\\", "/"))
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(rel, 0755); err != nil {
				return err
			}
			continue
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0755); err != nil {
			return err
		}
		out, err := root.OpenFile(rel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}

	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
