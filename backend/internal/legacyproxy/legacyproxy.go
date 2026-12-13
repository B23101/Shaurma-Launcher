// Package legacyproxy — локальний HTTP-проксі для старих версій Minecraft (до 1.7.6, beta, alpha).
//
// Такі версії ходять по скіни, плащі, вхід на онлайн-сервери й ресурси на адреси Mojang, які давно
// вимкнено (skins.minecraft.net, session.minecraft.net, s3.amazonaws.com/MinecraftResources).
// Гра запускається з -Dhttp.proxyHost=127.0.0.1, і проксі відповідає на ці запити через сервіси,
// що працюють зараз (api.mojang.com, sessionserver.mojang.com, textures.minecraft.net).
// Решта HTTP-запитів гри пересилається як є (через проксі лаунчера, якщо він налаштований).
package legacyproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/netproxy"
)

// Адреси сервісів Mojang (змінні — для тестів).
var (
	mojangAPI   = "https://api.mojang.com"
	sessionAPI  = "https://sessionserver.mojang.com"
	textureHost = "" // якщо задано, посилання на текстури перенаправляються сюди (тести)
)

const maxTexture = 1 << 20

type cached struct {
	data []byte
	at   time.Time
}

// Proxy — запущений проксі.
type Proxy struct {
	ln       net.Listener
	srv      *http.Server
	upstream *http.Client
	forward  *http.Transport

	mu    sync.Mutex
	cache map[string]cached
}

var (
	curMu sync.Mutex
	cur   *Proxy
)

// Ensure запускає проксі (один на процес лаунчера) і повертає його порт на 127.0.0.1.
func Ensure() (int, error) {
	curMu.Lock()
	defer curMu.Unlock()
	if cur != nil {
		return cur.Port(), nil
	}
	p, err := Start("127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	cur = p
	return p.Port(), nil
}

// Start запускає проксі на addr.
func Start(addr string) (*Proxy, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &Proxy{
		ln:       ln,
		upstream: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: netproxy.Func}},
		forward:  &http.Transport{Proxy: netproxy.Func, ResponseHeaderTimeout: 60 * time.Second},
		cache:    map[string]cached{},
	}
	p.srv = &http.Server{Handler: p, ReadHeaderTimeout: 15 * time.Second}
	go p.srv.Serve(ln)
	return p, nil
}

// Port — порт, на якому слухає проксі.
func (p *Proxy) Port() int { return p.ln.Addr().(*net.TCPAddr).Port }

// Close зупиняє проксі.
func (p *Proxy) Close() error { return p.srv.Close() }

