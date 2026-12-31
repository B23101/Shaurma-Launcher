// Package skinproxy — локальний сервер authlib-injector, що поєднує скіни й плащі Шаурми з профілями Mojang.
package skinproxy

import (
	"bytes"
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/localhttp"
	"strings"
	"sync"
	"time"
)

const (
	keyFile = "skinproxy-key.pem"

	// YggdrasilPath — шлях API authlib-injector на вузлі Шаурми.
	YggdrasilPath = "/api/yggdrasil"

	mojangProfilesAPI  = "https://api.mojang.com/users/profiles/minecraft/"
	mojangSessionAPI   = "https://sessionserver.mojang.com/session/minecraft/profile/"
	mojangServicesAPI  = "https://api.minecraftservices.com/"
	mojangBulkNamesAPI = "https://api.minecraftservices.com/minecraft/profile/lookup/bulk/byname"

	skinProxyTTLFound   = 15 * time.Minute
	skinProxyTTLMissing = 3 * time.Minute
	skinProxyTTLError   = 30 * time.Second

	skinProxyMaxNicks = 4096
	skinProxyMaxCache = 4096

	mojangBulkChunk = 10
	mojangBulkMax   = 50
)

type Property struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Signature string `json:"signature,omitempty"`
}

type Profile struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Properties []Property `json:"properties"`
}

// Textures — розпакований JSON усередині властивості textures.
type Textures struct {
	Timestamp   int64                      `json:"timestamp"`
	ProfileID   string                     `json:"profileId"`
	ProfileName string                     `json:"profileName"`
	Textures    map[string]json.RawMessage `json:"textures"`
}

func DecodeTextures(value string) *Textures {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil
	}
	var d Textures
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	return &d
}

type mojangEntry struct {
	doc *Textures
	at  time.Time
	ttl time.Duration
}

type inflightCall struct {
	done chan struct{}
	doc  *Textures
}

type Proxy struct {
	mu                    sync.Mutex
	upstream              string
	disableMojangFallback bool
	dead                  bool
	domains               []string
	key                   *rsa.PrivateKey
	pubPEM                string
	port                  int
	nicks                 map[string]string
	cache                 map[string]mojangEntry
	inflight              map[string]*inflightCall

	client      *http.Client
	mojangAPI   string
	mojangSess  string
	mojangBulk  string
	srv         *http.Server
	listenAddr  string
	metadataTpl []byte
	aiSkin      []byte
	isAINick    func(string) bool
}

func pubPEMOf(k *rsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), nil
}

func (p *Proxy) configure(upstreamBase string, domains []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.upstream = strings.TrimRight(upstreamBase, "/") + YggdrasilPath
	p.domains = append([]string(nil), domains...)
}

// metadataJSON — metadata локального «сесійного сервера».
func (p *Proxy) metadataJSON() ([]byte, error) {
	p.mu.Lock()
	domains := append([]string(nil), p.domains...)
	p.mu.Unlock()
	domains = append(domains, "textures.minecraft.net", ".minecraft.net", "127.0.0.1")
	return json.Marshal(map[string]any{
		"meta": map[string]any{
			"serverName":                          "Shaurma (local)",
			"implementationName":                  "shaurma-skin-proxy",
			"implementationVersion":               "1.0.0",
			"feature.non_email_login":             false,
			"feature.username_check":              false,
			"feature.enable_profile_key":          true,
			"feature.enable_mojang_anti_features": true,
		},
		"skinDomains":        domains,
		"signaturePublickey": p.pubPEM,
	})
}

var skinNickValid = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

// OfflineUUID — UUID v3 від "OfflinePlayer:"+нік (як ванільний клієнт), без дефісів, нижній регістр.
func OfflineUUID(nick string) string {
	sum := md5.Sum([]byte("OfflinePlayer:" + nick))
	sum[6] = (sum[6] & 0x0f) | 0x30
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x", sum[:])
}

