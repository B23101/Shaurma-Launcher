package main

import (
	"fmt"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/custompack"
)

// launchBuild — уніфікований опис збірки для запуску гри.
type launchBuild struct {
	ID               string
	Name             string
	MCVersion        string
	Loader           string
	LoaderVersion    string
	IsShaurma        bool
	UseCustomRAM     bool
	MinRAMMB         int
	MaxRAMMB         int
	UseSeparateJava  bool
	JavaPath         string
	LaunchArgs       []string
	RecommendedRAMMB int
}

// launchMaxRAM resolves the same heap limit for launch and its RAM checks.
func launchMaxRAM(build *launchBuild, globalMB, overrideMB int) int {
	if build != nil && build.UseCustomRAM && build.MaxRAMMB > 0 {
		globalMB = build.MaxRAMMB
	}
	ramMB := intOverride(globalMB, overrideMB)
	if ramMB < 1024 {
		return 2048
	}
	return ramMB
}

// resolveLaunchBuild знаходить збірку за ID і повертає уніфікований опис.
func (a *App) resolveLaunchBuild(id string) (*launchBuild, error) {
	info, ok := a.findPack(id)
	if !ok {
		return nil, fmt.Errorf("збірку не знайдено: %s", id)
	}
	if info.Shaurma != nil {
		return packEntryToBuild(info.Shaurma), nil
	}
	cp := info.Custom
	return &launchBuild{
		ID:              cp.ID,
		Name:            cp.Name,
		MCVersion:       cp.MCVersion,
		Loader:          string(cp.Loader),
		LoaderVersion:   cp.LoaderVersion,
		IsShaurma:       false,
		UseCustomRAM:    cp.UseCustomRAM,
		MinRAMMB:        cp.MinRAMMB,
		MaxRAMMB:        cp.MaxRAMMB,
		UseSeparateJava: cp.UseSeparateJava,
		JavaPath:        cp.JavaPath,
	}, nil
}

func packEntryToBuild(e *api.PackIndexEntry) *launchBuild {
	return &launchBuild{
		ID:               e.ID,
		Name:             e.Name,
		MCVersion:        e.MCVersion,
		Loader:           e.LoaderType,
		LoaderVersion:    e.LoaderVersion,
		IsShaurma:        true,
		LaunchArgs:       e.LaunchArgs,
		RecommendedRAMMB: e.RecommendedRAMMB,
	}
}

// packMeta повертає (name, mcVersion, loader) збірки незалежно від типу.
func (a *App) packMeta(id string) (name, mcVersion, loader string) {
	info, _ := a.findPack(id)
	return info.Name, info.MCVersion, info.Loader
}

// packIconMeta повертає (iconURL, icon, color) збірки незалежно від типу.
func (a *App) packIconMeta(id string) (iconURL, icon, color string) {
	info, _ := a.findPack(id)
	return info.IconURL, info.Icon, info.Color
}

// packDeepMeta — розширена версія packMeta: додатково повертає версію лоадера (LoaderVersion).
func (a *App) packDeepMeta(id string) (name, mcVersion, loader, loaderVersion string) {
	info, _ := a.findPack(id)
	return info.Name, info.MCVersion, info.Loader, info.LoaderVersion
}

// customPackOrNil повертає custompack.Pack, якщо ID належить кастомній збірці, інакше нульовий вказівник.
func (a *App) customPackOrNil(id string) *custompack.Pack {
	cp, ok := a.customPacks.Get(id)
	if !ok {
		return nil
	}
	return &cp
}