var (
	skinPathRE  = regexp.MustCompile(`(?i)^/(?:MinecraftSkins|skin)/([A-Za-z0-9_]{1,16})\.png$`)
	capePathRE  = regexp.MustCompile(`(?i)^/MinecraftCloaks/([A-Za-z0-9_]{1,16})\.png$`)
	validNameRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
)

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		http.Error(w, "HTTPS не проксується", http.StatusMethodNotAllowed)
		return
	}
	host := strings.ToLower(r.URL.Hostname())
	if host == "" {
		host = strings.ToLower(strings.Split(r.Host, ":")[0])
	}
	path := r.URL.Path
	q := r.URL.Query()

	switch {
	case isMojangLegacyHost(host) && skinPathRE.MatchString(path):
		p.serveTexture(w, r.Context(), skinPathRE.FindStringSubmatch(path)[1], "SKIN")
	case isMojangLegacyHost(host) && capePathRE.MatchString(path):
		p.serveTexture(w, r.Context(), capePathRE.FindStringSubmatch(path)[1], "CAPE")
	case host == "www.minecraft.net" && strings.EqualFold(path, "/cloak/get.jsp"):
		p.serveTexture(w, r.Context(), q.Get("user"), "CAPE")
	case host == "session.minecraft.net" && strings.EqualFold(path, "/game/joinserver.jsp"):
		p.joinServer(w, r.Context(), q.Get("sessionId"), q.Get("serverId"))
	case host == "session.minecraft.net" && strings.EqualFold(path, "/game/checkserver.jsp"):
		p.checkServer(w, r.Context(), q.Get("user"), q.Get("serverId"))
	case (host == "s3.amazonaws.com" && strings.HasPrefix(path, "/MinecraftResources")) ||
		(host == "www.minecraft.net" && strings.HasPrefix(path, "/resources")):
		// Старі клієнти качають список звуків звідси. Сервіс вимкнено, а звуки лаунчер уже розклав у resources/.
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></ListBucketResult>`)
	default:
		p.forwardRequest(w, r)
	}
}

func isMojangLegacyHost(h string) bool {
	switch h {
	case "skins.minecraft.net", "s3.amazonaws.com", "www.minecraft.net", "minecraft.net":
		return true
	}
	return false
}

// serveTexture віддає скін або плащ гравця з профілю Mojang. Скіни 64×64 обрізаються до старого формату 64×32.
func (p *Proxy) serveTexture(w http.ResponseWriter, ctx context.Context, name, kind string) {
	if !validNameRE.MatchString(name) {
		http.NotFound(w, nil)
		return
	}
	key := kind + ":" + strings.ToLower(name)
	p.mu.Lock()
	c, ok := p.cache[key]
	p.mu.Unlock()
	if !ok || time.Since(c.at) > 10*time.Minute {
		data, err := p.fetchTexture(ctx, name, kind)
		if err != nil {
			data = nil
		}
		c = cached{data: data, at: time.Now()}
		p.mu.Lock()
		p.cache[key] = c
		p.mu.Unlock()
	}
	if len(c.data) == 0 {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(c.data)
}

func (p *Proxy) getJSON(ctx context.Context, u string, v any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	resp, err := p.upstream.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func (p *Proxy) fetchTexture(ctx context.Context, name, kind string) ([]byte, error) {
	var prof struct {
		ID string `json:"id"`
	}
	if code, err := p.getJSON(ctx, mojangAPI+"/users/profiles/minecraft/"+url.PathEscape(name), &prof); err != nil || code != http.StatusOK || prof.ID == "" {
		return nil, errors.New("гравця не знайдено")
	}
	var full struct {
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	}
	if code, err := p.getJSON(ctx, sessionAPI+"/session/minecraft/profile/"+prof.ID, &full); err != nil || code != http.StatusOK {
		return nil, errors.New("профіль недоступний")
	}
	texURL := ""
	for _, pr := range full.Properties {
		if pr.Name != "textures" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(pr.Value)
		if err != nil {
			return nil, err
		}
		var tex struct {
			Textures map[string]struct {
				URL string `json:"url"`
			} `json:"textures"`
		}
		if err := json.Unmarshal(raw, &tex); err != nil {
			return nil, err
		}
		texURL = tex.Textures[kind].URL
	}
	if texURL == "" {
		return nil, errors.New("текстури немає")
	}
	u, err := url.Parse(texURL)
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Hostname()), "minecraft.net") {
		return nil, errors.New("неочікуване посилання на текстуру")
	}
	u.Scheme = "https"
	if textureHost != "" {
		t, _ := url.Parse(textureHost)
		u.Scheme, u.Host = t.Scheme, t.Host
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.upstream.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("текстура: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxTexture))
	if err != nil {
		return nil, err
	}
	if kind == "SKIN" {
		return legacySkin(data)
	}
	return data, nil
}

// legacySkin переводить скін 64×64 (формат з 1.8) у 64×32, який розуміють старі версії.
func legacySkin(data []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() || b.Dx() < 64 {
		return data, nil
	}
	scale := b.Dx() / 64
	out := image.NewNRGBA(image.Rect(0, 0, 64*scale, 32*scale))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// joinServer — старий joinserver.jsp: sessionId має вигляд token:<accessToken>:<uuid>.
func (p *Proxy) joinServer(w http.ResponseWriter, ctx context.Context, sessionID, serverID string) {
	w.Header().Set("Content-Type", "text/plain")
	parts := strings.Split(sessionID, ":")
	if len(parts) != 3 || parts[0] != "token" || parts[1] == "" || parts[2] == "" || serverID == "" {
		io.WriteString(w, "Bad login")
		return
	}
	body, _ := json.Marshal(map[string]string{"accessToken": parts[1], "selectedProfile": strings.ReplaceAll(parts[2], "-", ""), "serverId": serverID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sessionAPI+"/session/minecraft/join", bytes.NewReader(body))
	if err != nil {
		io.WriteString(w, "Bad login")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.upstream.Do(req)
	if err != nil {
		io.WriteString(w, "Bad login")
		return
	}
	resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		io.WriteString(w, "OK")
		return
	}
	io.WriteString(w, "Bad login")
}

// checkServer — старий checkserver.jsp (бік сервера): YES, якщо гравець справді зайшов.
func (p *Proxy) checkServer(w http.ResponseWriter, ctx context.Context, user, serverID string) {
	w.Header().Set("Content-Type", "text/plain")
	if !validNameRE.MatchString(user) || serverID == "" {
		io.WriteString(w, "NO")
		return
	}
	u := sessionAPI + "/session/minecraft/hasJoined?username=" + url.QueryEscape(user) + "&serverId=" + url.QueryEscape(serverID)
	var v struct {
		ID string `json:"id"`
	}
	if code, err := p.getJSON(ctx, u, &v); err == nil && code == http.StatusOK && v.ID != "" {
		io.WriteString(w, "YES")
		return
	}
	io.WriteString(w, "NO")
}

var hopHeaders = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

// forwardRequest пересилає звичайний HTTP-запит гри далі.
func (p *Proxy) forwardRequest(w http.ResponseWriter, r *http.Request) {
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "очікувався запит проксі", http.StatusBadRequest)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range hopHeaders {
		out.Header.Del(h)
	}
	resp, err := p.forward.RoundTrip(out)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, h := range hopHeaders {
		resp.Header.Del(h)
	}
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}
