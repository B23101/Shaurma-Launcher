package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCheckFailMsgHidesRawURL(t *testing.T) {
	signed := "https://release-assets.githubusercontent.com/a?sr=b&spr=https&se=2026&sig=SECRET&response-content-type=application%2Foctet-stream"
	cb := Callbacks{Lang: "uk"}
	for _, err := range []error{
		&url.Error{Op: "Get", URL: signed, Err: errors.New("net/http: TLS handshake timeout")},
		&url.Error{Op: "Get", URL: signed, Err: io.ErrUnexpectedEOF},
		errors.New("Get \"" + signed + "\": якась інша помилка"),
	} {
		msg := cb.checkFailMsg(err)
		if strings.Contains(msg, "SECRET") || strings.Contains(msg, "response-content-type") {
			t.Fatalf("у повідомленні адреса з підписом: %q", msg)
		}
	}
}

func TestDoWithRetryRecoversFrom5xx(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	resp, err := doWithRetry(context.Background(), srv.Client(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || n.Load() != 3 {
		t.Fatalf("status=%d calls=%d", resp.StatusCode, n.Load())
	}
}

func TestDoWithRetryReturnsLastStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	resp, err := doWithRetry(context.Background(), srv.Client(), req)
	if err != nil || resp.StatusCode != 503 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	resp.Body.Close()
}
