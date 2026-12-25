//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// applyLinuxWebViewCompatEnv виставляє змінні середовища для WebKitGTK/Mesa/EGL ДО створення першого GTK/WebKit-контексту.
func applyLinuxWebViewCompatEnv() {
	switch {
	case !hasWorkingGPU():
		compatSetIfUnset("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
		compatSetIfUnset("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
		compatSetIfUnset("LIBGL_ALWAYS_SOFTWARE", "1")
	case gpuSafeModeRequested():
		compatSetIfUnset("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
		compatSetIfUnset("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	case hasNvidiaProprietary():
		compatSetIfUnset("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}

	applyLowMemoryWebKitEnv()

	if len(compatEnvAppliedKeys) > 0 {
		keys := append(append([]string{}, compatEnvAppliedKeys...), compatEnvMarker)
		os.Setenv(compatEnvMarker, strings.Join(keys, ","))
	}
}

// compatEnvAppliedKeys — ключі, виставлені самим лаунчером (усіма блоками цього файлу).
var compatEnvAppliedKeys []string

// compatSetIfUnset виставляє змінну.
func compatSetIfUnset(key, value string) {
	if _, ok := os.LookupEnv(key); ok {
		return
	}
	os.Setenv(key, value)
	compatEnvAppliedKeys = append(compatEnvAppliedKeys, key)
}

// applyLowMemoryWebKitEnv — «економний режим» (Налаштування → Продуктивність) для WebKitGTK.
func applyLowMemoryWebKitEnv() {
	if gpuSafeModeRequested() {
		compatSetIfUnset("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
		compatSetIfUnset("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
		return
	}
	if !lowMemoryModeEnabled() {
		return
	}
	compatSetIfUnset("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
	compatSetIfUnset("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
}

// compatEnvMarker — ім'я змінної зі списком compat-змінних, виставлених самим лаунчером.
const compatEnvMarker = "SHAURMA_COMPAT_ENV"

// hasWorkingGPU — чи є в цьому оточенні реальний GPU, доступний для рендерингу.
var hasWorkingGPU = sync.OnceValue(detectWorkingGPU)

// detectWorkingGPU перевіряє змінні середовища, WSL і пристрої рендерингу.
func detectWorkingGPU() bool {
	if envFlagTrue("SHAURMA_FORCE_GPU") {
		return true
	}
	if envFlagTrue("SHAURMA_FORCE_SOFTWARE") {
		return false
	}
	if isWSL() {
		return false
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return false
	}
	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	if len(nodes) == 0 {
		nodes, _ = filepath.Glob("/dev/dri/card*")
	}
	for _, p := range nodes {
		f, err := os.OpenFile(p, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		f.Close()
		return true
	}
	return false
}

// isWSL — чи виконуємось усередині WSL (там GPU-шлях WebKitGTK ненадійний).
func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	v := strings.ToLower(string(data))
	return strings.Contains(v, "microsoft") || strings.Contains(v, "wsl")
}

// envFlagTrue — чи змінна середовища виставлена як «увімкнено» (1/true/yes/on, без урахування регістру).
func envFlagTrue(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// hasNvidiaProprietary — чи завантажений пропрієтарний драйвер NVIDIA.
func hasNvidiaProprietary() bool {
	for _, p := range []string{"/proc/driver/nvidia/version", "/sys/module/nvidia/version", "/dev/nvidiactl"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}
