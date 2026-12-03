package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// appVersion — версія лаунчера.
const appVersion = "2.0.0"

// readLauncherVersion читає version з launcher-version.json у installDir.
func readLauncherVersion(installDir string) string {
	if installDir == "" {
		return appVersion
	}
	data, err := os.ReadFile(filepath.Join(installDir, "launcher-version.json"))
	if err != nil {
		return appVersion
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &m) != nil || m.Version == "" {
		return appVersion
	}
	return m.Version
}
