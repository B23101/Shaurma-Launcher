package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/safedel"
)

// DuplicatePackIDCheck — результат перевірки ID перед дублюванням.
type DuplicatePackIDCheck struct {
	ID        string `json:"id"`
	Exists    bool   `json:"exists"`
	Suggested string `json:"suggested"`
}

// packIDExists — чи ID збірки вже зайнятий будь-якою збіркою (Shaurma з каталогу або локальною кастомною).
func (a *App) packIDExists(id string) bool {
	if id == "" {
		return true
	}
	if _, ok := a.customPacks.Get(id); ok {
		return true
	}
	if a.packs != nil {
		if index, err := a.packs.GetPackIndex(); err == nil {
			for _, e := range index {
				if e.ID == id {
					return true
				}
			}
		}
	}
	return false
}

// CheckDuplicatePackID перевіряє.
func (a *App) CheckDuplicatePackID(id string) DuplicatePackIDCheck {
	slug := custompack.SlugifyName(id)
	if slug == "" {
		slug = "pack"
	}
	suggested := slug
	for i := 2; a.packIDExists(suggested); i++ {
		suggested = fmt.Sprintf("%s-%d", slug, i)
	}
	return DuplicatePackIDCheck{
		ID:        slug,
		Exists:    a.packIDExists(slug),
		Suggested: suggested,
	}
}

