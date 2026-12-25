//go:build shaurma

package api

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/netproxy"
	"sort"
	"strings"
	stdsync "sync"
	"time"

	"shaurma-launcher-backend/internal/sync"
)

const cdnBaseURL = "https://shaurma-proxy.shaurmaofficial2210.workers.dev"

// newPacksBase — сховище збірок єдиного лаунчера (новий worker, токен доступу пристрою).
var newPacksBase = "https://api.shaurma-launcher.org/v1"

// SetNewPacksBase — адреса з чинного keyset (викликається до створення клієнта).
func SetNewPacksBase(u string) {
	u = strings.TrimRight(strings.TrimSpace(u), "/")
	if strings.HasPrefix(u, "https://") {
		newPacksBase = u
	}
}

// packsBase — звідки брати збірки цій збірці лаунчера.
func packsBase() string {
	if tokenShaurma != "" {
		return cdnBaseURL
	}
	return newPacksBase
}

// tokenShaurma вшивається на етапі збірки через -ldflags.
var tokenShaurma string

// ShaurmaClient НЕ якає .mrpack цілим файлом.
type ShaurmaClient struct {
	mc *sync.ManifestClient

	assetsCache stdsync.Map

	packsIndexMu    stdsync.Mutex
	packsIndexAt    time.Time
	packsIndexCache []PackIndexEntry
}

func NewShaurmaClient() *ShaurmaClient {
	return &ShaurmaClient{
		mc: sync.NewManifestClient(packsBase(), tokenShaurma),
	}
}

// AssetDataURL повертає data URL асета збірки (іконка/фон) для фронтенду.
func (c *ShaurmaClient) AssetDataURL(assetURL string) (string, error) {
	if assetURL == "" {
		return "", nil
	}
	if v, ok := c.assetsCache.Load(assetURL); ok {
		return v.(string), nil
	}
	if !strings.HasPrefix(assetURL, packsBase()+"/") {
		return "", fmt.Errorf("asset URL поза CDN збірок: %s", assetURL)
	}
	path := strings.TrimPrefix(assetURL, packsBase()+"/")
	data, ct, err := c.mc.FetchAsset(path)
	if err != nil {
		return "", err
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)
	c.assetsCache.Store(assetURL, dataURL)
	return dataURL, nil
}

// GetPackWiki повертає вікі збірки (packs/<id>/wiki.json) з CDN.
func (c *ShaurmaClient) GetPackWiki(packID string) (*sync.PackWikiDoc, error) {
	if packID == "" {
		return nil, nil
	}
	return c.mc.FetchPackWiki(packID)
}

// BaseURL і Token.
func (c *ShaurmaClient) BaseURL() string { return packsBase() }
func (c *ShaurmaClient) Token() string   { return tokenShaurma }

// HasBuiltinToken — чи вшито токен каналу (міст R1).
func HasBuiltinToken() bool { return tokenShaurma != "" }

// HTTPClientForSync повертає http.Client для sync.Runner.
func (c *ShaurmaClient) HTTPClientForSync() *http.Client {
	return &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			Proxy: netproxy.Func,
			DialContext: (&net.Dialer{
				Timeout:   20 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          20,
			MaxConnsPerHost:       10,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 45 * time.Second,
			ForceAttemptHTTP2:     true,
		},
	}
}

// SetAccountsProvider підключає джерело акаунтів користувача.
func (c *ShaurmaClient) SetAccountsProvider(p sync.AuthHeaderProvider) {
	c.mc.SetAccountsProvider(p)
}

func (c *ShaurmaClient) GetPackIndex() ([]PackIndexEntry, error) {
	c.packsIndexMu.Lock()
	if c.packsIndexCache != nil && time.Since(c.packsIndexAt) < packsIndexTTL {
		out := c.packsIndexCache
		c.packsIndexMu.Unlock()
		return out, nil
	}
	c.packsIndexMu.Unlock()

	if tokenShaurma == "" && creds.Entitlement() == "" {
		return []PackIndexEntry{}, nil
	}

	idx, err := c.mc.FetchPacksIndex()
	if err != nil {
		return nil, fmt.Errorf("fetch packs-index.json: %w", err)
	}

	entries := make([]PackIndexEntry, 0, len(idx.Packs))
	for _, p := range idx.Packs {
		entries = append(entries, PackIndexEntry{
			ID:                 p.ID,
			Name:               p.Name,
			Description:        p.Description,
			MCVersion:          p.MCVersion,
			LoaderType:         p.Loader,
			LoaderVersion:      p.LoaderVersion,
			IconURL:            resolveAssetURL(p.IconPath),
			BackgroundURL:      resolveAssetURL(p.BackgroundPath),
			Tags:               p.Tags,
			Color:              p.AccentColor,
			ServerIP:           p.ServerIP,
			OfficialServerSync: p.OfficialServerSync,
			UpdatedAt:          p.UpdatedAt,
			Version:            p.UpdatedAt,
			ManifestPath:       p.ManifestPath,
			LaunchArgs:         p.LaunchArgs,
			RecommendedRAMMB:   p.RecommendedRAMMB,
			FolderID:           p.FolderID,
			FolderName:         p.FolderName,
			FolderColor:        p.FolderColor,
			FolderOrder:        p.FolderOrder,
			FolderPosition:     p.FolderPosition,
		})
	}
	c.packsIndexMu.Lock()
	c.packsIndexCache = entries
	c.packsIndexAt = time.Now()
	c.packsIndexMu.Unlock()
	return entries, nil
}

