//go:build windows

package minecraft

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const gpuPrefsKey = `Software\Microsoft\DirectX\UserGpuPreferences`

// setDedicatedGPU позначає javaPath (повний шлях до .exe) як «висока продуктивність».
func setDedicatedGPU(javaPath string) error {
	if javaPath == "" || javaPath == "java" {
		return nil
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, gpuPrefsKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("gpu pref key: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(javaPath, "GpuPreference=2;"); err != nil {
		return fmt.Errorf("gpu pref value: %w", err)
	}
	return nil
}
