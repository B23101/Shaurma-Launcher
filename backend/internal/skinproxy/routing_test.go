package skinproxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSkinSessionOnlyReachesMojang(t *testing.T) {
	for _, tc := range []struct{ method, path, host, target, body string }{
		{"POST", "/sessionserver/session/minecraft/join", "sessionserver.mojang.com", "/session/minecraft/join", `{"accessToken":"synthetic-session","selectedProfile":"test","serverId":"test"}`},
		{"GET", "/sessionserver/session/minecraft/hasJoined?username=Player&serverId=test", "sessionserver.mojang.com", "/session/minecraft/hasJoined", ""},
		{"POST", "/minecraftservices/player/certificates", "api.minecraftservices.com", "/player/certificates", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			p := &Proxy{port: 12345, upstream: "https://skin-test.invalid/api/yggdrasil"}
			p.client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Scheme != "https" || r.URL.Host != tc.host || r.URL.Path != tc.target {
					t.Fatalf("wrong auth destination: %s", r.URL)
				}
				body, _ := io.ReadAll(r.Body)
				if string(body) != tc.body || r.Method != tc.method {
					t.Fatal("session request was changed")
				}
				if r.Header.Get("Authorization") != "Bearer synthetic-session" {
					t.Fatal("official service lost authorization")
				}
				if tc.method == "GET" && r.URL.Query().Get("serverId") != "test" {
					t.Fatal("session query was lost")
				}
				return &http.Response{StatusCode: 204, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			req := httptest.NewRequest(tc.method, "http://127.0.0.1:12345"+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer synthetic-session")
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			if rec.Code != 204 || calls != 1 {
				t.Fatalf("status=%d calls=%d", rec.Code, calls)
			}
		})
	}
}

func TestSkinSessionDoesNotFollowCredentialRedirect(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		calls := 0
		p := &Proxy{port: 12345, client: &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 || r.URL.Host != "sessionserver.mojang.com" {
				t.Fatal("credentials followed redirect")
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://skin-test.invalid/capture"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}}
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest("POST", "http://127.0.0.1:12345/sessionserver/session/minecraft/join", strings.NewReader(`{"accessToken":"synthetic-session"}`)))
		if rec.Code != 502 || calls != 1 {
			t.Fatalf("redirect %d: status=%d calls=%d", status, rec.Code, calls)
		}
	}
}

func TestSkinProxyRejectsUnknownAndCredentialBodies(t *testing.T) {
	p := &Proxy{port: 12345, client: &http.Client{Transport: testTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("rejected request reached network")
		return nil, errors.New("unexpected network")
	})}}
	for _, path := range []string{"/authserver/authenticate", "/sessionserver/session/minecraft/join/", "/api/profiles/minecraft"} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest("POST", "http://127.0.0.1:12345"+path, strings.NewReader(`{"accessToken":"synthetic-session"}`)))
		if rec.Code != 400 && rec.Code != 404 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}

func TestSkinProxyBatchDoesNotForwardCredentialsOrQuery(t *testing.T) {
	calls := 0
	p := &Proxy{port: 12345, nicks: map[string]string{}, upstream: "https://skin-test.invalid/api/yggdrasil"}
	p.client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" || string(body) != `["Player"]` {
			t.Fatal("profile lookup forwarded extra data")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("[]"))}, nil
	})}
	req := httptest.NewRequest("POST", "http://127.0.0.1:12345/api/profiles/minecraft?accessToken=synthetic-session", strings.NewReader(`["Player"]`))
	req.Header.Set("Authorization", "Bearer synthetic-session")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != 200 || calls != 1 {
		t.Fatalf("status=%d calls=%d", rec.Code, calls)
	}
}

func TestSkinProxyDisabledMojangSkinFallbackKeepsBoundary(t *testing.T) {
	fx := newProxyFixture(t, nil, map[string]string{"Player": "https://textures.minecraft.net/texture/test"})
	fx.p.disableMojangFallback = true
	fx.p.learn("Player")
	getProfile(t, fx.p, OfflineUUID("Player"))
	if fx.mojangHits.Load() != 0 {
		t.Fatal("disabled skin fallback still queried Mojang")
	}
}

func TestSkinSessionMojangFailureNeverFallsBackToShaurma(t *testing.T) {
	calls := 0
	p := &Proxy{port: 12345, upstream: "https://skin-test.invalid/api/yggdrasil"}
	p.client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "sessionserver.mojang.com" {
			t.Fatal("session sent to skin service")
		}
		return nil, errors.New("official service unavailable")
	})}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("POST", "http://127.0.0.1:12345/sessionserver/session/minecraft/join", strings.NewReader(`{"accessToken":"synthetic-session"}`)))
	if rec.Code != 502 || calls != 1 {
		t.Fatalf("status=%d calls=%d", rec.Code, calls)
	}
}
