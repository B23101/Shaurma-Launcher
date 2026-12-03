package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/safedel"
	"strings"
)

// GetCustomPackMCVersions повертає список версій Minecraft для селектора версії гри.
func (a *App) GetCustomPackMCVersions() ([]custompack.MCVersionEntry, error) {
	return a.versionsProv.GetMCVersions()
}

// GetCustomPackLoaderVersions повертає версії конкретного лоадера.
func (a *App) GetCustomPackLoaderVersions(loader, mcVersion string) ([]custompack.LoaderVersionEntry, error) {
	return a.versionsProv.GetLoaderVersions(custompack.Loader(loader), mcVersion)
}

// GetCustomPackLoaderAvailability повертає лоадери.
func (a *App) GetCustomPackLoaderAvailability(mcVersion string) []string {
	loaders := a.versionsProv.GetAvailableLoaders(mcVersion)
	out := make([]string, 0, len(loaders))
	for _, l := range loaders {
		out = append(out, string(l))
	}
	return out
}

func (a *App) GetCustomPackDefaultMCVersion() (string, error) {
	return a.versionsProv.LatestReleaseMCVersion()
}

// HasCurseForgeAPIKey — чи вшито CurseForge API-ключ у цю збірку лаунчера.
func (a *App) HasCurseForgeAPIKey() bool {
	return custompack.NewCurseForgeClient().HasAPIKey()
}

// BrowseImageFile відкриває діалог вибору іконки/фону збірки.
func (a *App) BrowseImageFile() (string, error) {
	return bridgeDialogOpenFile("Виберіть зображення", false, map[string][]string{
		"Зображення (*.png;*.jpg;*.jpeg;*.webp;*.gif)": {"png", "jpg", "jpeg", "webp", "gif"},
	}), nil
}

type CustomPackFormParams struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	IconSrcPath       string `json:"iconSrcPath"`
	BackgroundSrcPath string `json:"backgroundSrcPath"`
	BackgroundRemove  bool   `json:"backgroundRemove"`
	Icon              string `json:"icon"`
	IconChanged       bool   `json:"iconChanged"`
	Color             string `json:"color"`
	MCVersion         string `json:"mcVersion"`
	Loader            string `json:"loader"`
	LoaderVersion     string `json:"loaderVersion"`
	UseCustomRAM      bool   `json:"useCustomRam"`
	MinRAMMB          int    `json:"minRamMb"`
	MaxRAMMB          int    `json:"maxRamMb"`
	UseSeparateJava   bool   `json:"useSeparateJava"`
	JavaPath          string `json:"javaPath"`
	JavaProvider      string `json:"javaProvider"`
	Location          string `json:"location"`
}

func (p CustomPackFormParams) toCreateParams() custompack.CreateParams {
	return custompack.CreateParams{
		Name:              p.Name,
		Description:       p.Description,
		IconSrcPath:       p.IconSrcPath,
		BackgroundSrcPath: p.BackgroundSrcPath,
		BackgroundRemove:  p.BackgroundRemove,
		Icon:              p.Icon,
		IconChanged:       p.IconChanged,
		Color:             p.Color,
		MCVersion:         p.MCVersion,
		Loader:            custompack.Loader(p.Loader),
		LoaderVersion:     p.LoaderVersion,
		UseCustomRAM:      p.UseCustomRAM,
		MinRAMMB:          p.MinRAMMB,
		MaxRAMMB:          p.MaxRAMMB,
		UseSeparateJava:   p.UseSeparateJava,
		JavaPath:          p.JavaPath,
		Location:          p.Location,
	}
}

