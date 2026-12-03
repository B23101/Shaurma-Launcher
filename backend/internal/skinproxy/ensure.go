package skinproxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
)

// Config — дані запуску гри, яким потрібен проксі.
type Config struct {
	KeyDir                string
	UpstreamBase          string
	UpstreamMetaB64       string
	Nicks                 []string
	DisableMojangFallback bool
	AISkin                []byte
	IsAINick              func(string) bool
}

var (
	currentMu sync.Mutex
	current   *Proxy
)

// Ensure за потреби запускає проксі (один на процес) і повертає його адресу та metadata для authlib-injector.
func Ensure(cfg Config) (apiRoot, metaB64 string, err error) {
	currentMu.Lock()
	defer currentMu.Unlock()

	var meta struct {
		SkinDomains []string `json:"skinDomains"`
	}
	raw, derr := base64.StdEncoding.DecodeString(cfg.UpstreamMetaB64)
	if derr != nil || json.Unmarshal(raw, &meta) != nil {
		return "", "", fmt.Errorf("metadata Shaurma не розібрано")
	}

	if current != nil && current.Dead() {
		current = nil
	}
	if current == nil {
		p, perr := start(cfg.KeyDir)
		if perr != nil {
			return "", "", perr
		}
		current = p
		console.SetLineObserver(learnFromLogLine)
	}
	p := current
	p.configure(cfg.UpstreamBase, meta.SkinDomains)
	p.mu.Lock()
	p.disableMojangFallback = cfg.DisableMojangFallback
	p.aiSkin = cfg.AISkin
	p.isAINick = cfg.IsAINick
	p.mu.Unlock()
	for _, n := range cfg.Nicks {
		p.learn(n)
	}
	m, err := p.metadataJSON()
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("http://127.0.0.1:%d/", p.port), base64.StdEncoding.EncodeToString(m), nil
}

// Current повертає запущений проксі або nil.
func Current() *Proxy {
	currentMu.Lock()
	defer currentMu.Unlock()
	return current
}

// Replace підміняє запущений проксі й повертає попередній. Потрібен тестам.
func Replace(p *Proxy) *Proxy {
	currentMu.Lock()
	defer currentMu.Unlock()
	prev := current
	current = p
	return prev
}

// Close зупиняє HTTP-сервер проксі.
func (p *Proxy) Close() error {
	if p == nil || p.srv == nil {
		return nil
	}
	return p.srv.Close()
}

// Dead каже, чи зупинився HTTP-сервер проксі.
func (p *Proxy) Dead() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.dead
}

func start(keyDir string) (*Proxy, error) {
	key, pubPEM, err := loadOrCreateKey(keyDir)
	if err != nil {
		return nil, fmt.Errorf("ключ локального skin-проксі: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("порт локального skin-проксі: %w", err)
	}
	p := &Proxy{
		key:        key,
		pubPEM:     pubPEM,
		port:       ln.Addr().(*net.TCPAddr).Port,
		nicks:      map[string]string{},
		cache:      map[string]mojangEntry{},
		inflight:   map[string]*inflightCall{},
		client:     &http.Client{Timeout: 8 * time.Second},
		mojangAPI:  mojangProfilesAPI,
		mojangSess: mojangSessionAPI,
		mojangBulk: mojangBulkNamesAPI,
		listenAddr: ln.Addr().String(),
	}
	p.srv = &http.Server{
		Handler:           p,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	go func() {
		defer crashguard.Recover("skinproxy.serve")
		defer func() { p.mu.Lock(); p.dead = true; p.mu.Unlock() }()
		if e := p.srv.Serve(ln); e != nil && e != http.ErrServerClosed {
			launchlog.Warn("SkinProxy", "сервер зупинився: %v", e)
		}
	}()
	launchlog.Info("SkinProxy", "локальний skin-injector слухає %s (Shaurma → Mojang)", p.listenAddr)
	return p, nil
}

func loadOrCreateKey(dir string) (*rsa.PrivateKey, string, error) {
	path := filepath.Join(dir, keyFile)
	if b, err := os.ReadFile(path); err == nil {
		if blk, _ := pem.Decode(b); blk != nil {
			if k, e := x509.ParsePKCS8PrivateKey(blk.Bytes); e == nil {
				if rk, ok := k.(*rsa.PrivateKey); ok {
					pub, perr := pubPEMOf(rk)
					return rk, pub, perr
				}
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(rk)
	if err != nil {
		return nil, "", err
	}
	out := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, out, 0o600); err != nil {
		launchlog.Warn("SkinProxy", "ключ не збережено, буде новий при наступному запуску: %v", err)
	}
	pub, err := pubPEMOf(rk)
	return rk, pub, err
}
