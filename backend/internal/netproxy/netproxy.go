// Package netproxy — єдиний проксі для всіх HTTP-запитів лаунчера (налаштування «Проксі»).
package netproxy

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// Режими проксі.
const (
	ModeSystem = "system" // як у системі (змінні середовища; на Windows — ще й налаштування Windows)
	ModeNone   = "none"   // напряму
	ModeHTTP   = "http"
	ModeSOCKS5 = "socks5"
)

// Config — налаштування проксі.
type Config struct {
	Mode     string
	Host     string
	Port     int
	User     string
	Password string
}

type state struct {
	mode  string
	fixed *url.URL
}

var cur atomic.Pointer[state]

func init() {
	cur.Store(&state{mode: ModeSystem})
}

// Validate перевіряє налаштування власного проксі.
func Validate(c Config) error {
	switch c.Mode {
	case "", ModeSystem, ModeNone:
		return nil
	case ModeHTTP, ModeSOCKS5:
	default:
		return fmt.Errorf("невідомий режим проксі: %s", c.Mode)
	}
	host := strings.TrimSpace(c.Host)
	if host == "" {
		return errors.New("вкажіть адресу проксі")
	}
	if strings.ContainsAny(host, "/@ ") {
		return errors.New("адреса проксі — лише ім'я або IP, без схеми і шляху")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("порт проксі має бути від 1 до 65535")
	}
	return nil
}

// Set застосовує налаштування. Неповний власний проксі не вмикається: лаунчер ходить напряму.
func Set(c Config) {
	mode := c.Mode
	if mode == "" {
		mode = ModeSystem
	}
	st := &state{mode: mode}
	if mode == ModeHTTP || mode == ModeSOCKS5 {
		if Validate(c) != nil {
			st.mode = ModeNone
		} else {
			st.fixed = fixedURL(c)
		}
	}
	cur.Store(st)
}

func fixedURL(c Config) *url.URL {
	u := &url.URL{Scheme: c.Mode, Host: net.JoinHostPort(strings.TrimSpace(c.Host), strconv.Itoa(c.Port))}
	if c.User != "" {
		if c.Password != "" {
			u.User = url.UserPassword(c.User, c.Password)
		} else {
			u.User = url.User(c.User)
		}
	}
	return u
}

// Func — функція для http.Transport.Proxy. Локальні й приватні адреси (зокрема мережа p2p) завжди напряму.
func Func(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	return forURL(req.URL)
}

func forURL(u *url.URL) (*url.URL, error) {
	if Bypass(u.Hostname()) {
		return nil, nil
	}
	st := cur.Load()
	switch st.mode {
	case ModeNone:
		return nil, nil
	case ModeHTTP, ModeSOCKS5:
		return st.fixed, nil
	default:
		if p, ok := systemProxy(u); ok {
			return p, nil
		}
		return envProxy()(u)
	}
}

// Bypass — чи йти до host напряму: localhost, loopback, приватні мережі, link-local і CGNAT (100.64.0.0/10, Headscale/Tailscale).
func Bypass(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return true
	}
	return cgnat.Contains(ip)
}

// envProxy — проксі зі змінних середовища; читається один раз, як і в http.ProxyFromEnvironment.
var envProxy = sync.OnceValue(func() func(*url.URL) (*url.URL, error) {
	return httpproxy.FromEnvironment().ProxyFunc()
})

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// Install вмикає проксі й тайм-аут очікування відповіді для http.DefaultTransport
// (тобто для всіх клієнтів без власного Transport: завантаження гри, бібліотек, Java, збірок).
//
// http.DefaultTransport мусить лишатися *http.Transport: tailscale (logpolicy) робить
// http.DefaultTransport.(*http.Transport).Clone() без перевірки, і обгортка-RoundTripper валить P2P панікою.
// Тому тайм-аут виставляється полем ResponseHeaderTimeout, а не обгорткою WithTimeout.
func Install() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.Proxy = Func
		applyHeaderTimeout(t)
	}
}

// applyHeaderTimeout переносить налаштування «Чекати відповіді» на ResponseHeaderTimeout транспорту за замовчуванням.
// Запис слова-поля під час роботи запитів безпечний на практиці: Transport читає його лише на початку очікування відповіді.
func applyHeaderTimeout(t *http.Transport) {
	t.ResponseHeaderTimeout = time.Duration(responseTimeout.Load())
}

// JVMArgs — системні властивості Java, щоб гра (вхід, скіни, ресурси) ходила через той самий HTTP-проксі.
// SOCKS гра не отримує: через нього пішли б і з'єднання з ігровими серверами, зокрема p2p.
func JVMArgs() []string {
	st := cur.Load()
	if st.mode != ModeHTTP || st.fixed == nil {
		return nil
	}
	host, port := st.fixed.Hostname(), st.fixed.Port()
	nonProxy := "localhost|127.*|[::1]|10.*|192.168.*|100.*|*.local"
	return []string{
		"-Dhttp.proxyHost=" + host, "-Dhttp.proxyPort=" + port,
		"-Dhttps.proxyHost=" + host, "-Dhttps.proxyPort=" + port,
		"-Dhttp.nonProxyHosts=" + nonProxy,
	}
}
