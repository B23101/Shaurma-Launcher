// Package creds — облікові дані запитів лаунчера до старого worker (CDN).
package creds

import (
	"net/http"
	"sync/atomic"
)

// Заголовки.
const (
	HeaderToken       = "X-Shaurma-Token"
	HeaderEntitlement = "X-Shaurma-Entitlement"
	HeaderClientGen   = "X-Shaurma-Client-Gen"
)

var provider atomic.Pointer[func() string]

// SetEntitlementProvider — джерело токена доступу (access.Manager).
func SetEntitlementProvider(f func() string) {
	if f == nil {
		provider.Store(nil)
		return
	}
	provider.Store(&f)
}

// Entitlement — поточний токен доступу або "".
func Entitlement() string {
	if p := provider.Load(); p != nil {
		return (*p)()
	}
	return ""
}

// Apply ставить облікові дані.
func Apply(h http.Header, legacyToken string) {
	if legacyToken != "" {
		h.Set(HeaderToken, legacyToken)
		return
	}
	h.Set(HeaderClientGen, "2")
	if e := Entitlement(); e != "" {
		h.Set(HeaderEntitlement, e)
	}
}

// Strip прибирає секретні заголовки (редирект на інший хост).
func Strip(h http.Header) {
	h.Del(HeaderToken)
	h.Del(HeaderEntitlement)
}