// CreateCustomPack створює нову кастомну збірку (вкладка "Вручну").
func (a *App) CreateCustomPack(p CustomPackFormParams) (custompack.Pack, error) {
	if err := a.validateLoaderBeforeCreate(p); err != nil {
		return custompack.Pack{}, err
	}
	pack, err := custompack.Create(a.customPacks, a.cfg.InstancesDir(), p.toCreateParams())
	if err != nil {
		return custompack.Pack{}, err
	}
	if p.JavaProvider != "" && java.ValidProvider(p.JavaProvider) {
		cfg := a.cfg.GetInstanceConfig(pack.ID)
		cfg.JavaProviderOverride = p.JavaProvider
		_ = a.cfg.SaveInstanceConfig(cfg)
	}
	if pack.UseCustomRAM && pack.MaxRAMMB > 0 {
		cfg := a.cfg.GetInstanceConfig(pack.ID)
		cfg.MaxRAMOverride = pack.MaxRAMMB
		cfg.MinRAMOverride = pack.MinRAMMB
		if err := a.cfg.SaveInstanceConfig(cfg); err != nil {
			_ = err
		}
	}
	a.buildsReg.SetInstalled(pack.ID, builds.KindCustom, "")
	a.applyDefaultServers(pack.ID, pack.MCVersion)
	a.emit("builds:changed", pack.ID)
	if a.cfg.GetSettings().AutoDownloadAfterCreate {
		a.prepareCustomPackAfterCreate(pack)
	}
	return pack, nil
}

func (a *App) prepareCustomPackAfterCreate(p custompack.Pack) {
	a.prepareCustomPackComponents(p, nil)
}

// prepareCustomPackComponents — спільне тіло фонового встановлення компонентів кастомної збірки.
func (a *App) prepareCustomPackComponents(p custompack.Pack, onSuccess func()) {
	go func() {
		defer crashguard.Recover("prepareCustomPackComponents")
		defer func() {
			if r := recover(); r != nil {
				log.Printf("prepareCustomPack: panic: %v", r)
				a.emit("installer:done", p.ID)
			}
		}()
		id := p.ID
		progress := func(msg string, pct int) {
			a.emit("installer:progress", map[string]any{"packId": id, "message": msg, "percent": pct})
		}
		fail := func(err error) {
			if isLaunchCancelled(err) {
				a.emit("installer:done", id)
				return
			}
			a.emit("download:error", map[string]any{"packId": id, "message": err.Error()})
			a.emit("installer:done", id)
		}

		progress("Підготовка компонентів...", 0)

		recommended := java.RecommendedMajor(p.MCVersion)
		javaDir := a.cfg.JavaDir()
		if p.UseSeparateJava && p.JavaPath != "" {
			javaDir = p.JavaPath
		}
		javInst := a.javaInst
		if javaDir != "" && javaDir != a.cfg.JavaDir() {
			javInst = java.NewInstaller(javaDir)
			javInst.ShareCancelFlagWith(a.javaInst)
		}
		prevJava := javInst.ProgressHandler()
		javInst.SetProgressHandler(func(jp java.Progress) {
			progress(fmt.Sprintf("Завантаження Java %d... %d%%", recommended, jp.Percent), jp.Percent/5)
		})
		javaExe, err := javInst.EnsureMajorWithComponent(recommended, "")
		javInst.SetProgressHandler(prevJava)
		if err != nil {
			fail(fmt.Errorf("Java %d: %w", recommended, err))
			return
		}
		a.inst.SetProcessorJava(javaExe)

		prevInst := a.inst.InstallProgressHandler()
		a.inst.SetInstallProgressHandler(func(ip minecraft.InstallProgress) {
			progress(ip.Message, 20+ip.Percent*40/100)
		})
		launchVersion, err := a.inst.EnsureLoader(p.Loader, p.MCVersion, p.LoaderVersion)
		if err != nil {
			a.inst.SetInstallProgressHandler(prevInst)
			fail(err)
			return
		}
		if _, err := a.inst.EnsureVersion(launchVersion); err != nil {
			a.inst.SetInstallProgressHandler(prevInst)
			fail(err)
			return
		}
		a.inst.SetInstallProgressHandler(prevInst)

		progress("Компоненти готові", 100)
		if onSuccess != nil {
			onSuccess()
		}
		a.emit("installer:done", id)
	}()
}

