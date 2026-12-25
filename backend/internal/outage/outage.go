// Package outage каже, на чиєму боці збій, коли сервер Шаурми не відповів як слід: у гравця чи в нас.
// Гравець бачить лише код або текст звідси. Сира причина йде в журнал лаунчера.
package outage

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/netstate"
)

// Code — причина збою. Інтерфейс показує для неї текст social.err.<code>.
type Code string

const (
	Offline     Code = "offline"            // у гравця немає інтернету
	Untrusted   Code = "untrusted_network"  // у гравця хтось підміняє сертифікат або збито годинник
	Unreachable Code = "server_unreachable" // інтернет є, а сервер мовчить
	Down        Code = "server_down"        // сервер відповів помилкою
	Busy        Code = "server_busy"        // сервер перевантажений
	Maintenance Code = "server_maintenance" // на сервері технічні роботи
)

var texts = map[Code]string{
	Offline:     "Немає інтернету. Перевірте з'єднання на цьому ПК.",
	Untrusted:   "Захищене з'єднання не встановлено. Перевірте дату й час на цьому ПК, вимкніть VPN або перевірку HTTPS в антивірусі.",
	Unreachable: "Інтернет у вас є, але сервер Шаурми не відповідає. Спробуйте за кілька хвилин.",
	Down:        "На сервері Шаурми сталася помилка, у вас усе гаразд. Спробуйте за хвилину.",
	Busy:        "Сервер Шаурми перевантажений, у вас усе гаразд. Спробуйте за хвилину.",
	Maintenance: "На сервері Шаурми технічні роботи, у вас усе гаразд. Спробуйте за кілька хвилин.",
}

// Text — пояснення для гравця.
func (c Code) Text() string { return texts[c] }

// Network — чи не дійшов запит до сервера: на відміну від решти, його можна повторити одразу.
func (c Code) Network() bool { return c == Offline || c == Unreachable }

const logComponent = "СЕРВЕР"

// OfRequest пояснює, чому запит узагалі не отримав відповіді.
func OfRequest(err error) Code {
	code := Unreachable
	switch {
	case untrusted(err):
		code = Untrusted
	case !online.now():
		code = Offline
	}
	launchlog.Warn(logComponent, "немає відповіді (%s): %v", code, err)
	return code
}

func untrusted(err error) bool {
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	return errors.As(err, &verify) || errors.As(err, &authority) || errors.As(err, &invalid) || errors.As(err, &host)
}

// OfResponse пояснює відповідь 5xx. ok=false — це не збій сервера, а звичайна відмова.
func OfResponse(status int, body []byte) (code Code, ok bool) {
	if status < http.StatusInternalServerError {
		return "", false
	}
	var reply struct {
		Error string `json:"error"`
		Ref   string `json:"ref"`
	}
	_ = json.Unmarshal(body, &reply) // Cloudflare замість лежачого сервера відповідає HTML
	switch reply.Error {
	case "overloaded", "busy":
		code = Busy
	case "draining":
		code = Maintenance
	default:
		code = Down
	}
	launchlog.Warn(logComponent, "відповідь %d (%s), номер події %.16q", status, code, reply.Ref)
	return code, true
}

const (
	probeTimeout = 3 * time.Second
	probeFresh   = 10 * time.Second
)

// connectivity пам'ятає останню перевірку інтернету: під час збою падає багато запитів одразу.
type connectivity struct {
	probe func() bool

	mu   sync.Mutex
	last bool
	at   time.Time
}

var online = connectivity{probe: func() bool {
	return netstate.Online(context.Background(), netstate.DefaultProbes, probeTimeout)
}}

func (c *connectivity) now() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) >= probeFresh {
		c.last, c.at = c.probe(), time.Now()
	}
	return c.last
}
