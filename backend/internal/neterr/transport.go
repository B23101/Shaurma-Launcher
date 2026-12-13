package neterr

import (
	"context"
	"net/http"
	"time"
)

// RetryTransport повторює запит, якщо його провалив тимчасовий збій мережі (обрив Wi-Fi/VPN, скидання
// з'єднання, DNS, TLS-handshake) або сервер відповів 502/503/504 на читання. POST повторюється лише
// тоді, коли запит ще не міг дійти до сервера (RetrySafe), щоб не виконати дію двічі.
type RetryTransport struct {
	Base     http.RoundTripper
	Attempts int
}

// RoundTrip реалізує http.RoundTripper.
func (t *RetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	attempts := t.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	replayable := req.Body == nil || req.Body == http.NoBody || req.GetBody != nil
	if !replayable {
		return base.RoundTrip(req)
	}
	read := req.Method == http.MethodGet || req.Method == http.MethodHead || req.Method == http.MethodOptions
	var lastErr error
	for i := 0; i < attempts; i++ {
		r := req
		if i > 0 {
			r = req.Clone(req.Context())
			if req.GetBody != nil {
				body, err := req.GetBody()
				if err != nil {
					return nil, lastErr
				}
				r.Body = body
			}
			if err := sleepCtx(req.Context(), Backoff(i-1, 3*time.Second)); err != nil {
				return nil, lastErr
			}
		}
		resp, err := base.RoundTrip(r)
		last := i == attempts-1
		if err == nil {
			if read && !last && (resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504) {
				resp.Body.Close()
				lastErr = &statusErr{resp.StatusCode}
				continue
			}
			return resp, nil
		}
		lastErr = err
		if last || req.Context().Err() != nil || !RetrySafe(req.Method, err) {
			return nil, err
		}
	}
	return nil, lastErr
}

type statusErr struct{ code int }

func (e *statusErr) Error() string { return "HTTP " + http.StatusText(e.code) }

func sleepCtx(ctx context.Context, d time.Duration) error { return Sleep(ctx, d) }
