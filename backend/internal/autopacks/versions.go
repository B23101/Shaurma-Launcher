package autopacks

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	manifestURL = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"
	manifestTTL = 4 * time.Hour
)

var manifestCache struct {
	mu       sync.Mutex
	at       time.Time
	release  string
	snapshot string
}

type versionManifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"versions"`
}

// LatestVersions повертає найновіші реліз і снапшот Minecraft (кеш на кілька годин).
func LatestVersions() (release, snapshot string, err error) {
	manifestCache.mu.Lock()
	defer manifestCache.mu.Unlock()
	if time.Since(manifestCache.at) < manifestTTL && manifestCache.release != "" {
		return manifestCache.release, manifestCache.snapshot, nil
	}
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "shaurma-team/shaurma-launcher/2.0 (autopacks)")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Mojang manifest: HTTP %d", resp.StatusCode)
	}
	var m versionManifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return "", "", err
	}
	release, snapshot = m.Latest.Release, m.Latest.Snapshot
	for _, v := range m.Versions {
		switch {
		case v.Type == "release" && release == "":
			release = v.ID
		case v.Type == "snapshot" && snapshot == "":
			snapshot = v.ID
		}
	}
	if release == "" {
		return "", "", fmt.Errorf("у Mojang-маніфесті немає жодного релізу")
	}
	manifestCache.release, manifestCache.snapshot, manifestCache.at = release, snapshot, time.Now()
	return release, snapshot, nil
}

// TargetFor повертає версію для автозбірки виду k або "", якщо такої немає.
func TargetFor(k Kind, release, snapshot string) string {
	if k == Snapshot {
		return snapshot
	}
	return release
}
