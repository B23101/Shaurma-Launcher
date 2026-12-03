package minecraft

import (
	"fmt"
	"strings"
)

// LaunchProfile представляє зібраний профіль для запуску гри.
type LaunchProfile struct {
	MinecraftVersion string

	MinecraftVersionType string

	MinecraftAssets *AssetIndexInfo

	MinecraftArguments string

	MainClass string

	AppletClass string

	Libraries []*Library

	NativeLibraries []*Library

	MavenFiles []*Library

	MainJar *Library

	Traits map[string]bool

	Tweakers []string

	AddnJvmArguments []string

	Agents []JavaAgent

	CompatibleJavaMajors []int

	JarMods []*Library
}

// NewLaunchProfile створює порожній профіль.
func NewLaunchProfile() *LaunchProfile {
	return &LaunchProfile{
		Libraries:            make([]*Library, 0),
		NativeLibraries:      make([]*Library, 0),
		MavenFiles:           make([]*Library, 0),
		Traits:               make(map[string]bool),
		Tweakers:             make([]string, 0),
		AddnJvmArguments:     make([]string, 0),
		Agents:               make([]JavaAgent, 0),
		CompatibleJavaMajors: make([]int, 0),
		JarMods:              make([]*Library, 0),
	}
}

// ApplyVersionFile застосовує VersionFile до профілю.
func (lp *LaunchProfile) ApplyVersionFile(vf *VersionFile, ctx *RuntimeContext) {
	if vf.IsMinecraftComponent() && vf.ID != "" {
		lp.MinecraftVersion = vf.ID
		lp.MinecraftVersionType = vf.Type
	}

	if vf.Assets != "" {
		lp.MinecraftAssets = vf.AssetIndex
	}

	if vf.MainJar != nil {
		lp.MainJar = vf.MainJar
	}

	if vf.MainClass != "" {
		lp.MainClass = vf.MainClass
	}

	if vf.AppletClass != "" {
		lp.AppletClass = vf.AppletClass
	}

	if vf.MinecraftArguments != "" {
		lp.MinecraftArguments = vf.MinecraftArguments
	}

	for _, arg := range vf.AddnJvmArguments {
		lp.AddnJvmArguments = append(lp.AddnJvmArguments, arg)
	}

	for _, tweaker := range vf.Tweakers {
		lp.ApplyTweaker(tweaker)
	}

	for _, trait := range vf.Traits {
		lp.Traits[trait] = true
	}

	for _, lib := range vf.Libraries {
		if lib.IsActive(ctx) {
			lp.ApplyLibrary(lib, ctx)
		}
	}

	for _, lib := range vf.NativeLibraries {
		if lib.IsActive(ctx) {
			lp.ApplyNativeLibrary(lib, ctx)
		}
	}

	for _, lib := range vf.MavenFiles {
		if lib.IsActive(ctx) {
			lp.ApplyMavenFile(lib, ctx)
		}
	}

	for _, agent := range vf.Agents {
		lp.Agents = append(lp.Agents, agent)
	}

	for _, jarMod := range vf.JarMods {
		lp.JarMods = append(lp.JarMods, jarMod)
	}

	for _, major := range vf.GetCompatibleJavaMajors() {
		lp.ApplyCompatibleJavaMajor(major)
	}
}

// ApplyTweaker додає tweaker з дедуплікацією.
func (lp *LaunchProfile) ApplyTweaker(tweaker string) {
	for _, t := range lp.Tweakers {
		if t == tweaker {
			return
		}
	}
	lp.Tweakers = append(lp.Tweakers, tweaker)
}

// ApplyLibrary додає звичайну бібліотеку з дедуплікацією.
func (lp *LaunchProfile) ApplyLibrary(lib *Library, ctx *RuntimeContext) {
	libCopy := lib.LimitedCopy()

	existing := lp.findLibraryByName(lib.RawName())

	if existing == nil {
		lp.Libraries = append(lp.Libraries, libCopy)
	} else {
		if lib.CompareVersion(existing) {
			*existing = *libCopy
		}
	}
}

// ApplyNativeLibrary додає нативну бібліотеку (аналогічно ApplyLibrary).
func (lp *LaunchProfile) ApplyNativeLibrary(lib *Library, ctx *RuntimeContext) {
	libCopy := lib.LimitedCopy()

	existing := lp.findNativeLibraryByName(lib.RawName())

	if existing == nil {
		lp.NativeLibraries = append(lp.NativeLibraries, libCopy)
	} else {
		if lib.CompareVersion(existing) {
			*existing = *libCopy
		}
	}
}

