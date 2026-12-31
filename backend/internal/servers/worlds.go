// worlds.go — управління світами сервера: бекапи, відновлення, експорт/імпорт, регенерація.
package servers

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldparts"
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
	// Parts — сусідні теки того ж світу (Незер і Край на Paper).
	Parts []string `json:"parts,omitempty"`
}

// BackupInfo — інформація про бекап.
type BackupInfo = worldbackup.Info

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

// ListWorlds повертає список світів сервера з розмірами.
func ListWorlds(serverDir string) []WorldInfo {
	worlds := FindWorlds(serverDir)
	for i := range worlds {
		worlds[i].Measure()
	}
	return worlds
}

// FindWorlds — ті самі світи без розмірів: прохід усіх файлів великого світу триває довго.
func FindWorlds(serverDir string) []WorldInfo {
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
		if isWorldDir(dirPath) && worldparts.Owner(serverDir, name) == "" {
			worlds = append(worlds, WorldInfo{
				Name:   name,
				Path:   dirPath,
				Active: name == activeName,
				Parts:  worldparts.Companions(serverDir, name),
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
	kind := worldbackup.KindManual
	if auto {
		kind = worldbackup.KindAuto
	}
	worldName = strings.TrimSpace(worldName)
	info, err := worldbackup.Create(serverDir, worldName, backupsDirFor(serverDir, backupsDir), kind, "",
		progressReporter(worldName, auto, onProgress))
	if err != nil {
		if onProgress != nil {
			onProgress(BackupProgress{World: worldName, Stage: "error", Percent: -1, Error: err.Error(), Auto: auto})
		}
		return "", err
	}
	if onProgress != nil {
		onProgress(BackupProgress{World: worldName, Stage: "done", Files: info.Files, Done: info.Files,
			Percent: 100, Message: "Бекап створено", Path: info.Path, Auto: auto})
	}
	return info.Path, nil
}

// progressReporter перетворює лічильник файлів на події UI (не частіше зміни відсотка).
func progressReporter(world string, auto bool, onProgress func(BackupProgress)) func(int, int) {
	if onProgress == nil {
		return nil
	}
	last := -1
	return func(done, total int) {
		pct := 0
		if total > 0 {
			pct = done * 100 / total
		}
		if pct == last && done != 0 {
			return
		}
		last = pct
		onProgress(BackupProgress{World: world, Stage: "packing", Files: total, Done: done, Percent: pct,
			Message: fmt.Sprintf("Пакування… %d/%d", done, total), Auto: auto})
	}
}

// ListBackups повертає список бекапів для світу.
func ListBackups(serverDir, worldName, backupsDir string) []BackupInfo {
	return worldbackup.List(worldName, backupsDirFor(serverDir, backupsDir))
}

// DeleteBackup видаляє бекап (zip + метафайл, якщо є).
func DeleteBackup(backupsDir, backupID string) error {
	if backupID == "" || backupID == "." || backupID == ".." || strings.ContainsAny(backupID, "/\\:") {
		return fmt.Errorf("invalid backup ID")
	}
	zipPath := filepath.Join(backupsDir, backupID+".zip")
	err := os.Remove(zipPath)
	_ = os.Remove(filepath.Join(backupsDir, backupID+".meta.json"))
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
	_, err := worldbackup.Restore(serverDir, strings.TrimSpace(worldName), zipPath, backupsDir, "")
	return err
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
	size, _ := MeasureDirs(path)
	return float64(size) / (1024 * 1024)
}

func unzipTo(zipPath, destDir string) error { return worldbackup.Unzip(zipPath, destDir) }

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

// worldFromBackupID витягує ім'я світу з ідентифікатора бекапу.
func worldFromBackupID(id, fallback string) string {
	return worldbackup.WorldOf(id, fallback)
}
