package neterr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTransient(t *testing.T) {
	yes := []error{
		io.EOF,
		io.ErrUnexpectedEOF,
		context.DeadlineExceeded,
		errors.New("wsarecv: An existing connection was forcibly closed by the remote host."),
		errors.New("read tcp 1.2.3.4:5: connection reset by peer"),
		errors.New("net/http: TLS handshake timeout"),
	}
	for _, e := range yes {
		if !Transient(e) {
			t.Errorf("%v має бути тимчасовою", e)
		}
	}
	no := []error{nil, context.Canceled, errors.New("x509: certificate has expired"), errors.New("HTTP 403")}
	for _, e := range no {
		if Transient(e) {
			t.Errorf("%v не має бути тимчасовою", e)
		}
	}
}

func TestCleanAndRedactHideSignedURL(t *testing.T) {
	signed := "https://release-assets.githubusercontent.com/x/y?sr=b&spr=https&se=2026-12-05T10%3A45%3A44Z&sig=SECRET"
	err := &url.Error{Op: "Get", URL: signed, Err: errors.New("net/http: TLS handshake timeout")}
	if got := Clean(err).Error(); strings.Contains(got, "SECRET") || strings.Contains(got, "://") {
		t.Fatalf("Clean лишив адресу: %q", got)
	}
	if got := Friendly(err, func(uk, en string) string { return uk }).Error(); strings.Contains(got, "SECRET") {
		t.Fatalf("Friendly показав підпис: %q", got)
	}
	if got := Redact("fail " + signed + " end"); strings.Contains(got, "SECRET") || !strings.Contains(got, "release-assets.githubusercontent.com") {
		t.Fatalf("Redact: %q", got)
	}
}

func TestRetryRetriesOnlyTransient(t *testing.T) {
	calls := 0
	err := Retry(context.Background(), 3, func() error {
		calls++
		if calls < 3 {
			return io.ErrUnexpectedEOF
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	calls = 0
	err = Retry(context.Background(), 3, func() error { calls++; return fmt.Errorf("HTTP 403") })
	if err == nil || calls != 1 {
		t.Fatalf("постійна помилка не повторюється: err=%v calls=%d", err, calls)
	}
}

func TestRetryStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	_ = Retry(ctx, 5, func() error { calls++; return io.EOF })
	if calls != 1 {
		t.Fatalf("після скасування повторів немає, calls=%d", calls)
	}
}

func TestBackoffBounded(t *testing.T) {
	for i := 0; i < 20; i++ {
		if d := Backoff(i, 3*time.Second); d <= 0 || d > 3*time.Second {
			t.Fatalf("backoff(%d)=%v", i, d)
		}
	}
}