func NormalizeUUID(raw string) string {
	s := strings.ToLower(strings.ReplaceAll(raw, "-", ""))
	if len(s) != 32 {
		return ""
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
	}
	return s
}

func (p *Proxy) learn(nick string) {
	nick = strings.TrimSpace(nick)
	if !skinNickValid.MatchString(nick) {
		return
	}
	id := OfflineUUID(nick)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.nicks[id]; !ok && len(p.nicks) >= skinProxyMaxNicks {
		for k := range p.nicks {
			delete(p.nicks, k)
			break
		}
	}
	p.nicks[id] = nick
}

func (p *Proxy) nickFor(uuidHex string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.nicks[uuidHex]
}

var skinLogNickRes = []*regexp.Regexp{
	regexp.MustCompile(`\b([A-Za-z0-9_]{3,16}) (?:joined|left) the game\b`),
	regexp.MustCompile(`\[CHAT\] <([A-Za-z0-9_]{3,16})>`),
	regexp.MustCompile(`Setting user: ([A-Za-z0-9_]{3,16})`),
}

// learnFromLogLine — спостерігач рядків консолі (console.LineObserver).
func learnFromLogLine(text string) {
	if len(text) > 400 {
		return
	}
	if !strings.Contains(text, "the game") && !strings.Contains(text, "[CHAT]") && !strings.Contains(text, "Setting user") {
		return
	}
	currentMu.Lock()
	p := current
	currentMu.Unlock()
	if p == nil {
		return
	}
	for _, re := range skinLogNickRes {
		if m := re.FindStringSubmatch(text); m != nil {
			p.learn(m[1])
		}
	}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !localhttp.HostAllowed(r.Host, p.port) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path := r.URL.Path
	switch {
	case (path == "/" || path == "") && r.Method == http.MethodGet:
		m, err := p.metadataJSON()
		if err != nil {
			writeYgJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(m)
	case r.Method == http.MethodGet && path == "/ai-skin.png":
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(p.aiSkin)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/sessionserver/session/minecraft/profile/"):
		p.handleProfile(w, strings.TrimPrefix(path, "/sessionserver/session/minecraft/profile/"))
	case r.Method == http.MethodPost && path == "/api/profiles/minecraft":
		p.handleBatch(w, r)
	case r.Method == http.MethodPost && path == "/sessionserver/session/minecraft/join":
		p.forwardMojang(w, r, "https://sessionserver.mojang.com/session/minecraft/join")
	case r.Method == http.MethodGet && path == "/sessionserver/session/minecraft/hasJoined":
		p.forwardMojang(w, r, "https://sessionserver.mojang.com/session/minecraft/hasJoined")
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/users/profiles/minecraft/"):
		p.lookupNameMojang(w, r, strings.TrimPrefix(path, "/api/users/profiles/minecraft/"))
	case r.Method == http.MethodGet && path == "/minecraftservices/privileges" && tokenless(r):
		writeOfflinePrivileges(w)
	case strings.HasPrefix(path, "/minecraftservices/"):
		p.forwardMojang(w, r, mojangServicesAPI+strings.TrimPrefix(path, "/minecraftservices/"))
	default:
		launchlog.Warn("SkinProxy", "невідомий запит відкинуто: %s %s", r.Method, path)
		http.NotFound(w, r)
	}
}

func (p *Proxy) lookupNameMojang(w http.ResponseWriter, r *http.Request, name string) {
	if !skinNickValid.MatchString(name) {
		http.Error(w, "invalid profile name", http.StatusBadRequest)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, mojangProfilesAPI+name, nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	req.Header.Set("Accept", "application/json")
	client := *p.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		launchlog.Warn("SkinProxy", "Mojang недоступний (пошук нікнейма): %v", err)
		http.Error(w, "mojang: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		http.Error(w, "redirect refused", http.StatusBadGateway)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 64<<10))
}

// tokenless — запит офлайн-акаунта: у нього порожній accessToken.
func tokenless(r *http.Request) bool {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer"))
	return token == "" || token == "0"
}

// writeOfflinePrivileges — права для офлайн-акаунта. Mojang їх без токена не видає,
// а 1.16.4/1.16.5 за відповіддю на цей запит вмикають кнопку «Гра в мережі».
func writeOfflinePrivileges(w http.ResponseWriter) {
	on := map[string]bool{"enabled": true}
	writeYgJSON(w, http.StatusOK, map[string]any{"privileges": map[string]any{
		"onlineChat":        on,
		"multiplayerServer": on,
		"multiplayerRealms": map[string]bool{"enabled": false},
	}})
}

// forwardMojang — пересилка на справжній Mojang із передачею Authorization.
func (p *Proxy) forwardMojang(w http.ResponseWriter, r *http.Request, target string) {
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	auth, body, ok := unwrapGuard(r, body)
	if !ok {
		launchlog.Warn("SkinProxy", "запит із пісочниці відхилено: %s %s", r.Method, r.URL.Path)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	for _, h := range []string{"Content-Type", "Accept"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	client := *p.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		launchlog.Warn("SkinProxy", "Mojang недоступний (%s): %v", r.URL.Path, err)
		http.Error(w, "mojang: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		http.Error(w, "authentication redirect refused", http.StatusBadGateway)
		return
	}
	launchlog.Info("SkinProxy", "forward → Mojang: %s %s → %d", r.Method, r.URL.Path, resp.StatusCode)
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 4<<20))
}

func writeYgJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Proxy) upstreamBase() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.upstream
}

// postUpstreamBatch sends only the validated nickname batch to Shaurma.
func (p *Proxy) postUpstreamBatch(ctx context.Context, names []string) (int, []byte, error) {
	base := p.upstreamBase()
	if base == "" {
		return 0, nil, errors.New("upstream не задано")
	}
	body, _ := json.Marshal(names)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/profiles/minecraft", bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, out, nil
}

type nameRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// mojangBulkLookup — ніки, яких не знає Shaurma, питаємо у справжнього Mojang.
func (p *Proxy) mojangBulkLookup(ctx context.Context, names []string) []nameRef {
	if p.mojangBulk == "" || len(names) == 0 {
		return nil
	}
	if len(names) > mojangBulkMax {
		names = names[:mojangBulkMax]
	}
	client := *p.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var out []nameRef
	for i := 0; i < len(names); i += mojangBulkChunk {
		end := i + mojangBulkChunk
		if end > len(names) {
			end = len(names)
		}
		body, _ := json.Marshal(names[i:end])
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.mojangBulk, bytes.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			launchlog.Warn("SkinProxy", "Mojang недоступний (пакетний пошук ніків): %v", err)
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			continue
		}
		var got []nameRef
		if json.Unmarshal(raw, &got) != nil {
			continue
		}
		for _, g := range got {
			if id := NormalizeUUID(g.ID); id != "" && skinNickValid.MatchString(g.Name) {
				out = append(out, nameRef{ID: id, Name: g.Name})
			}
		}
	}
	return out
}

