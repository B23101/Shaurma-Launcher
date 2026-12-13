//go:build windows

package netproxy

import (
	"net/url"
	"testing"
)

func TestParseWinProxy(t *testing.T) {
	mustURL := func(s string) *url.URL { u, _ := url.Parse(s); return u }

	wp := parseWinProxy("proxy.corp:8080", "<local>;*.corp.lan")
	if p, ok := wp.proxyFor(mustURL("https://api.modrinth.com")); !ok || p.String() != "http://proxy.corp:8080" {
		t.Fatalf("спільний проксі: %v %v", p, ok)
	}
	if p, ok := wp.proxyFor(mustURL("http://intranet/x")); !ok || p != nil {
		t.Fatalf("<local> має йти напряму: %v", p)
	}
	if p, ok := wp.proxyFor(mustURL("https://git.corp.lan")); !ok || p != nil {
		t.Fatalf("виняток *.corp.lan: %v", p)
	}

	wp = parseWinProxy("http=h1:3128;https=h2:3129;socks=s:1080", "")
	if p, _ := wp.proxyFor(mustURL("https://x.com")); p.String() != "http://h2:3129" {
		t.Fatalf("https: %v", p)
	}
	if p, _ := wp.proxyFor(mustURL("ftp://x.com")); p.String() != "socks5://s:1080" {
		t.Fatalf("socks: %v", p)
	}
}
