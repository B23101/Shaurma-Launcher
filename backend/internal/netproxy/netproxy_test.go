package netproxy

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func req(t *testing.T, raw string) *http.Request {
	t.Helper()
	r, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBypassLocalAndMesh(t *testing.T) {
	for _, h := range []string{"localhost", "127.0.0.1", "::1", "10.1.2.3", "192.168.0.5", "172.16.3.4", "100.64.0.7", "100.127.255.1", "169.254.1.1", "pc.local"} {
		if !Bypass(h) {
			t.Errorf("%s має йти напряму", h)
		}
	}
	for _, h := range []string{"api.modrinth.com", "8.8.8.8", "100.128.0.1"} {
		if Bypass(h) {
			t.Errorf("%s має йти через проксі", h)
		}
	}
}

func TestFixedProxyModes(t *testing.T) {
	defer Set(Config{Mode: ModeSystem})

	Set(Config{Mode: ModeSOCKS5, Host: "proxy.lan", Port: 1080, User: "u", Password: "p"})
	p, err := Func(req(t, "https://api.modrinth.com/v2"))
	if err != nil || p == nil || p.String() != "socks5://u:p@proxy.lan:1080" {
		t.Fatalf("socks5: %v %v", p, err)
	}
	if p, _ := Func(req(t, "http://100.64.0.2:8080/x")); p != nil {
		t.Fatalf("мережа p2p пішла через проксі: %v", p)
	}
	if len(JVMArgs()) != 0 {
		t.Fatal("SOCKS не має передаватися грі")
	}

	Set(Config{Mode: ModeHTTP, Host: "10.0.0.1", Port: 3128})
	p, _ = Func(req(t, "https://example.com"))
	if p == nil || p.String() != "http://10.0.0.1:3128" {
		t.Fatalf("http: %v", p)
	}
	if args := strings.Join(JVMArgs(), " "); !strings.Contains(args, "-Dhttps.proxyHost=10.0.0.1") || !strings.Contains(args, "-Dhttps.proxyPort=3128") {
		t.Fatalf("JVM-аргументи: %s", args)
	}

	Set(Config{Mode: ModeNone})
	if p, _ := Func(req(t, "https://example.com")); p != nil {
		t.Fatalf("none: %v", p)
	}

	Set(Config{Mode: ModeHTTP, Host: "", Port: 0})
	if p, _ := Func(req(t, "https://example.com")); p != nil {
		t.Fatalf("неповний проксі не має вмикатися: %v", p)
	}
}

func TestValidate(t *testing.T) {
	bad := []Config{
		{Mode: ModeHTTP, Host: "", Port: 80},
		{Mode: ModeHTTP, Host: "http://x", Port: 80},
		{Mode: ModeSOCKS5, Host: "x", Port: 70000},
		{Mode: "ftp"},
	}
	for _, c := range bad {
		if Validate(c) == nil {
			t.Errorf("%+v має бути помилкою", c)
		}
	}
	if Validate(Config{Mode: ModeHTTP, Host: "proxy", Port: 8080}) != nil || Validate(Config{Mode: ModeSystem}) != nil {
		t.Error("коректні налаштування відхилено")
	}
	_ = url.URL{}
}