// handleBatch — POST /api/profiles/minecraft ([ "нік", ... ]).
func (p *Proxy) handleBatch(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	var names []string
	if err != nil || json.Unmarshal(body, &names) != nil {
		http.Error(w, "invalid profile names", http.StatusBadRequest)
		return
	}
	for _, n := range names {
		if !skinNickValid.MatchString(n) {
			http.Error(w, "invalid profile name", http.StatusBadRequest)
			return
		}
	}
	for _, n := range names {
		p.learn(n)
	}

	status, upBody, upErr := p.postUpstreamBatch(r.Context(), names)
	if p.mojangBulk == "" {
		if upErr != nil {
			http.Error(w, "upstream: "+upErr.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(upBody)
		return
	}

	found := []nameRef{}
	if upErr == nil && status == http.StatusOK {
		_ = json.Unmarshal(upBody, &found)
		if found == nil {
			found = []nameRef{}
		}
	} else if upErr != nil {
		launchlog.Warn("SkinProxy", "Shaurma недоступна (пакетний пошук ніків): %v", upErr)
	}
	have := make(map[string]bool, len(found))
	for _, f := range found {
		have[strings.ToLower(f.Name)] = true
	}
	var missing []string
	for _, n := range names {
		if k := strings.ToLower(n); !have[k] {
			have[k] = true
			missing = append(missing, n)
		}
	}
	found = append(found, p.mojangBulkLookup(r.Context(), missing)...)
	writeYgJSON(w, http.StatusOK, found)
}

const upstreamStaleTTL = 30 * time.Minute

type upstreamEntry struct {
	prof *Profile
	at   time.Time
}

var (
	upstreamLastMu sync.Mutex
	upstreamLast   = map[string]upstreamEntry{}
)

// fetchUpstreamProfile — профіль із Shaurma.
func (p *Proxy) fetchUpstreamProfile(uuidHex string) *Profile {
	base := p.upstreamBase()
	if base == "" {
		return nil
	}
	for attempt := 1; attempt <= 3; attempt++ {
		prof, status, err := p.fetchUpstreamOnce(base, uuidHex)
		switch {
		case prof != nil:
			upstreamLastMu.Lock()
			upstreamLast[uuidHex] = upstreamEntry{prof: prof, at: time.Now()}
			upstreamLastMu.Unlock()
			return prof
		case err == nil && status == http.StatusNoContent:
			return nil
		case err != nil:
			launchlog.Warn("SkinProxy", "Shaurma недоступна (спроба %d/3): %v", attempt, err)
		default:
			launchlog.Warn("SkinProxy", "Shaurma відповіла HTTP %d (спроба %d/3)", status, attempt)
		}
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * 700 * time.Millisecond)
		}
	}
	upstreamLastMu.Lock()
	e, ok := upstreamLast[uuidHex]
	upstreamLastMu.Unlock()
	if ok && time.Since(e.at) < upstreamStaleTTL {
		launchlog.Warn("SkinProxy", "профіль %s: сервер не відповів — остання відповідь сервера Шаурми", uuidHex)
		return e.prof
	}
	return nil
}

