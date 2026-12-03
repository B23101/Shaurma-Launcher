package social

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Регрес: presence-WS зупиняється назавжди на першому not_logged_in.
func TestServiceRevivesStoppedWebSocket(t *testing.T) {
	w := &fakeWorker{
		friends: []string{fr(idFriend, "bob")},
		invites: `[]`,
		privacy: `{"showStatusTo":"friends","showServerTo":"friends","friendRequests":"everyone"}`,
	}
	hs := httptest.NewServer(http.HandlerFunc(w.handler))
	t.Cleanup(hs.Close)
	ws := newWSHarness(t)

	var broken atomic.Bool
	broken.Store(true)
	svc := NewService(Deps{
		Request: func(method, path string, body []byte) (*http.Response, error) {
			req, _ := http.NewRequest(method, hs.URL+path, strings.NewReader(string(body)))
			return http.DefaultClient.Do(req)
		},
		Token: func() (string, error) {
			if broken.Load() {
				return "", ErrNotLoggedIn
			}
			return jwtWith(idMe), nil
		},
		WSURL:           ws.url(),
		Emit:            func(string, any) {},
		PollEvery:       30 * time.Millisecond,
		allowInsecureWS: true,
	})
	t.Cleanup(svc.Stop)
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)
	if c := svc.Snapshot().Conn; c == ConnOnline {
		t.Fatalf("без сесії WS не має бути онлайн: %v", c)
	}

	broken.Store(false)
	waitFor(t, "WS піднявся сам", func() bool { return svc.Snapshot().Conn == ConnOnline })
}

// Регрес: токена при Start не було → Me порожній назавжди, і чати писали «Потрібен вхід».
func TestServiceMeFallsBackToLocalAccount(t *testing.T) {
	ws := newWSHarness(t)
	svc := NewService(Deps{
		Request:         func(string, string, []byte) (*http.Response, error) { return nil, ErrNotConnected },
		Token:           func() (string, error) { return "", ErrNotLoggedIn },
		Me:              func() string { return idMe },
		WSURL:           ws.url(),
		Emit:            func(string, any) {},
		allowInsecureWS: true,
	})
	t.Cleanup(svc.Stop)
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	if got := svc.RemoteSelf(); got != idMe {
		t.Fatalf("Me має братися з локального акаунта, а є %q", got)
	}
	if _, err := svc.ChatHistory(idFriend, 0, 10); err == ErrNotLoggedIn {
		t.Fatal("чат не повинен казати not_logged_in, коли акаунт є локально")
	}
}
