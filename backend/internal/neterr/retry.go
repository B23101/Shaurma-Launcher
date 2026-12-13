package neterr

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// transientMarkers — уривки текстів помилок, які майже завжди означають тимчасовий збій каналу
// (обрив, скидання з'єднання, нестабільний Wi-Fi/VPN/провайдер), а не помилку самого запиту.
var transientMarkers = []string{
	"connection reset", "forcibly closed", "connection aborted", "broken pipe",
	"unexpected eof", "tls handshake timeout", "i/o timeout", "network is unreachable",
	"no route to host", "server closed idle connection", "goaway", "stream error",
	"temporary failure", "try again", "wsarecv", "wsasend", "use of closed network connection",
	"connection refused", "no such host",
}

// Transient каже, чи варто повторити запит: це збій мережі, а не відмова сервера чи скасування.
func Transient(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if isCertificate(err) || strings.Contains(err.Error(), "x509") {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, m := range transientMarkers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// TransientStatus — HTTP-коди, після яких запит варто повторити.
func TransientStatus(code int) bool {
	return code == 408 || code == 425 || code == 429 || code == 500 || code == 502 || code == 503 || code == 504
}

// Backoff — пауза перед спробою attempt (0 — перед другою): 0.6с, 1.2с, 2.4с… з розкидом, не більше max.
func Backoff(attempt int, max time.Duration) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	d := 600 * time.Millisecond << uint(min(attempt, 6))
	if d > max {
		d = max
	}
	return d/2 + time.Duration(rand.Int63n(int64(d/2)+1))
}

// Sleep чекає d або поки ctx не скасовано.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Retry виконує fn до attempts разів, повторюючи лише тимчасові збої мережі.
func Retry(ctx context.Context, attempts int, fn func() error) error {
	var err error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			if serr := Sleep(ctx, Backoff(i-1, 5*time.Second)); serr != nil {
				return err
			}
		}
		if err = fn(); err == nil || !Transient(err) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

// Clean знімає обгортку *url.Error: у ній повна адреса запиту разом із підписаним query,
// якій не місце в інтерфейсі й логах.
func Clean(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}
	return err
}

var urlRe = regexp.MustCompile(`https?://[^\s"')]+`)

// Redact замінює адреси в тексті на «схема://хост/…», щоб підписані посилання не потрапляли в UI.
func Redact(s string) string {
	return urlRe.ReplaceAllStringFunc(s, func(m string) string {
		u, err := url.Parse(m)
		if err != nil || u.Host == "" {
			return "…"
		}
		return u.Scheme + "://" + u.Host + "/…"
	})
}

// RetrySafe каже, чи можна безпечно повторити запит після помилки err: це тимчасовий збій мережі,
// і запит ідемпотентний (GET/HEAD/OPTIONS) або ще не дійшов до сервера (помилка встановлення з'єднання).
// Так POST не виконається двічі, якщо обрив стався вже після відправки.
func RetrySafe(method string, err error) bool {
	if !Transient(err) {
		return false
	}
	switch strings.ToUpper(method) {
	case "", "GET", "HEAD", "OPTIONS":
		return true
	}
	return beforeSend(err)
}

// beforeSend — помилка сталася до того, як запит міг потрапити на сервер.
func beforeSend(err error) bool {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tls handshake timeout") || strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host")
}