func (p *Proxy) fetchUpstreamOnce(base, uuidHex string) (*Profile, int, error) {
	req, err := http.NewRequest(http.MethodGet, base+"/sessionserver/session/minecraft/profile/"+uuidHex, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, nil
	}
	var prof Profile
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&prof); err != nil {
		return nil, resp.StatusCode, err
	}
	return &prof, resp.StatusCode, nil
}

func (p *Proxy) handleProfile(w http.ResponseWriter, rawUUID string) {
	uuidHex := NormalizeUUID(rawUUID)
	if uuidHex == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if aiNick := p.nickFor(uuidHex); aiNick != "" && p.isAINick != nil && p.isAINick(aiNick) {
		p.serveAIProfile(w, uuidHex, aiNick)
		return
	}

	up := p.fetchUpstreamProfile(uuidHex)
	merged := &Textures{Textures: map[string]json.RawMessage{}}
	nick := ""
	capeMode := ""
	if up != nil {
		nick = up.Name
		for _, pr := range up.Properties {
			if pr.Name == "shaurma:cape" {
				capeMode = pr.Value
			}
			if pr.Name == "textures" {
				if d := DecodeTextures(pr.Value); d != nil {
					merged.Timestamp = d.Timestamp
					for k, v := range d.Textures {
						merged.Textures[k] = v
					}
				}
			}
		}
	}

	source := "shaurma"
	if _, hasSkin := merged.Textures["SKIN"]; !hasSkin {
		var md *Textures
		if isOfflineUUIDShape(uuidHex) {
			if nick == "" {
				nick = p.nickFor(uuidHex)
			}
			if nick != "" {
				md = p.mojangTextures(nick)
			}
		} else {
			md = p.mojangTexturesByUUID(uuidHex)
			if md != nil && nick == "" {
				nick = md.ProfileName
			}
		}
		if md != nil {
			for k, v := range md.Textures {
				if _, have := merged.Textures[k]; !have {
					merged.Textures[k] = v
				}
			}
			if merged.Timestamp == 0 {
				merged.Timestamp = md.Timestamp
			}
			source = "mojang"
		}
	}

	switch capeMode {
	case "mojang":
		delete(merged.Textures, "CAPE")
		// На сервері без перевірки ліцензії гравець має офлайн-UUID, тому його профіль Mojang шукається за ніком.
		var md *Textures
		if !isOfflineUUIDShape(uuidHex) {
			md = p.mojangTexturesByUUID(uuidHex)
		} else if skinNickValid.MatchString(nick) {
			md = p.mojangTexturesByNick(nick)
		}
		if md != nil {
			if c, ok := md.Textures["CAPE"]; ok {
				merged.Textures["CAPE"] = c
			}
		}
	case "shaurma", "none":
		if up == nil || !shaurmaHasCape(up) {
			delete(merged.Textures, "CAPE")
		}
	}

	if len(merged.Textures) == 0 {
		if up != nil {
			writeYgJSON(w, http.StatusOK, Profile{ID: uuidHex, Name: up.Name, Properties: []Property{}})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	merged.ProfileID = uuidHex
	merged.ProfileName = nick
	raw, err := json.Marshal(merged)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	value := base64.StdEncoding.EncodeToString(raw)
	sig, err := p.sign(value)
	if err != nil {
		launchlog.Error("SkinProxy", "підпис textures: %v", err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	launchlog.Debug("SkinProxy", "профіль %s (%s): джерело %s", uuidHex, nick, source)
	writeYgJSON(w, http.StatusOK, Profile{
		ID:         uuidHex,
		Name:       nick,
		Properties: []Property{{Name: "textures", Value: value, Signature: sig}},
	})
}

// shaurmaHasCape — чи є плащ у textures, які віддав сервер Шаурми.
func shaurmaHasCape(up *Profile) bool {
	for _, pr := range up.Properties {
		if pr.Name == "textures" {
			if d := DecodeTextures(pr.Value); d != nil {
				if _, ok := d.Textures["CAPE"]; ok {
					return true
				}
			}
		}
	}
	return false
}

func (p *Proxy) sign(value string) (string, error) {
	h := sha1.Sum([]byte(value))
	s, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA1, h[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(s), nil
}

// isOfflineUUIDShape — UUIDv3 + варіант IETF.
func isOfflineUUIDShape(hexs string) bool {
	return len(hexs) == 32 && hexs[12] == '3' && strings.ContainsRune("89ab", rune(hexs[16]))
}

// mojangTextures — текстури ліцензійного гравця з таким ніком (nil — немає/збій).
func (p *Proxy) mojangTextures(nick string) *Textures {
	if !skinNickValid.MatchString(nick) {
		return nil
	}
	p.mu.Lock()
	disabled := p.disableMojangFallback
	p.mu.Unlock()
	if disabled {
		return nil
	}
	return p.mojangTexturesByNick(nick)
}

// mojangTexturesByNick — текстури за перевіреним ніком, незалежно від налаштування disableMojangFallback.
func (p *Proxy) mojangTexturesByNick(nick string) *Textures {
	return p.cachedMojang(strings.ToLower(nick), func() (*Textures, time.Duration) {
		return p.fetchMojang(nick)
	})
}

// mojangTexturesByUUID — текстури за справжнім Mojang-UUID.
func (p *Proxy) mojangTexturesByUUID(uuidHex string) *Textures {
	if NormalizeUUID(uuidHex) == "" {
		return nil
	}
	return p.cachedMojang("uuid:"+uuidHex, func() (*Textures, time.Duration) {
		return p.fetchMojangProfile(uuidHex)
	})
}

// ForgetMojang прибирає з кешу вигляд гравця, щоб гра одразу отримала змінений скін і плащ.
func (p *Proxy) ForgetMojang(nick, uuid string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.cache, strings.ToLower(strings.TrimSpace(nick)))
	delete(p.cache, "uuid:"+NormalizeUUID(uuid))
}

// cachedMojang — кеш + об'єднання одночасних запитів по одному ключу.
func (p *Proxy) cachedMojang(key string, fetch func() (*Textures, time.Duration)) *Textures {
	p.mu.Lock()
	if e, ok := p.cache[key]; ok && time.Since(e.at) < e.ttl {
		p.mu.Unlock()
		return e.doc
	}
	if c, ok := p.inflight[key]; ok {
		p.mu.Unlock()
		<-c.done
		return c.doc
	}
	c := &inflightCall{done: make(chan struct{})}
	p.inflight[key] = c
	p.mu.Unlock()

	var doc *Textures
	ttl := skinProxyTTLError
	defer func() {
		_ = recover()
		p.mu.Lock()
		if len(p.cache) >= skinProxyMaxCache {
			for k, e := range p.cache {
				if time.Since(e.at) >= e.ttl {
					delete(p.cache, k)
				}
			}
			if len(p.cache) >= skinProxyMaxCache {
				p.cache = map[string]mojangEntry{}
			}
		}
		p.cache[key] = mojangEntry{doc: doc, at: time.Now(), ttl: ttl}
		delete(p.inflight, key)
		c.doc = doc
		p.mu.Unlock()
		close(c.done)
	}()
	doc, ttl = fetch()
	return doc
}

func (p *Proxy) fetchMojang(nick string) (*Textures, time.Duration) {
	resp, err := p.client.Get(p.mojangAPI + url.PathEscape(nick))
	if err != nil {
		return nil, skinProxyTTLError
	}
	idBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound:
		return nil, skinProxyTTLMissing
	case resp.StatusCode != http.StatusOK:
		return nil, skinProxyTTLError
	}
	var id struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(idBody, &id) != nil || NormalizeUUID(id.ID) == "" {
		return nil, skinProxyTTLError
	}
	return p.fetchMojangProfile(NormalizeUUID(id.ID))
}

// fetchMojangProfile — UUID → профіль із textures.
func (p *Proxy) fetchMojangProfile(uuidHex string) (*Textures, time.Duration) {
	resp2, err := p.client.Get(p.mojangSess + uuidHex)
	if err != nil {
		return nil, skinProxyTTLError
	}
	profBody, _ := io.ReadAll(io.LimitReader(resp2.Body, 256<<10))
	resp2.Body.Close()
	switch resp2.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent, http.StatusNotFound:
		return nil, skinProxyTTLMissing
	default:
		return nil, skinProxyTTLError
	}
	var prof Profile
	if json.Unmarshal(profBody, &prof) != nil {
		return nil, skinProxyTTLError
	}
	for _, pr := range prof.Properties {
		if pr.Name != "textures" {
			continue
		}
		d := DecodeTextures(pr.Value)
		if d == nil || len(d.Textures) == 0 {
			return nil, skinProxyTTLMissing
		}
		if d.ProfileName == "" {
			d.ProfileName = prof.Name
		}
		return d, skinProxyTTLFound
	}
	return nil, skinProxyTTLMissing
}

// serveAIProfile — профіль акаунта ШІ з локальним підписаним скіном (PNG віддається маршрутом /ai-skin.png).
func (p *Proxy) serveAIProfile(w http.ResponseWriter, uuidHex, nick string) {
	skin, _ := json.Marshal(map[string]string{"url": fmt.Sprintf("http://127.0.0.1:%d/ai-skin.png", p.port)})
	doc := &Textures{Timestamp: time.Now().UnixMilli(), ProfileID: uuidHex, ProfileName: nick,
		Textures: map[string]json.RawMessage{"SKIN": skin}}
	raw, err := json.Marshal(doc)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	value := base64.StdEncoding.EncodeToString(raw)
	sig, err := p.sign(value)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeYgJSON(w, http.StatusOK, Profile{ID: uuidHex, Name: nick, Properties: []Property{{Name: "textures", Value: value, Signature: sig}}})
}
