package p2p

import (
	"net/http"
	"net/url"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/neterr"
)

var baseFailure struct {
	sync.RWMutex
	fn func(base string)
}

// SetBaseFailureHandler підключає реакцію на недоступний вузол лобі: після вичерпання повторів
// викликається з адресою цього вузла, щоб наступні запити пішли на інший вузол кластера.
func SetBaseFailureHandler(fn func(base string)) {
	baseFailure.Lock()
	baseFailure.fn = fn
	baseFailure.Unlock()
}

func reportBaseFailure(base string) {
	baseFailure.RLock()
	fn := baseFailure.fn
	baseFailure.RUnlock()
	if fn != nil && base != "" {
		fn(base)
	}
}

const lobbyAttempts = 3

// lobbyTransientStatus — відповіді, після яких безпечно повторити читання (не 429: це свідомий ліміт).
func lobbyTransientStatus(code int) bool {
	return code == http.StatusBadGateway || code == http.StatusServiceUnavailable || code == http.StatusGatewayTimeout
}

// doWithRetry виконує запит до лобі з повторами при тимчасових збоях мережі.
// POST повторюється лише тоді, коли запит ще не міг дійти до сервера (див. neterr.RetrySafe),
// щоб не створити адресу чи кімнату двічі.
func (c *LobbyClient) doWithRetry(req *http.Request) (*http.Response, error) {
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		return c.hc.Do(req)
	}
	idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead
	var resp *http.Response
	var err error
	for i := 0; i < lobbyAttempts; i++ {
		r := req
		if i > 0 {
			r = req.Clone(req.Context())
			if req.GetBody != nil {
				body, gerr := req.GetBody()
				if gerr != nil {
					break
				}
				r.Body = body
			}
		}
		resp, err = c.hc.Do(r)
		last := i == lobbyAttempts-1
		switch {
		case err == nil && !(idempotent && lobbyTransientStatus(resp.StatusCode) && !last):
			return resp, nil
		case err == nil:
			resp.Body.Close()
		case last || req.Context().Err() != nil || !neterr.RetrySafe(req.Method, err):
			reportBaseFailure(baseOf(req.URL))
			return nil, err
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(neterr.Backoff(i, 3*time.Second)):
		}
	}
	return resp, err
}

func baseOf(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
