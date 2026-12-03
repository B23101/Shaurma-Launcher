package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// uiFlags — підмножина налаштувань, які shell читає на старті.
type uiFlags struct {
	HardwareAcceleration *bool `json:"hardwareAcceleration"`
	LowMemoryMode        *bool `json:"lowMemoryMode"`
}

// readUIFlags читає прапорці UI.
func readUIFlags() uiFlags {
	var f uiFlags
	path := uiFlagsPath()
	if path == "" {
		return f
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return f
	}
	_ = json.Unmarshal(data, &f)
	return f
}

// lowMemoryModeEnabled — чи ввімкнено «економний режим».
func lowMemoryModeEnabled() bool {
	f := readUIFlags()
	return f.LowMemoryMode != nil && *f.LowMemoryMode
}

// launcherWebviewGpuPolicy — апаратне прискорення webview-вікна.
func launcherWebviewGpuPolicy() application.WebviewGpuPolicy {
	if safeModeRequested() || lowMemoryModeEnabled() || noWorkingGpu() || gpuSafeModeRequested() {
		return application.WebviewGpuPolicyNever
	}
	f := readUIFlags()
	if f.HardwareAcceleration != nil && !*f.HardwareAcceleration {
		return application.WebviewGpuPolicyNever
	}
	return application.WebviewGpuPolicyAlways
}

// launcherBrowserArgs повертає додаткові аргументи WebView2 для всіх вікон.
func launcherBrowserArgs() []string {
	return append(launcherMemoryBrowserArgs(), launcherGPUBrowserArgs()...)
}

// launcherMemoryBrowserArgs — прапорці, що зменшують пам'ять WebView2 без впливу на плавність (GPU лишається).
func launcherMemoryBrowserArgs() []string {
	return []string{
		"--disable-features=SpareRendererForSitePerProcess",
		`--js-flags=--max-semi-space-size=4`,
	}
}

func launcherGPUBrowserArgs() []string {
	if safeModeRequested() {
		return []string{"--disable-gpu"}
	}
	f := readUIFlags()
	if f.LowMemoryMode != nil && *f.LowMemoryMode {
		return []string{"--disable-gpu"}
	}
	if f.HardwareAcceleration == nil || *f.HardwareAcceleration {
		return nil
	}
	return []string{"--disable-gpu"}
}

// safeModeRequested — процес запущено наглядом у безпечному режимі.
func safeModeRequested() bool {
	return os.Getenv(supSafeEnv) != ""
}

// uiFlagsPath — шлях до ui.json у стабільній теці конфігурації.
func uiFlagsPath() string {
	return filepath.Join(exeDir(), "ui.json")
}
