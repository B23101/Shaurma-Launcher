package netproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// ErrResponseTimeout — сервер не почав відповідати за час із налаштування «Чекати відповіді».
var ErrResponseTimeout = errors.New("сервер не відповідає")

var responseTimeout atomic.Int64 // наносекунди; 0 — без обмеження

// SetResponseTimeout задає, скільки чекати початку відповіді сервера (налаштування httpTimeoutSec).
func SetResponseTimeout(d time.Duration) {
	if d < 0 {
		d = 0
	}
	responseTimeout.Store(int64(d))
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		applyHeaderTimeout(t)
	}
}

// WithTimeout обгортає власний transport (НЕ http.DefaultTransport — див. Install): якщо сервер не надіслав заголовки відповіді вчасно, запит обривається.
// Тіло відповіді (довге завантаження, веб-сокет) цим не обмежується.
func WithTimeout(base http.RoundTripper) http.RoundTripper {
	if _, ok := base.(*timeoutTransport); ok {
		return base
	}
	return &timeoutTransport{base: base}
}

type timeoutTransport struct {
	base http.RoundTripper
}

func (t *timeoutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	d := time.Duration(responseTimeout.Load())
	if d <= 0 {
		return t.base.RoundTrip(req)
	}
	ctx, cancel := context.WithCancelCause(req.Context())
	var mu sync.Mutex
	done, fired := false, false
	timer := time.AfterFunc(d, func() {
		mu.Lock()
		defer mu.Unlock()
		if !done {
			fired = true
			cancel(ErrResponseTimeout)
		}
	})
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	mu.Lock()
	done = true
	timedOut := fired
	mu.Unlock()
	timer.Stop()

	if timedOut {
		if resp != nil {
			resp.Body.Close()
		}
		cancel(nil)
		return nil, fmt.Errorf("%w за %s: %s", ErrResponseTimeout, d, req.URL.Host)
	}
	if err != nil {
		cancel(nil)
		return nil, err
	}
	// Контекст живе, поки читається тіло; веб-сокети отримують тіло, у яке можна писати.
	if rwc, ok := resp.Body.(io.ReadWriteCloser); ok {
		resp.Body = &cancelRWC{ReadWriteCloser: rwc, cancel: cancel}
	} else {
		resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
	}
	return resp, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelCauseFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel(nil)
	return err
}

type cancelRWC struct {
	io.ReadWriteCloser
	cancel context.CancelCauseFunc
}

func (b *cancelRWC) Close() error {
	err := b.ReadWriteCloser.Close()
	b.cancel(nil)
	return err
}
