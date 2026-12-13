package nodes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Перший запит на вузол обривається посеред з'єднання (як нестабільний Wi-Fi/VPN) — другий має пройти на тому ж вузлі.
func TestDoRetriesSameNodeAfterConnectionDrop(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		io.WriteString(w, "node")
	}))
	defer srv.Close()
	p := &Pool{
		WorkerBase: "https://unused.invalid",
		Headers:    func() http.Header { return http.Header{} },
		HTTP:       srv.Client(),
		nodes:      []Node{{ID: "a", URL: srv.URL, Weight: 100, Roles: []string{"gateway"}}},
		fetched:    time.Now(),
	}
	out, err := get(p, "k")
	if err != nil || out != "node" || hits.Load() != 2 {
		t.Fatalf("out=%q err=%v hits=%d", out, err, hits.Load())
	}
}

// POST, який міг дійти до сервера, повторювати не можна: інакше дубль дії (друг, повідомлення).
func TestDoDoesNotReplayPostAfterDrop(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer srv.Close()
	p := &Pool{
		Headers: func() http.Header { return http.Header{} },
		HTTP:    srv.Client(),
		nodes:   []Node{{ID: "a", URL: srv.URL, Weight: 100, Roles: []string{"gateway"}}},
		fetched: time.Now(),
	}
	_, err := p.Do("k", func(base string) (*http.Request, error) {
		return http.NewRequest("POST", base+"/friends/invite", nil)
	})
	if err == nil {
		t.Fatal("очікувалась помилка")
	}
	if hits.Load() != 1 {
		t.Fatalf("POST після обриву не має повторюватись: hits=%d", hits.Load())
	}
}

// Перше завантаження списку вузлів не вдалося — наступний запит має одразу спробувати ще раз, а не чекати 30 с.
func TestEmptyListIsRefreshedImmediately(t *testing.T) {
	var calls atomic.Int32
	var node *httptest.Server
	node = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "node") }))
	defer node.Close()
	worker := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "boom", http.StatusBadGateway)
			return
		}
		io.WriteString(w, `{"nodes":[{"id":"a","url":"https://`+node.Listener.Addr().String()+`","weight":100,"roles":["gateway"]}]}`)
	}))
	defer worker.Close()
	p := &Pool{WorkerBase: worker.URL, Headers: func() http.Header { return http.Header{} }, HTTP: worker.Client()}
	if err := p.Refresh(); err == nil {
		t.Fatal("перше завантаження мало впасти")
	}
	if got := p.ranked("k"); len(got) != 1 {
		t.Fatalf("список мав завантажитись повторно одразу, а є %d вузлів", len(got))
	}
}