// validateLoaderBeforeCreate перевіряє, що обрана версія лоадера реально існує для обраної версії Minecraft.
func (a *App) validateLoaderBeforeCreate(p CustomPackFormParams) error {
	loader := custompack.Loader(strings.TrimSpace(p.Loader))
	if loader == "" || loader == custompack.LoaderVanilla {
		return nil
	}
	ver := strings.TrimSpace(p.LoaderVersion)
	if ver == "" {
		return nil
	}
	list, err := a.versionsProv.GetLoaderVersions(loader, p.MCVersion)
	if err != nil {
		return nil
	}
	for _, v := range list {
		if v.Version == ver {
			return nil
		}
	}
	return fmt.Errorf("версія лоадера %s %s не існує для Minecraft %s — обери версію зі списку у формі",
		loader, ver, p.MCVersion)
}

// UpdateCustomPack редагує вже створену кастому збірку.
func (a *App) UpdateCustomPack(id string, p CustomPackFormParams) (custompack.Pack, error) {
	old, _ := a.customPacks.Get(id)
	if _, isAuto := a.isAutoPackID(id); isAuto {
		p.MCVersion = old.MCVersion
		p.Loader = old.Loader
		p.LoaderVersion = old.LoaderVersion
	}
	if err := a.errPackRunning(id); err != nil {
		isDestructive := (p.MCVersion != old.MCVersion && p.MCVersion != "") ||
			(p.Loader != old.Loader && p.Loader != "")
		if isDestructive {
			return custompack.Pack{}, err
		}
	}
	pack, err := custompack.Update(a.customPacks, a.cfg.InstancesDir(), id, p.toCreateParams())
	if err != nil {
		return custompack.Pack{}, err
	}
	if old.MCVersion != "" && old.MCVersion != pack.MCVersion {
		_ = safedel.RemoveAll(filepath.Join(a.cfg.Dir(), "minecraft", "versions", old.MCVersion))
	}
	if pack.UseCustomRAM && pack.MaxRAMMB > 0 {
		cfg := a.cfg.GetInstanceConfig(pack.ID)
		cfg.MaxRAMOverride = pack.MaxRAMMB
		cfg.MinRAMOverride = pack.MinRAMMB
		a.cfg.SaveInstanceConfig(cfg)
	} else {
		cfg := a.cfg.GetInstanceConfig(pack.ID)
		cfg.MaxRAMOverride = 0
		cfg.MinRAMOverride = 0
		a.cfg.SaveInstanceConfig(cfg)
	}

	_ = a.updateDesktopShortcut(pack.ID)

	icfg := a.cfg.GetInstanceConfig(pack.ID)
	icfg.ID = pack.ID
	icfg.Name = pack.Name
	icfg.MCVersion = pack.MCVersion
	icfg.Loader = pack.Loader
	icfg.LoaderVersion = pack.LoaderVersion
	icfg.Color = pack.Color
	icfg.IconPath = pack.IconPath
	icfg.BackgroundPath = pack.BackgroundPath
	icfg.Source = pack.Source
	icfg.Description = pack.Description
	_ = a.cfg.SaveInstanceConfig(icfg)

	a.emit("builds:changed", pack.ID)
	return pack, nil
}

// GetCustomPack повертає повний опис кастомної збірки.
func (a *App) GetCustomPack(id string) (custompack.Pack, error) {
	p, ok := a.customPacks.Get(id)
	if !ok {
		return custompack.Pack{}, fmt.Errorf("кастомну збірку не знайдено: %s", id)
	}
	if len(p.BlockedMods) > 0 {
		modsDir := filepath.Join(a.gameDir(id), "mods")
		present := map[string]bool{}
		for i := range p.BlockedMods {
			if p.BlockedMods[i].Downloaded {
				continue
			}
			if _, err := os.Stat(filepath.Join(modsDir, p.BlockedMods[i].FileName)); err == nil {
				present[p.BlockedMods[i].FileName] = true
			}
		}
		if len(present) > 0 {
			if np, found, err := a.customPacks.Update(id, func(cp *custompack.Pack) error {
				for i := range cp.BlockedMods {
					if present[cp.BlockedMods[i].FileName] {
						cp.BlockedMods[i].Downloaded = true
					}
				}
				return nil
			}); found && err == nil {
				p = np
			}
		}
	}
	return p, nil
}

// pickPackFolder відкриває діалог вибору теки для нової збірки.
func (a *App) pickPackFolder() (string, error) {
	return bridgeDialogOpenFile("Оберіть теку для збірки (порожню або нову)", true, nil), nil
}
