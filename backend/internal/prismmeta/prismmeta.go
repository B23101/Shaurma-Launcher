// Клієнт сервера метаданих: версії лоадерів та компонентів гри.
package prismmeta

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/versions"
)

// UID компонентів, які цей клієнт використовує.
const (
	UIDForge    = "net.minecraftforge"
	UIDNeoForge = "net.neoforged"

	baseURL = "https://meta.prismlauncher.org/v1/"
)

// Require — один запис requires у індексі (uid + equals).
type Require struct {
	UID    string `json:"uid"`
	Equals string `json:"equals"`
}

// IndexEntry — одна версія в index.json.
type IndexEntry struct {
	Version     string    `json:"version"`
	Recommended bool      `json:"recommended"`
	ReleaseTime string    `json:"releaseTime"`
	Requires    []Require `json:"requires"`
}

type index struct {
	FormatVersion int          `json:"formatVersion"`
	Name          string       `json:"name"`
	UID           string       `json:"uid"`
	Versions      []IndexEntry `json:"versions"`
}

// Client — клієнт сервера метаданих з кешем індексів.
type Client struct {
	httpClient *http.Client
	base       string

	mu    sync.Mutex
	cache map[string]cachedIndex
}

type cachedIndex struct {
	entries []IndexEntry
	at      time.Time
}

const cacheTTL = 30 * time.Minute

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		base:       baseURL,
		cache:      map[string]cachedIndex{},
	}
}

// Index повертає список версій компонента (uid).
func (c *Client) Index(uid string) ([]IndexEntry, error) {
	c.mu.Lock()
	if e, ok := c.cache[uid]; ok && time.Since(e.at) < cacheTTL {
		entries := make([]IndexEntry, len(e.entries))
		copy(entries, e.entries)
		c.mu.Unlock()
		return entries, nil
	}
	c.mu.Unlock()

	req, err := http.NewRequest(http.MethodGet, c.base+uid+"/index.json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+prismmeta)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("meta.prismlauncher.org/%s: HTTP %d", uid, resp.StatusCode)
	}
	var idx index
	if err := json.NewDecoder(resp.Body).Decode(&idx); err != nil {
		return nil, fmt.Errorf("парсинг індексу %s: %w", uid, err)
	}

	SortByReleaseTimeDesc(idx.Versions)

	c.mu.Lock()
	c.cache[uid] = cachedIndex{entries: idx.Versions, at: time.Now()}
	c.mu.Unlock()

	out := make([]IndexEntry, len(idx.Versions))
	copy(out, idx.Versions)
	return out, nil
}

// FilterByMinecraft повертає версії, сумісні з вказаною версією Minecraft.
func FilterByMinecraft(entries []IndexEntry, mcVersion string) []IndexEntry {
	var out []IndexEntry
	for _, e := range entries {
		for _, r := range e.Requires {
			if r.UID == "net.minecraft" && r.Equals == mcVersion {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// RecommendedVersion — позначена рекомендованою версія, а без позначки перша у списку.
func RecommendedVersion(entries []IndexEntry) string {
	if len(entries) == 0 {
		return ""
	}
	rec := ""
	for _, e := range entries {
		if e.Recommended {
			rec = e.Version
		}
	}
	if rec == "" {
		rec = entries[0].Version
	}
	return rec
}

// SortByReleaseTimeDesc сортує за спаданням часу випуску (найновіші перші).
func SortByReleaseTimeDesc(entries []IndexEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		ti := parseTime(entries[i].ReleaseTime)
		tj := parseTime(entries[j].ReleaseTime)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return versions.Compare(entries[i].Version, entries[j].Version) > 0
	})
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// IsStableVersion — чи версія стабільна (не пре-реліз).
func IsStableVersion(v string) bool {
	lv := strings.ToLower(v)
	for _, m := range []string{"-beta", "-alpha", "-rc", "-pre", "-snapshot", "-experiment", " pre-release"} {
		if strings.Contains(lv, m) {
			return false
		}
	}
	return true
}
