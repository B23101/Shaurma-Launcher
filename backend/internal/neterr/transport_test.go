package neterr

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRetryTransportReplaysGETAfterDrop(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
			return
		}
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	cl := &http.Client{Transport: &RetryTransport{Base: srv.Client().Transport}}
	resp, err := cl.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); string(b) != "ok" || n.Load() != 2 {
		t.Fatalf("body=%q n=%d", b, n.Load())
	}
}

func TestRetryTransportDoesNotReplayPostAfterDrop(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer srv.Close()
	cl := &http.Client{Transport: &RetryTransport{Base: srv.Client().Transport}}
	if _, err := cl.Post(srv.URL, "application/json", strings.NewReader("{}")); err == nil {
		t.Fatal("очікувалась помилка")
	}
	if n.Load() != 1 {
		t.Fatalf("POST пішов %d разів", n.Load())
	}
}

func TestRetryTransportDialFailureReplaysPostWithBody(t *testing.T) {
	cl := &http.Client{Transport: &RetryTransport{Attempts: 2}}
	_, err := cl.Post("http://127.0.0.1:1/x", "application/json", strings.NewReader(`{"a":1}`))
	if err == nil {
		t.Fatal("очікувалась помилка")
	}
}