// ApplyMavenFile додає Maven файл.
func (lp *LaunchProfile) ApplyMavenFile(lib *Library, ctx *RuntimeContext) {
	libCopy := lib.LimitedCopy()
	lp.MavenFiles = append(lp.MavenFiles, libCopy)
}

// ApplyCompatibleJavaMajor додає сумісну Java версію (з дедуплікацією).
func (lp *LaunchProfile) ApplyCompatibleJavaMajor(major int) {
	for _, m := range lp.CompatibleJavaMajors {
		if m == major {
			return
		}
	}
	lp.CompatibleJavaMajors = append(lp.CompatibleJavaMajors, major)
}

// findLibraryByName шукає бібліотеку за базовою назвою (group:artifact).
func (lp *LaunchProfile) findLibraryByName(rawName string) *Library {
	for _, lib := range lp.Libraries {
		if lib.RawName() == rawName {
			return lib
		}
	}
	return nil
}

// findNativeLibraryByName шукає нативну бібліотеку за базовою назвою.
func (lp *LaunchProfile) findNativeLibraryByName(rawName string) *Library {
	for _, lib := range lp.NativeLibraries {
		if lib.RawName() == rawName {
			return lib
		}
	}
	return nil
}

// GetLibraryFiles повертає списки файлів для classpath.
func (lp *LaunchProfile) GetLibraryFiles(
	ctx *RuntimeContext,
	basePath string,
) (jars, nativeJars []string) {
	for _, lib := range lp.Libraries {
		jar, native, native32, native64 := lib.GetApplicableFiles(ctx, basePath)
		jars = append(jars, jar...)
		nativeJars = append(nativeJars, native...)

		if ctx.JavaArchitecture == "32" {
			nativeJars = append(nativeJars, native32...)
		} else {
			nativeJars = append(nativeJars, native64...)
		}
	}

	if lp.MainJar != nil {
		mainJarPath := lp.MainJar.ActualPath(ctx, basePath)
		jars = append(jars, mainJarPath)
	}

	for _, lib := range lp.NativeLibraries {
		_, native, native32, native64 := lib.GetApplicableFiles(ctx, basePath)
		nativeJars = append(nativeJars, native...)

		if ctx.JavaArchitecture == "32" {
			nativeJars = append(nativeJars, native32...)
		} else {
			nativeJars = append(nativeJars, native64...)
		}
	}

	return jars, nativeJars
}

// GetMinecraftArguments повертає аргументи запуску.
func (lp *LaunchProfile) GetMinecraftArguments() string {
	return lp.MinecraftArguments
}

// GetTweakers повертає список tweakers.
func (lp *LaunchProfile) GetTweakers() []string {
	return lp.Tweakers
}

// GetTraits повертає список traits як слайс.
func (lp *LaunchProfile) GetTraits() []string {
	traits := make([]string, 0, len(lp.Traits))
	for trait := range lp.Traits {
		traits = append(traits, trait)
	}
	return traits
}

// HasTrait перевіряє наявність trait.
func (lp *LaunchProfile) HasTrait(trait string) bool {
	return lp.Traits[trait]
}

// GetAddnJvmArguments повертає додаткові JVM аргументи.
func (lp *LaunchProfile) GetAddnJvmArguments() []string {
	return lp.AddnJvmArguments
}

// String повертає текстове представлення для діагностики.
func (lp *LaunchProfile) String() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("LaunchProfile{\n"))
	sb.WriteString(fmt.Sprintf("  MC Version: %s (%s)\n", lp.MinecraftVersion, lp.MinecraftVersionType))
	sb.WriteString(fmt.Sprintf("  MainClass: %s\n", lp.MainClass))
	sb.WriteString(fmt.Sprintf("  Libraries: %d\n", len(lp.Libraries)))
	sb.WriteString(fmt.Sprintf("  Natives: %d\n", len(lp.NativeLibraries)))
	sb.WriteString(fmt.Sprintf("  Tweakers: %d\n", len(lp.Tweakers)))
	sb.WriteString(fmt.Sprintf("  Traits: %v\n", lp.GetTraits()))
	sb.WriteString("}")
	return sb.String()
}
