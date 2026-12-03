// mods.go — менеджер модів Minecraft-сервера (mods/ папка).
package servers

import (
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
)

// modsManager — один спільний екземпляр на весь процес.
var modsManager = mods.NewManager()

// ServerModInfo лишається для сумісності зі старим форматом плагінів (plugins.go).
type ServerModInfo struct {
	Name          string  `json:"name"`
	Version       string  `json:"version"`
	FileName      string  `json:"fileName"`
	Enabled       bool    `json:"enabled"`
	SizeMB        float64 `json:"sizeMB"`
	Source        string  `json:"source"`
	SourceKind    string  `json:"sourceKind,omitempty"`
	SourcePath    string  `json:"sourcePath,omitempty"`
	SourceMissing bool    `json:"sourceMissing,omitempty"`
}

// ListServerMods повертає повний список модів з папки mods/ сервера.
func ListServerMods(serverDir string) []model.ModEntry {
	modsDir := filepath.Join(serverDir, "mods")
	entries, err := modsManager.ScanModsFull(modsDir)
	if err != nil {
		return []model.ModEntry{}
	}
	return entries
}

// ToggleServerMod вмикає/вимикає мод (перейменовує .jar ↔ .jar.disabled).
func ToggleServerMod(serverDir, fileName string) error {
	return toggleServerFile(filepath.Join(serverDir, "mods"), fileName)
}

// DeleteServerMod видаляє мод (разом із .disabled-двійником, якщо він є).
func DeleteServerMod(serverDir, fileName string) error {
	return deleteServerFile(filepath.Join(serverDir, "mods"), fileName)
}

// splitServerFileName розбирає ім'я на канонічну базу ("X.jar") і ознаку вимкненості.
func splitServerFileName(fileName string) (base string, disabled bool) {
	base = fileName
	for strings.HasSuffix(base, ".disabled") {
		base = strings.TrimSuffix(base, ".disabled")
		disabled = true
	}
	return base, disabled
}

// canonicalServerFile повертає ім'я, яке реально лежить у теці для цієї бази.
func canonicalServerFile(dir, base string) (name string, enabled bool, ok bool) {
	candidates := []struct {
		name    string
		enabled bool
	}{
		{base, true},
		{base + ".disabled", false},
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(dir, c.name)); err == nil {
			return c.name, c.enabled, true
		}
	}
	for _, tail := range []string{".disabled.disabled", ".disabled.disabled.disabled"} {
		if _, err := os.Stat(filepath.Join(dir, base+tail)); err == nil {
			return base + tail, false, true
		}
	}
	return "", false, false
}

// toggleServerFile перемикає стан файла в теці (увімкнено ↔ вимкнено).
func toggleServerFile(dir, fileName string) error {
	base, _ := splitServerFileName(fileName)
	cur, enabled, ok := canonicalServerFile(dir, base)
	if !ok {
		return os.ErrNotExist
	}
	target := base
	if enabled {
		target = base + ".disabled"
	}
	if target == cur {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, target)); err == nil {
		return os.Remove(filepath.Join(dir, cur))
	}
	return os.Rename(filepath.Join(dir, cur), filepath.Join(dir, target))
}

// deleteServerFile видаляє файл і всі його варіанти іменування.
func deleteServerFile(dir, fileName string) error {
	base, _ := splitServerFileName(fileName)
	candidates := []string{
		base,
		base + ".disabled",
		base + ".disabled.disabled",
		base + ".disabled.disabled.disabled",
	}
	removed := false
	var firstErr error
	for _, name := range candidates {
		err := os.Remove(filepath.Join(dir, name))
		switch {
		case err == nil:
			removed = true
		case os.IsNotExist(err):
		default:
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if firstErr != nil {
		return firstErr
	}
	if !removed {
		return os.ErrNotExist
	}
	return nil
}

// MigrateModsFromPack копіює моди зі збірки на сервер.
func MigrateModsFromPack(packModsDir, serverModsDir string, clientOnlyFilter bool) (migrated, skipped []string, err error) {
	if err := os.MkdirAll(serverModsDir, 0755); err != nil {
		return nil, nil, err
	}

	entries, err := os.ReadDir(packModsDir)
	if err != nil {
		return nil, nil, err
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
			continue
		}

		src := filepath.Join(packModsDir, e.Name())
		dst := filepath.Join(serverModsDir, e.Name())

		if _, err := os.Stat(dst); err == nil {
			skipped = append(skipped, e.Name())
			continue
		}

		if err := copyFile(src, dst); err != nil {
			skipped = append(skipped, e.Name())
			continue
		}
		migrated = append(migrated, e.Name())
	}

	return migrated, skipped, nil
}

// normalizeDisabledNames згортає дубльовані хвостові ".disabled" у канонічне одне.
func normalizeDisabledNames(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".disabled.disabled") {
			continue
		}
		base := name
		for strings.HasSuffix(base, ".disabled") {
			base = strings.TrimSuffix(base, ".disabled")
		}
		target := base + ".disabled"
		if _, err := os.Stat(filepath.Join(dir, target)); err == nil {
			continue
		}
		_ = os.Rename(filepath.Join(dir, name), filepath.Join(dir, target))
	}
}

// listJarFiles — легкий сканер без метаданих jar.
func listJarFiles(dir string) []ServerModInfo {
	var out []ServerModInfo

	normalizeDisabledNames(dir)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".jar") && !strings.HasSuffix(lower, ".jar.disabled") {
			continue
		}

		base, disabled := splitServerFileName(name)

		info, _ := e.Info()
		sizeMB := float64(0)
		if info != nil {
			sizeMB = float64(info.Size()) / (1024 * 1024)
		}

		out = append(out, ServerModInfo{
			Name:     strings.TrimSuffix(base, ".jar"),
			FileName: name,
			Enabled:  !disabled,
			SizeMB:   sizeMB,
		})
	}

	return out
}
