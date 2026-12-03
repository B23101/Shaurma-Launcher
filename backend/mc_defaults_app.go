package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/mcoptions"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
)

// packDirForPack повертає теку збірки (без .minecraft).
func (a *App) packDirForPack(packID string) string {
	return a.packDir(packID, "")
}

// GetMinecraftDefaults повертає збережені дефолтні налаштування гри.
func (a *App) GetMinecraftDefaults() model.MinecraftDefaults {
	return a.cfg.GetMinecraftDefaults()
}

// SaveMinecraftDefaults зберігає дефолтні налаштування гри.
func (a *App) SaveMinecraftDefaults(d model.MinecraftDefaults) error {
	return a.cfg.SaveMinecraftDefaults(d)
}

// ResetMinecraftDefaults скидає значення до заводських.
func (a *App) ResetMinecraftDefaults() error {
	d := model.DefaultMinecraftDefaults()
	d.Enabled = a.cfg.GetMinecraftDefaults().Enabled
	return a.cfg.SaveMinecraftDefaults(d)
}

// ImportMinecraftDefaultsFromPack імпортує «видимі» опції options.txt вказаної збірки у дефолтні налаштування лаунчера.
func (a *App) ImportMinecraftDefaultsFromPack(packID string) (model.MinecraftDefaults, error) {
	cur := a.cfg.GetMinecraftDefaults()
	d, err := mcoptions.ImportFromPack(a.packDirForPack(packID))
	if err != nil {
		return model.MinecraftDefaults{}, err
	}
	d.Enabled = cur.Enabled
	return d, nil
}

// GetPackOptions повертає знімок options.txt збірки.
func (a *App) GetPackOptions(packID string) (model.PackOptionsView, error) {
	packDir := a.packDirForPack(packID)
	view := model.PackOptionsView{
		Options: map[string]string{},
		Path:    mcoptions.OptionsFilePath(packDir),
	}
	if _, err := os.Stat(view.Path); os.IsNotExist(err) {
		return view, nil
	} else if err != nil {
		return model.PackOptionsView{}, err
	}
	opts, err := mcoptions.GetVisibleOptions(packDir)
	if err != nil {
		return model.PackOptionsView{}, err
	}
	view.Exists = true
	view.Options = opts
	return view, nil
}

// SavePackOptions перезаписує «видимі» опції options.txt збірки з розділу «Гра».
func (a *App) SavePackOptions(packID string, options map[string]string) error {
	if options == nil {
		options = map[string]string{}
	}
	return mcoptions.SetVisibleOptions(a.packDirForPack(packID), options)
}

// CopyPackOptionsFromPack копіює «видимі» опції options.txt з іншої збірки в цю.
func (a *App) CopyPackOptionsFromPack(srcPackID, dstPackID string) error {
	return mcoptions.CopyVisible(a.packDirForPack(srcPackID), a.packDirForPack(dstPackID))
}

// GetKeyBindLabels повертає справжні.
func (a *App) GetKeyBindLabels(packID string, modBindKeys []string) map[string]mods.KeyBindLabel {
	packDir := a.packDirForPack(packID)
	lang := "en_us"
	if opts, err := mcoptions.ParseFile(mcoptions.OptionsFilePath(packDir)); err == nil {
		if v := strings.TrimSpace(opts["lang"]); v != "" {
			lang = v
		}
	}
	return a.modMgr.KeyBindLabels(a.instanceModsDir(packID), modBindKeys, lang)
}

// ApplyMinecraftDefaultsToPack застосовує дефолти до options.txt конкретної збірки прямо зараз.
func (a *App) ApplyMinecraftDefaultsToPack(packID string) error {
	d := a.cfg.GetMinecraftDefaults()
	if !d.Enabled {
		return fmt.Errorf("налаштування «За замовчуванням» вимкнено в налаштуваннях лаунчера")
	}
	return mcoptions.ApplyNow(a.packDirForPack(packID), d)
}

// applyMinecraftDefaultsNow тихо застосовує дефолти після скачування збірки Shaurma чи імпорту mrpack/zip.
func (a *App) applyMinecraftDefaultsNow(packID string) {
	d := a.cfg.GetMinecraftDefaults()
	if !d.Enabled {
		return
	}
	if ic := a.cfg.GetInstanceConfig(packID); ic.MinecraftDefaultsApplied {
		log.Printf("mcdefaults: %s вже мала дефолти застосовані раніше (MinecraftDefaultsApplied=true) — пропускаю", packID)
		return
	}
	packDir := a.packDirForPack(packID)
	optionsFile := mcoptions.OptionsFilePath(packDir)
	if _, err := os.Stat(optionsFile); err == nil {
		log.Printf("mcdefaults: %s вже має options.txt — дефолти не застосовую (файл гравця/збірки)", packID)
		a.markMinecraftDefaultsApplied(packID)
		return
	}
	if err := os.MkdirAll(filepath.Join(packDir, ".minecraft"), 0755); err != nil {
		log.Printf("mcdefaults: створення теки %s: %v", packDir, err)
		return
	}
	if err := mcoptions.ApplyNow(packDir, d); err != nil {
		log.Printf("mcdefaults: застосування дефолтів до %s: %v", packID, err)
		return
	}
	a.markMinecraftDefaultsApplied(packID)
}

// markMinecraftDefaultsApplied записує в instance.json збірки прапорець MinecraftDefaultsApplied=true.
func (a *App) markMinecraftDefaultsApplied(packID string) {
	ic := a.cfg.GetInstanceConfig(packID)
	ic.ID = packID
	ic.MinecraftDefaultsApplied = true
	if err := a.cfg.SaveInstanceConfig(ic); err != nil {
		log.Printf("mcdefaults: не вдалося зберегти MinecraftDefaultsApplied для %s: %v", packID, err)
	}
}

// applyMinecraftDefaultsBeforeLaunch застосовує дефолти перед першим запуском гри цієї збірки.
func (a *App) applyMinecraftDefaultsBeforeLaunch(packID string) {
	d := a.cfg.GetMinecraftDefaults()
	if !d.Enabled {
		return
	}
	if ic := a.cfg.GetInstanceConfig(packID); ic.MinecraftDefaultsApplied {
		return
	}
	packDir := a.packDirForPack(packID)
	if _, err := os.Stat(mcoptions.OptionsFilePath(packDir)); err == nil {
		log.Printf("mcdefaults: %s вже має options.txt перед запуском — дефолти не застосовую (файл гравця/збірки)", packID)
		a.markMinecraftDefaultsApplied(packID)
		return
	}
	mcoptions.ApplyBeforeLaunch(packDir, d)
	a.markMinecraftDefaultsApplied(packID)
}
