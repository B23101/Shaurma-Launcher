package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
)

// legacyCustomPack — запис custom-packs.json старого лаунчера (Java-формат CustomPackMetadata).
type legacyCustomPack struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	MCVersion     string   `json:"mc_version"`
	LoaderType    string   `json:"loader_type"`
	LoaderVersion string   `json:"loader_version"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
	Tags          []string `json:"tags"`
	MinRAM        string   `json:"min_ram"`
	MaxRAM        string   `json:"max_ram"`
	JavaVersion   int      `json:"java_version"`
	ImportedFrom  string   `json:"imported_from"`
	DirName       string   `json:"dir_name"`
	CustomDir     string   `json:"custom_dir"`
}

// legacyCustomPacksFile знаходить custom-packs.json старого лаунчера.
func legacyCustomPacksFile(cfgDir string) string {
	var paths []string
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		paths = append(paths, filepath.Join(appdata, ".shaurm", "custom-packs.json"))
	}
	if cfgDir != "" {
		paths = append(paths, filepath.Join(cfgDir, "custom-packs.json"))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// importLegacyCustomPacks переносить кастомні збірки зі старого лаунчера у новий.
func (a *App) importLegacyCustomPacks() (int, error) {
	if a.customPacks == nil || a.buildsReg == nil {
		return 0, nil
	}
	path := legacyCustomPacksFile(a.cfg.Dir())
	if path == "" {
		return 0, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, nil
	}
	var legacy []legacyCustomPack
	if err := json.Unmarshal(data, &legacy); err != nil {
		return 0, nil
	}
	imported := 0
	instDir := a.cfg.InstancesDir()
	for _, lp := range legacy {
		id := strings.TrimSpace(lp.ID)
		if id == "" {
			continue
		}
		if _, exists := a.customPacks.Get(id); exists {
			continue
		}

		pack := custompack.Pack{
			ID:            id,
			Name:          firstNonEmpty(strings.TrimSpace(lp.Name), id),
			Description:   strings.TrimSpace(lp.Description),
			MCVersion:     strings.TrimSpace(lp.MCVersion),
			Loader:        strings.ToLower(strings.TrimSpace(lp.LoaderType)),
			LoaderVersion: strings.TrimSpace(lp.LoaderVersion),
			CreatedAt:     parseLegacyTime(lp.CreatedAt),
			UpdatedAt:     parseLegacyTime(lp.UpdatedAt),
		}
		if pack.Loader == "" {
			pack.Loader = "vanilla"
		}
		if lp.MinRAM != "" || lp.MaxRAM != "" {
			if min, ok := parseLegacyRAM(lp.MinRAM, 0); ok && min > 0 {
				pack.UseCustomRAM = true
				pack.MinRAMMB = min
			}
			if max, ok := parseLegacyRAM(lp.MaxRAM, 0); ok && max > 0 {
				pack.UseCustomRAM = true
				pack.MaxRAMMB = max
			}
			if pack.MinRAMMB <= 0 {
				pack.MinRAMMB = pack.MaxRAMMB / 2
			}
			if pack.MaxRAMMB <= 0 {
				pack.MaxRAMMB = pack.MinRAMMB * 2
			}
		}
		if lp.ImportedFrom != "" && !strings.EqualFold(lp.ImportedFrom, "manual") {
			pack.Source = "import"
			pack.ImportFile = lp.ImportedFrom
		} else {
			pack.Source = "manual"
		}

		packDir := filepath.Join(instDir, id)
		if lp.CustomDir != "" {
			cd := lp.CustomDir
			if !filepath.IsAbs(cd) {
				cd = filepath.Join(a.cfg.Dir(), cd)
			}
			packDir = cd
		} else if lp.DirName != "" {
			packDir = filepath.Join(instDir, lp.DirName)
		}
		if st, err := os.Stat(packDir); err == nil && st.IsDir() {
			if p := findLegacyAsset(packDir, "pack-icon"); p != "" {
				pack.IconPath = filepath.Base(p)
			}
			if p := findLegacyAsset(packDir, "pack-background"); p != "" {
				pack.BackgroundPath = filepath.Base(p)
			}
		}

		if err := a.customPacks.Save(pack); err != nil {
			continue
		}
		a.buildsReg.SetInstalled(id, builds.KindCustom, "")
		imported++
	}
	legacyMarkMigrated(path)
	return imported, nil
}

// legacyMarkMigrated перейменовує старий custom-packs.json у custom-packs.json.migrated.
func legacyMarkMigrated(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasSuffix(path, ".migrated") {
		return true
	}
	return os.Rename(path, path+".migrated") == nil
}

// parseLegacyTime розбирає ISO-час старого лаунчера (java.time.Instant).
func parseLegacyTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Now()
}

// parseLegacyRAM перетворює рядок RAM старого лаунчера ("4G", "512M", "1536MB", "4096") у мегабайти.
func parseLegacyRAM(s string, def int) (int, bool) {
	up := strings.ToUpper(strings.TrimSpace(s))
	if up == "" {
		return def, false
	}
	mult := 1
	switch {
	case strings.HasSuffix(up, "GB"):
		mult = 1024
		up = strings.TrimSuffix(up, "GB")
	case strings.HasSuffix(up, "G"):
		mult = 1024
		up = strings.TrimSuffix(up, "G")
	case strings.HasSuffix(up, "MB"):
		up = strings.TrimSuffix(up, "MB")
	case strings.HasSuffix(up, "M"):
		up = strings.TrimSuffix(up, "M")
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(up), 64)
	if err != nil || f <= 0 {
		return def, false
	}
	return int(f * float64(mult)), true
}

// findLegacyAsset шукає файл асета збірки старого лаунчера.
func findLegacyAsset(packDir, prefix string) string {
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp"} {
		p := filepath.Join(packDir, prefix+ext)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
