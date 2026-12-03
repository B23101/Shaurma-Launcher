package p2p

import (
	"net/url"
	"strings"
	"sync/atomic"

	"shaurma-launcher-backend/internal/launchlog"
)

// serverControlURL — адреса Headscale, яку останнім назвав сервер у відповіді /p2p/auth-key.
// Ключ завжди запитується перед підйомом ноди, тож до моменту ts.Up значення вже свіже.
var serverControlURL atomic.Pointer[string]

// rememberServerControlURL приймає лише https-адресу без шляху й облікових даних.
// Порожнє або некоректне значення ігнорується: лишається попереднє або вбудоване.
func rememberServerControlURL(raw string) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		launchlog.Warn(compLobby, "сервер назвав некоректну адресу Headscale %q — лишаю попередню", raw)
		return
	}
	norm := "https://" + u.Host
	if prev := serverControlURL.Load(); prev == nil || *prev != norm {
		launchlog.Info(compLobby, "адреса Headscale від сервера: %s", norm)
	}
	serverControlURL.Store(&norm)
}

// resolveControlURL — адреса від сервера, якщо вона була, інакше fallback.
func resolveControlURL(fallback string) string {
	if p := serverControlURL.Load(); p != nil && *p != "" {
		return *p
	}
	return fallback
}