// GetDuplicatePackTree повертає плоский список кандидатів для дерева вибору у модалці дублювання.
func (a *App) GetDuplicatePackTree(packID string) ([]export.ExportCandidate, error) {
	gameDir := a.packRootDir(packID)
	if gameDir == "" {
		return nil, fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if _, err := os.Stat(gameDir); err != nil {
		return nil, fmt.Errorf("теку збірки ще не створено — спершу завантажте збірку")
	}
	return export.ScanCandidates(gameDir)
}

// DuplicatePackRequest — параметри дублювання з фронтенду.
type DuplicatePackRequest struct {
	SourcePackID string `json:"sourcePackId"`
	NewID        string `json:"newId"`
	NewName      string `json:"newName"`
	Description  string `json:"description"`

	CopyIcon       bool   `json:"copyIcon"`
	IconSrcPath    string `json:"iconSrcPath"`
	Icon           string `json:"icon"`
	UseCustomColor bool   `json:"useCustomColor"`
	Color          string `json:"color"`

	CopySettings bool `json:"copySettings"`

	Included []string `json:"included"`
	Excluded []string `json:"excluded"`
}

// DuplicatePackResult — результат дублювання: новий запис збірки + кількість скопійованих файлів.
type DuplicatePackResult struct {
	Pack        custompack.Pack `json:"pack"`
	FilesCopied int             `json:"filesCopied"`
	TotalBytes  int64           `json:"totalBytes"`
}

// DuplicateProgress — одна подія прогресу дублювання (emit "duplicate:progress").
type DuplicateProgress struct {
	Stage    string `json:"stage"`
	Current  int    `json:"current"`
	Total    int    `json:"total"`
	FileName string `json:"fileName,omitempty"`
}

// DuplicatePack створює копію збірки.
func (a *App) DuplicatePack(req DuplicatePackRequest) (DuplicatePackResult, error) {
	if req.SourcePackID == "" {
		return DuplicatePackResult{}, fmt.Errorf("не вказано збірку-джерело")
	}
	src, err := a.resolveLaunchBuild(req.SourcePackID)
	if err != nil {
		return DuplicatePackResult{}, err
	}
	if src.IsShaurma {
		return DuplicatePackResult{}, fmt.Errorf("дублювання офіційних Shaurma-збірок заборонено")
	}
	if err := a.packSourceErr(req.SourcePackID); err != nil {
		return DuplicatePackResult{}, err
	}
	if _, err := a.assembleVariant(req.SourcePackID, nil); err != nil {
		return DuplicatePackResult{}, err
	}
	gameDir := a.packRootDir(req.SourcePackID)
	if gameDir == "" {
		return DuplicatePackResult{}, fmt.Errorf("теку збірки не знайдено: %s", req.SourcePackID)
	}
	if _, err := os.Stat(gameDir); err != nil {
		return DuplicatePackResult{}, fmt.Errorf("збірку ще не завантажено — дублювати можна лише встановлену збірку")
	}

	name := strings.TrimSpace(req.NewName)
	var newID string
	if name == "" {
		var suggestedName string
		newID, suggestedName = a.customPacks.UniqueIDAndName(src.Name)
		name = suggestedName
	} else {
		newID = custompack.SlugifyName(name)
		if newID == "" {
			newID = "pack"
		}
		if a.packIDExists(newID) {
			for i := 2; a.packIDExists(newID); i++ {
				newID = fmt.Sprintf("%s-%d", newID, i)
			}
		}
	}
	if strings.TrimSpace(req.NewID) != "" {
		want := custompack.SlugifyName(req.NewID)
		if want == "" {
			return DuplicatePackResult{}, fmt.Errorf("ID збірки не може бути порожнім")
		}
		if a.packIDExists(want) {
			return DuplicatePackResult{}, fmt.Errorf("ID %s вже зайнятий — обери інший", want)
		}
		newID = want
	}

	srcPack, isCustom := a.customPacks.Get(req.SourcePackID)
	icon := req.Icon
	color := req.Color
	if !req.UseCustomColor && color == "" {
		if isCustom {
			color = srcPack.Color
		}
	}
	if req.CopyIcon {
		if isCustom {
			if srcPack.IconPath != "" {
				req.IconSrcPath = srcPack.IconPath
			}
			if icon == "" {
				icon = srcPack.Icon
			}
			if color == "" {
				color = srcPack.Color
			}
		}
	}

	newPackDir := a.packDir(newID, "")
	if err := os.MkdirAll(filepath.Join(newPackDir, ".minecraft"), 0755); err != nil {
		return DuplicatePackResult{}, fmt.Errorf("не вдалося створити теку збірки: %w", err)
	}

	filesCopied, err := export.CopySelected(gameDir, filepath.Join(newPackDir, ".minecraft"),
		req.Included, req.Excluded,
		func(p export.Progress) {
			a.emit("duplicate:progress", DuplicateProgress{
				Stage:    "copy",
				Current:  p.Current,
				Total:    p.Total,
				FileName: p.FileName,
			})
		})
	if err != nil {
		_ = safedel.RemoveAll(newPackDir)
		return DuplicatePackResult{}, fmt.Errorf("копіювання файлів: %w", err)
	}

	var iconPath string
	if req.IconSrcPath != "" {
		if dst, err := copyDuplicateAssetInto(newPackDir, "icon", req.IconSrcPath); err == nil {
			iconPath = dst
		}
	}

	description := strings.TrimSpace(req.Description)
	if isCustom && description == "" {
		description = srcPack.Description
	}

	pack := custompack.Pack{
		ID:              newID,
		Name:            name,
		Description:     description,
		Icon:            icon,
		IconPath:        iconPath,
		Color:           color,
		MCVersion:       src.MCVersion,
		Loader:          src.Loader,
		LoaderVersion:   src.LoaderVersion,
		UseCustomRAM:    isCustom && srcPack.UseCustomRAM,
		MinRAMMB:        srcPack.MinRAMMB,
		MaxRAMMB:        srcPack.MaxRAMMB,
		UseSeparateJava: isCustom && srcPack.UseSeparateJava,
		JavaPath:        srcPack.JavaPath,
		Source:          "manual",
	}
	if err := a.customPacks.Save(pack); err != nil {
		_ = safedel.RemoveAll(newPackDir)
		return DuplicatePackResult{}, fmt.Errorf("не вдалося зберегти копію збірки: %w", err)
	}

	if req.CopySettings {
		cfg := a.cfg.GetInstanceConfig(req.SourcePackID)
		cfg.ID = newID
		// Копіюються налаштування, а не особа збірки: назва, вигляд і наіграний час лишаються власними.
		cfg.Name, cfg.Description, cfg.Color, cfg.Source = "", "", "", ""
		cfg.IconPath, cfg.BackgroundPath = "", ""
		cfg.MCVersion, cfg.Loader, cfg.LoaderVersion = "", "", ""
		cfg.PlaytimeSeconds, cfg.PlaytimeSessions = 0, nil
		if err := a.cfg.SaveInstanceConfig(cfg); err != nil {
			_ = err
		}
	} else if pack.UseCustomRAM && pack.MaxRAMMB > 0 {
		cfg := a.cfg.GetInstanceConfig(newID)
		cfg.MaxRAMOverride = pack.MaxRAMMB
		cfg.MinRAMOverride = pack.MinRAMMB
		_ = a.cfg.SaveInstanceConfig(cfg)
	}

	a.buildsReg.SetInstalled(newID, builds.KindCustom, "")
	a.emit("duplicate:progress", DuplicateProgress{Stage: "done", Total: filesCopied})
	a.emit("builds:changed", newID)
	return DuplicatePackResult{Pack: pack, FilesCopied: filesCopied}, nil
}

func copyDuplicateAssetInto(packDir, baseName, srcPath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" {
		ext = ".png"
	}
	dst := filepath.Join(packDir, baseName+ext)
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return "", err
	}
	return baseName + ext, nil
}

// GetDuplicateSettings повертає збережений JSON параметрів останнього дублювання для збірки-джерела packID.
func (a *App) GetDuplicateSettings(packID string) string {
	if packID == "" {
		return ""
	}
	st := a.cfg.Store()
	if st == nil {
		return ""
	}
	data, ok, err := st.LoadDuplicateSettings(packID)
	if err != nil || !ok {
		return ""
	}
	return data
}

// SaveDuplicateSettings зберігає JSON параметрів дублювання для збірки- джерела.
func (a *App) SaveDuplicateSettings(packID, data string) error {
	if packID == "" {
		return nil
	}
	st := a.cfg.Store()
	if st == nil {
		return nil
	}
	return st.SaveDuplicateSettings(packID, data)
}