// packsIndexTTL — термін життя кешу packs-index.json на боці лаунчера.
const packsIndexTTL = 15 * time.Second

// InvalidatePackIndexCache скидає TTL-кеш негайно.
func (c *ShaurmaClient) InvalidatePackIndexCache() {
	c.packsIndexMu.Lock()
	c.packsIndexCache = nil
	c.packsIndexMu.Unlock()
}

func resolveAssetURL(path string) string {
	if path == "" {
		return ""
	}
	return packsBase() + "/" + path
}

func (c *ShaurmaClient) GetPackByID(id string) (*PackIndexEntry, error) {
	entries, err := c.GetPackIndex()
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].ID == id {
			return &entries[i], nil
		}
	}
	return nil, fmt.Errorf("pack %s not found", id)
}

// GetPackManifest якає повний packs/<id>/manifest.json для конкретної збірки.
func (c *ShaurmaClient) GetPackManifest(packID string) (*sync.PackManifest, error) {
	entry, err := c.GetPackByID(packID)
	if err != nil {
		return nil, err
	}
	if entry.ManifestPath == "" {
		return nil, fmt.Errorf("pack %s: порожній manifestPath у packs-index.json", packID)
	}
	return c.mc.FetchPackManifest(entry.ManifestPath)
}

func (c *ShaurmaClient) CheckWorkerHealth() error {
	return c.mc.CheckHealth()
}

// GetEffectiveWhitelist якає глобальний.
func (c *ShaurmaClient) GetEffectiveWhitelist(packID string) (map[string]bool, error) {
	out := map[string]bool{}
	var firstErr error

	var perPack *sync.Whitelist
	var perErr error
	done := make(chan struct{})
	go func() {
		defer crashguard.Recover("GetEffectiveWhitelist")
		defer close(done)
		perPack, perErr = c.mc.FetchWhitelist("packs/" + packID + "/whitelist.json")
	}()

	global, err := c.mc.FetchWhitelist("global-whitelist.json")
	if err != nil {
		firstErr = err
	} else {
		for _, e := range global.Entries {
			if e.ModID != "" {
				out[strings.ToLower(e.ModID)] = true
			}
		}
	}

	<-done
	err = perErr
	if err != nil {
		if firstErr == nil {
			firstErr = err
		}
	} else {
		for _, e := range perPack.Entries {
			if e.ModID != "" {
				out[strings.ToLower(e.ModID)] = true
			}
		}
	}

	return out, firstErr
}

func (c *ShaurmaClient) GetEffectiveWhitelistDetailed(packID string) ([]sync.WhitelistEntry, error) {
	byID := map[string]sync.WhitelistEntry{}
	var firstErr error

	global, err := c.mc.FetchWhitelist("global-whitelist.json")
	if err != nil {
		firstErr = err
	} else {
		for _, e := range global.Entries {
			if e.ModID != "" {
				byID[strings.ToLower(e.ModID)] = e
			}
		}
	}

	perPack, err := c.mc.FetchWhitelist("packs/" + packID + "/whitelist.json")
	if err != nil {
		if firstErr == nil {
			firstErr = err
		}
	} else {
		for _, e := range perPack.Entries {
			if e.ModID != "" {
				byID[strings.ToLower(e.ModID)] = e
			}
		}
	}

	out := make([]sync.WhitelistEntry, 0, len(byID))
	for _, e := range byID {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return whitelistTitle(out[i]) < whitelistTitle(out[j]) })
	if len(out) > 0 { // один із двох списків прочитано: він чинний і без другого
		return out, nil
	}
	return out, firstErr
}

func whitelistTitle(e sync.WhitelistEntry) string {
	if e.Name != "" {
		return strings.ToLower(e.Name)
	}
	return strings.ToLower(e.ModID)
}
