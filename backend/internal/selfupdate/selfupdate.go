// Package selfupdate шукає нову версію лаунчера й заздалегідь завантажує її файли, поки лаунчер відкритий.
// Сам пакет нічого не замінює: файли ставить оновлювач під час перезапуску і ще раз звіряє з підписом.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shaurma-trust"

	"shaurma-launcher-backend/internal/fetch"
)

// CacheDir — тека завантажених файлів поруч із лаунчером; її ж читає оновлювач.
const CacheDir = "update-cache"

// Update — знайдена нова версія.
type Update struct {
	Version  string
	Tag      string
	Required bool
	Size     int64 // скільки байтів треба завантажити
	files    []trust.File
}

// Client шукає оновлення для однієї встановленої копії лаунчера.
type Client struct {
	Dir      string // тека лаунчера
	Current  string
	Platform string // windows-amd64, linux-amd64
	Flatpak  bool   // у Flatpak версія — це один пакет, поза ним — окремі файли
	Keyset   func() (*trust.Keyset, error)

	github string // адреса GitHub; інша лише в тестах
	http   *http.Client
}

func (c *Client) client() *http.Client {
	if c.http != nil {
		return c.http
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) assetURL(repo, tag, name string) string {
	base := c.github
	if base == "" {
		base = "https://github.com"
	}
	if tag == "" {
		return base + "/" + repo + "/releases/latest/download/" + url.PathEscape(name)
	}
	return base + "/" + repo + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape(name)
}

// Check повертає нову версію або nil, якщо встановлена актуальна чи сервер просить зачекати.
func (c *Client) Check(ctx context.Context, channel string) (*Update, error) {
	ks, err := c.Keyset()
	if err != nil {
		return nil, err
	}
	var signal *trust.Signal
	if ks.Sources.SignalURL != "" {
		q := url.Values{"channel": {channel}, "current": {c.Current}, "platform": {c.Platform}}
		var s trust.Signal
		if raw, err := c.get(ctx, ks.Sources.SignalURL+"/v1/update/check?"+q.Encode()); err == nil && json.Unmarshal(raw, &s) == nil && s.Validate() == nil {
			signal = &s
		}
	}
	tag, asset := "", trust.ManifestAsset
	if signal != nil {
		if trust.CompareVersions(signal.Version, c.Current) <= 0 {
			return nil, nil
		}
		tag, asset = signal.Tag, trust.ManifestAssetFor(channel)
	} else {
		channel = "stable" // без сервера відомий лише останній стабільний реліз
	}
	payload, err := c.get(ctx, c.assetURL(ks.Sources.Repo, tag, asset))
	if err != nil {
		return nil, err
	}
	sig, err := c.get(ctx, c.assetURL(ks.Sources.Repo, tag, asset+trust.SigSuffix))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	m, err := trust.ParseManifest(ks, payload, strings.TrimSpace(string(sig)), now)
	if err != nil {
		return nil, err
	}
	pol := trust.UpdatePolicy{Channel: channel, CurrentVersion: c.Current, Now: now}
	if signal != nil {
		pol.SignaledVersion = signal.Version
	}
	if err := trust.CheckUpdate(m, ks, pol); err != nil {
		if errors.Is(err, trust.ErrNotNewer) {
			return nil, nil
		}
		return nil, err
	}
	if signal != nil && !trust.RolloutAllows(m, signal.Rollout, c.Current, now) {
		return nil, nil
	}
	u := &Update{Version: m.Version, Tag: m.Tag, Required: m.Required(c.Current)}
	have := c.installed()
	for _, f := range m.FilesFor(c.Platform) {
		if f.Role == trust.FileBootstrap || strings.HasSuffix(strings.ToLower(f.Path), ".flatpak") != c.Flatpak || have[f.Path] == strings.ToLower(f.SHA256) {
			continue
		}
		u.files = append(u.files, f)
		u.Size += f.Size
	}
	if len(u.files) == 0 {
		return nil, nil
	}
	return u, nil
}

// installed — хеші встановлених файлів із локального маніфесту: незмінені не завантажуються.
func (c *Client) installed() map[string]string {
	var m struct {
		Components []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"components"`
	}
	raw, _ := os.ReadFile(filepath.Join(c.Dir, "launcher-version.json"))
	_ = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\uFEFF")), &m)
	out := map[string]string{}
	for _, f := range m.Components {
		out[f.Path] = strings.ToLower(f.SHA256)
	}
	return out
}

// cachePath — те саме ім'я, за яким файл шукає оновлювач.
func (c *Client) cachePath(f trust.File) string {
	return filepath.Join(c.Dir, CacheDir, strings.ToLower(f.SHA256)+"-"+filepath.Base(filepath.FromSlash(f.Path)))
}

// Download завантажує файли версії. Обірване завантаження продовжується з того самого місця.
func (c *Client) Download(ctx context.Context, u *Update, progress func(done, total int64)) error {
	ks, err := c.Keyset()
	if err != nil {
		return err
	}
	var before int64
	for _, f := range u.files {
		dest := c.cachePath(f)
		if checkFile(dest, f) != nil {
			if st, err := os.Stat(dest + ".part"); err == nil && st.Size() >= f.Size {
				_ = os.Remove(dest + ".part") // повна, але не завершена частина: докачувати нічого
			}
			err := fetch.File(ctx, c.assetURL(ks.Sources.Repo, u.Tag, f.Name), dest, fetch.Options{
				Resume: true, Timeout: time.Hour,
				Progress: func(done, _ int64) { progress(before+min(done, f.Size), u.Size) },
			})
			if err != nil {
				return err
			}
			if err := checkFile(dest, f); err != nil {
				_ = os.Remove(dest)
				return err
			}
		}
		before += f.Size
		progress(before, u.Size)
	}
	return nil
}

// Ready — чи всі файли версії вже завантажено.
func (c *Client) Ready(u *Update) bool {
	for _, f := range u.files {
		if checkFile(c.cachePath(f), f) != nil {
			return false
		}
	}
	return true
}

func checkFile(path string, f trust.File) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	if st, err := in.Stat(); err != nil || st.Size() != f.Size {
		return fmt.Errorf("%s: неповний файл", f.Name)
	}
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), f.SHA256) {
		return fmt.Errorf("%s: файл не збігається з підписаним маніфестом", f.Name)
	}
	return nil
}

// Notes — опис релізу з GitHub без службової частини після лінії.
func (c *Client) Notes(ctx context.Context, tag string) (string, error) {
	ks, err := c.Keyset()
	if err != nil {
		return "", err
	}
	raw, err := c.get(ctx, "https://api.github.com/repos/"+ks.Sources.Repo+"/releases/tags/"+url.PathEscape(tag))
	if err != nil {
		return "", err
	}
	var rel struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(raw, &rel); err != nil {
		return "", err
	}
	body, _, _ := strings.Cut(strings.ReplaceAll(rel.Body, "\r\n", "\n"), "\n---\n")
	return strings.TrimSpace(body), nil
}

// get читає невеликий документ по https.
func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" {
		return nil, errors.New("оновлення завантажуються лише по https")
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, req.URL.Host+req.URL.Path)
	}
	return io.ReadAll(io.LimitReader(resp.Body, trust.MaxDocSize))
}
