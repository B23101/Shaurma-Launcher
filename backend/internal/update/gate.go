package update

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"shaurma-launcher-backend/internal/creds"
	"strconv"
	"strings"
	"time"
)

const cdnBaseURL = "https://shaurma-proxy.shaurmaofficial2210.workers.dev"

// token — токен CDN для поточної редакції лаунчера, вшивається на етапі збірки через -ldflags.
var token string

type Checker struct {
	client        *http.Client
	currentVer    string
	updateURL     string
	updateBetaURL string
	baseURL       string
	token         string
	channel       string
}

type UpdateInfo struct {
	Available    bool   `json:"available"`
	Version      string `json:"version"`
	DownloadURL  string `json:"downloadUrl"`
	ChangelogURL string `json:"changelogUrl"`
	IsCritical   bool   `json:"isCritical"`
}

// remoteManifest — той самий контракт.
type remoteManifest struct {
	Version      string `json:"version"`
	ReleaseNotes string `json:"releaseNotes"`
}

func NewChecker(currentVersion string) *Checker {
	return &Checker{
		client:        &http.Client{Timeout: 15 * time.Second},
		currentVer:    currentVersion,
		updateURL:     cdnBaseURL + "/launcher/launcher-version.json",
		updateBetaURL: cdnBaseURL + "/launcher/launcher-version-beta.json",
		baseURL:       cdnBaseURL,
		token:         token,
		channel:       "stable",
	}
}

// SetChannel виставляє канал (stable/beta).
func (c *Checker) SetChannel(ch string) {
	if ch == "beta" {
		c.channel = "beta"
		return
	}
	c.channel = "stable"
}

func (c *Checker) Check() (*UpdateInfo, error) {
	if c.token == "" {
		return c.checkNew()
	}

	stable, err := c.fetchOne(c.updateURL)
	if err != nil {
		return nil, err
	}

	best := stable
	bestURL := c.updateURL
	if c.channel == "beta" {
		if beta, err := c.fetchOne(c.updateBetaURL); err == nil && Compare(beta.Version, stable.Version) > 0 {
			best = beta
			bestURL = c.updateBetaURL
		}
	}

	available := best.Version != "" && Compare(best.Version, c.currentVer) > 0
	return &UpdateInfo{
		Available:    available,
		Version:      best.Version,
		DownloadURL:  bestURL,
		ChangelogURL: best.ReleaseNotes,
		IsCritical:   false,
	}, nil
}

func (c *Checker) fetchOne(url string) (*remoteManifest, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	creds.Apply(req.Header, c.token)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: HTTP %d від %s (%s)", resp.StatusCode, url, strings.TrimSpace(string(body)))
	}

	var m remoteManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("update: парсинг %s: %w", url, err)
	}
	return &m, nil
}

func (c *Checker) SetUpdateURL(url string) {
	c.updateURL = url
	if u, err := neturl.Parse(url); err == nil && u.Scheme != "" && u.Host != "" {
		c.baseURL = u.Scheme + "://" + u.Host
		c.updateBetaURL = c.baseURL + "/launcher/launcher-version-beta.json"
	}
}

// SetToken дозволяє підмінити токен (тести/діагностика).
func (c *Checker) SetToken(t string) { c.token = t }

// CDNBaseURL — публічний доступ до вшитого origin воркера (для суміжних систем, що ходять на той самий CDN).
func CDNBaseURL() string { return cdnBaseURL }

// Token — публічний доступ до токена CDN поточної редакції (той самий, що для перевірки оновлень).
func Token() string { return token }

func (c *Checker) CurrentVersion() string {
	if c.currentVer == "" {
		return "2.0.0"
	}
	return c.currentVer
}

func (c *Checker) SetVersion(v string) { c.currentVer = v }

func GetLatestVersion() string {
	return "2.0.0"
}

// Compare — семверне порівняння "a.b.c[.d...]" рядків (без суфіксів pre-release/build).
func Compare(v1, v2 string) int {
	p1, p2 := splitVersion(v1), splitVersion(v2)
	n := len(p1)
	if len(p2) > n {
		n = len(p2)
	}
	for i := 0; i < n; i++ {
		a, b := 0, 0
		if i < len(p1) {
			a = p1[i]
		}
		if i < len(p2) {
			b = p2[i]
		}
		if a != b {
			if a > b {
				return 1
			}
			return -1
		}
	}
	return 0
}

func splitVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.SplitN(v, "-", 2)[0]
	segs := strings.Split(parts, ".")
	out := make([]int, 0, len(segs))
	for _, s := range segs {
		n, err := strconv.Atoi(s)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}
