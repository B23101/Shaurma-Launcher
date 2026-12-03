package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/skinproxy"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/update"
)

const (
	authlibInjectorVersion = "1.2.8"
	authlibInjectorJarName = "authlib-injector.jar"

	yggdrasilAPIPath = skinproxy.YggdrasilPath

	minAuthlibJarSize = 50 * 1024
	maxAuthlibJarSize = 8 * 1024 * 1024
)

// javaToolsDir — тека допоміжних java-інструментів лаунчера.
func (a *App) javaToolsDir() string { return filepath.Join(a.cfg.Dir(), "java") }

var authlibFetchFn = func(a *App, url string, withToken bool) ([]byte, error) {
	if withToken {
		return a.fetchWithToken(url)
	}
	return a.fetchPublic(url)
}

// SHA-256 published for the official v1.2.8 GitHub release asset.
var authlibInjectorSHA256 = "9c7f4343e6c82034958ffb48c14a2cb0c85928be7283103ce17da00c6d5a7b10"

func trustedAuthlibJar(body []byte) bool {
	if !looksLikeJar(body) {
		return false
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]) == authlibInjectorSHA256
}

// authlibInjectorJar повертає шлях до authlib-injector.jar, завантажуючи його за потреби.
func (a *App) authlibInjectorJar() (string, error) {
	dst := filepath.Join(a.javaToolsDir(), authlibInjectorJarName)
	if st, err := os.Stat(dst); err == nil && st.Size() >= minAuthlibJarSize && st.Size() <= maxAuthlibJarSize {
		if body, err := os.ReadFile(dst); err == nil && trustedAuthlibJar(body) {
			return dst, nil
		}
	}
	if err := os.MkdirAll(a.javaToolsDir(), 0o755); err != nil {
		return "", fmt.Errorf("не вдалося створити %s: %w", a.javaToolsDir(), err)
	}

	body, err := authlibFetchFn(a, update.CDNBaseURL()+"/launcher/"+authlibInjectorJarName, true)
	if err != nil || !trustedAuthlibJar(body) {
		ver := strings.TrimPrefix(authlibInjectorVersion, "v")
		url := fmt.Sprintf(
			"https://github.com/yushijinhun/authlib-injector/releases/download/v%s/authlib-injector-%s.jar",
			ver, ver)
		body, err = authlibFetchFn(a, url, false)
		if err != nil {
			return "", fmt.Errorf("завантаження authlib-injector (%s): %w", url, err)
		}
	}
	if !trustedAuthlibJar(body) {
		return "", fmt.Errorf("authlib-injector: SHA-256 або формат офіційного v%s не збігається", authlibInjectorVersion)
	}

	if err := atomicfile.WriteFile(dst, body, 0o644); err != nil {
		return "", err
	}
	return dst, nil
}

// looksLikeJar checks format and size only.
func looksLikeJar(body []byte) bool {
	if len(body) < minAuthlibJarSize || len(body) > maxAuthlibJarSize {
		return false
	}
	return bytes.HasPrefix(body, []byte{0x50, 0x4b, 0x03, 0x04})
}

