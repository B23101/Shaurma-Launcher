package minecraft

import (
	"runtime"
	"strings"
)

// RuntimeContext — контекст виконання для визначення активності бібліотек, правил та нативних класифікаторів.
type RuntimeContext struct {
	JavaArchitecture string

	JavaRealArchitecture string

	System string
}

// NewRuntimeContext створює RuntimeContext для поточної системи.
func NewRuntimeContext() *RuntimeContext {
	ctx := &RuntimeContext{
		JavaArchitecture:     detectJavaArchitecture(),
		JavaRealArchitecture: runtime.GOARCH,
		System:               detectSystem(),
	}
	return ctx
}

// detectSystem повертає назву OS у форматі Mojang (windows/linux/osx).
func detectSystem() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	case "linux":
		return "linux"
	default:
		return "linux"
	}
}

// detectJavaArchitecture визначає розрядність (32/64).
func detectJavaArchitecture() string {
	switch runtime.GOARCH {
	case "386", "arm":
		return "32"
	case "amd64", "arm64":
		return "64"
	default:
		return "64"
	}
}

// MappedJavaRealArchitecture повертає mapped архітектуру для класифікаторів.
func (ctx *RuntimeContext) MappedJavaRealArchitecture() string {
	arch := ctx.JavaRealArchitecture

	switch arch {
	case "amd64":
		return "x86_64"
	case "386", "i386", "i686":
		return "x86"
	case "aarch64":
		return "arm64"
	default:
		return arch
	}
}

// GetClassifier повертає класифікатор платформи у форматі "os-arch".
func (ctx *RuntimeContext) GetClassifier() string {
	return ctx.System + "-" + ctx.MappedJavaRealArchitecture()
}

// IsLegacyArch перевіряє чи це "legacy" архітектура (без явного classifier).
func (ctx *RuntimeContext) IsLegacyArch() bool {
	return true
}

// ClassifierMatches перевіряє чи target класифікатор відповідає поточній платформі.
func (ctx *RuntimeContext) ClassifierMatches(target string) bool {
	if target == ctx.GetClassifier() {
		return true
	}

	if ctx.IsLegacyArch() && target == ctx.System {
		return true
	}

	return false
}

// SystemMatches перевіряє чи назва OS співпадає.
func (ctx *RuntimeContext) SystemMatches(osName string) bool {
	return strings.EqualFold(ctx.System, osName)
}
