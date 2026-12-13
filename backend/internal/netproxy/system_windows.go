//go:build windows

package netproxy

import (
	"net"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

// winProxy — ручні налаштування проксі Windows (Параметри → Мережа → Проксі). PAC-скрипти не підтримуються.
type winProxy struct {
	enabled  bool
	servers  map[string]string // схема ("http", "https", "socks" або "" для всіх) → host:port
	override []string
}

var (
	winMu      sync.Mutex
	winCached  winProxy
	winCacheAt time.Time
)

const winCacheTTL = 30 * time.Second

func readWinProxy() winProxy {
	winMu.Lock()
	defer winMu.Unlock()
	if time.Since(winCacheAt) < winCacheTTL {
		return winCached
	}
	winCached = loadWinProxy()
	winCacheAt = time.Now()
	return winCached
}

func loadWinProxy() winProxy {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return winProxy{}
	}
	defer k.Close()
	enable, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enable == 0 {
		return winProxy{}
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil || strings.TrimSpace(server) == "" {
		return winProxy{}
	}
	override, _, _ := k.GetStringValue("ProxyOverride")
	return parseWinProxy(server, override)
}

// parseWinProxy розбирає ProxyServer ("host:port" або "http=h:p;https=h:p;socks=h:p") і ProxyOverride.
func parseWinProxy(server, override string) winProxy {
	wp := winProxy{enabled: true, servers: map[string]string{}}
	for _, part := range strings.Split(server, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if scheme, addr, ok := strings.Cut(part, "="); ok {
			wp.servers[strings.ToLower(strings.TrimSpace(scheme))] = strings.TrimSpace(addr)
		} else {
			wp.servers[""] = part
		}
	}
	for _, o := range strings.Split(override, ";") {
		if o = strings.TrimSpace(strings.ToLower(o)); o != "" {
			wp.override = append(wp.override, o)
		}
	}
	return wp
}

func (wp winProxy) proxyFor(u *url.URL) (*url.URL, bool) {
	if !wp.enabled {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	for _, o := range wp.override {
		if o == "<local>" {
			if !strings.Contains(host, ".") {
				return nil, true
			}
			continue
		}
		if ok, _ := path.Match(o, host); ok {
			return nil, true
		}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "wss" {
		scheme = "https"
	} else if scheme == "ws" {
		scheme = "http"
	}
	if addr, ok := wp.servers[scheme]; ok && addr != "" {
		return winProxyURL("http", addr), true
	}
	if addr, ok := wp.servers[""]; ok && addr != "" {
		return winProxyURL("http", addr), true
	}
	if addr, ok := wp.servers["socks"]; ok && addr != "" {
		return winProxyURL("socks5", addr), true
	}
	return nil, false
}

func winProxyURL(scheme, addr string) *url.URL {
	if strings.Contains(addr, "://") {
		if u, err := url.Parse(addr); err == nil {
			return u
		}
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "80")
	}
	return &url.URL{Scheme: scheme, Host: addr}
}

func systemProxy(u *url.URL) (*url.URL, bool) {
	return readWinProxy().proxyFor(u)
}