// yggdrasilPrefetched повертає base64 від metadata нашого Yggdrasil-API.
func (a *App) yggdrasilPrefetched(base string, allowCache bool) (string, error) {
	cache := filepath.Join(a.javaToolsDir(), "yggdrasil-metadata.b64")
	cached := func() string {
		if data, err := os.ReadFile(cache); err == nil {
			if s := strings.TrimSpace(string(data)); len(s) > 16 {
				return s
			}
		}
		return ""
	}

	body, err := authlibFetchFn(a, strings.TrimRight(base, "/")+yggdrasilAPIPath, false)
	if err != nil {
		if allowCache {
			if s := cached(); s != "" {
				return s, nil
			}
		}
		return "", fmt.Errorf("Yggdrasil-API недоступний (%s): %w", base, err)
	}
	var meta struct {
		SignaturePublickey string   `json:"signaturePublickey"`
		SkinDomains        []string `json:"skinDomains"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return "", fmt.Errorf("Yggdrasil-API: некоректна metadata: %w", err)
	}
	if strings.TrimSpace(meta.SignaturePublickey) == "" {
		return "", fmt.Errorf("Yggdrasil-API без ключа підпису (YGGDRASIL_KEY_JWK не задано у worker'і)")
	}

	b64 := base64.StdEncoding.EncodeToString(body)
	_ = os.MkdirAll(a.javaToolsDir(), 0o755)
	_ = os.WriteFile(cache, []byte(b64), 0o644)
	return b64, nil
}

// authlibJVMArgs — аргументи JVM скін-системи.
func (a *App) authlibJVMArgs(account model.Account) ([]string, error) {
	return a.authlibJVMArgsOpt(account, false)
}

// Test seam for startup failures; production always starts the loopback proxy.
var authlibLocalProxyFn = func(a *App, base, meta string, nicks []string) (string, string, error) {
	return skinproxy.Ensure(skinproxy.Config{
		KeyDir:                a.javaToolsDir(),
		UpstreamBase:          base,
		UpstreamMetaB64:       meta,
		Nicks:                 nicks,
		DisableMojangFallback: a.cfg.GetSettings().DisableMojangSkinFallback,
		AISkin:                aiAgentSkinPNG,
		IsAINick:              aiIsKnownAINick,
	})
}

// Direct skin-service fallback is restricted to accounts without credentials.
func tokenlessOfflineSkinAccount(account model.Account) bool {
	return !account.IsLicensed && account.Type != "microsoft" &&
		(account.AccessToken == "" || account.AccessToken == "0") &&
		account.MsAccessToken == "" && account.RefreshToken == "" && account.MsIDToken == ""
}

// authlibJVMArgsOpt supports the shared skin-service setting for all account types.
func (a *App) authlibJVMArgsOpt(account model.Account, allowLicensed bool) ([]string, error) {
	if !allowLicensed && (account.IsLicensed || account.Type == "microsoft") {
		return nil, nil
	}
	jar, err := a.authlibInjectorJar()
	if err != nil {
		return nil, err
	}
	base, prefetched, err := a.yggdrasilEndpoint()
	if err != nil {
		return nil, err
	}
	apiRoot := strings.TrimRight(base, "/") + yggdrasilAPIPath + "/"

	nicks := []string{account.Username}
	for _, acc := range a.cfg.GetAccounts() {
		nicks = append(nicks, acc.Username)
	}
	root, meta, proxyErr := authlibLocalProxyFn(a, base, prefetched, nicks)
	if proxyErr == nil {
		return []string{
			"-javaagent:" + jar + "=" + root,
			"-Dauthlibinjector.yggdrasil.prefetched=" + meta,
		}, nil
	}
	if !tokenlessOfflineSkinAccount(account) {
		return nil, fmt.Errorf("локальний проксі скінів недоступний; запуск без інжектора зі стандартною авторизацією Mojang: %w", proxyErr)
	}
	launchlog.Warn("SkinProxy", "локальний проксі недоступний; скіни Shaurma лише для офлайн-акаунта без токенів: %v", proxyErr)
	return []string{
		"-javaagent:" + jar + "=" + apiRoot,
		"-Dauthlibinjector.yggdrasil.prefetched=" + prefetched,
	}, nil
}

// yggdrasilEndpoint обирає.
func (a *App) yggdrasilEndpoint() (base, prefetched string, err error) {
	vpsPool().Prime()
	bases := vpsPool().GatewayBases("ygg")
	if len(bases) == 0 {
		return "", "", errors.New("Yggdrasil-API: жоден вузол кластера не відомий")
	}
	var firstErr error
	for i, b := range bases {
		if p, e := a.yggdrasilPrefetched(b, i == len(bases)-1); e == nil {
			return b, p, nil
		} else if firstErr == nil {
			firstErr = e
		}
	}
	return "", "", firstErr
}

// Заголовки ті самі, що в решті запитів лаунчера.
func (a *App) fetchWithToken(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	creds.Apply(req.Header, update.Token())
	return doFetch(req)
}

// fetchPublic — для публічних ендпоінтів (/api/yggdrasil, GitHub-реліз).
func (a *App) fetchPublic(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	return doFetch(req)
}

func doFetch(req *http.Request) ([]byte, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d від %s", resp.StatusCode, req.URL.Host)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxAuthlibJarSize))
}
