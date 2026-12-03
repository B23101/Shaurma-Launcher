package sync

import (
	"errors"
	"net"
	"strings"
)

// NetError — класифікована мережева помилка.
type NetError struct {
	IsNoInternet bool
	Err          error
}

func (e *NetError) Error() string {
	if e.IsNoInternet {
		return "немає з'єднання з інтернетом: " + e.Err.Error()
	}
	return e.Err.Error()
}

func (e *NetError) Unwrap() error { return e.Err }

// classifyNetErr обгортає помилку транспорту й визначає.
func classifyNetErr(err error) error {
	if err == nil {
		return nil
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &NetError{IsNoInternet: true, Err: err}
	}

	var opErr *net.OpError
	if errors.As(err, &opErr) {
		msg := strings.ToLower(opErr.Error())
		if strings.Contains(msg, "network is unreachable") ||
			strings.Contains(msg, "no route to host") ||
			strings.Contains(msg, "connection refused") {
			return &NetError{IsNoInternet: true, Err: err}
		}
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "network is unreachable") ||
		strings.Contains(msg, "no route to host") {
		return &NetError{IsNoInternet: true, Err: err}
	}

	return &NetError{IsNoInternet: false, Err: err}
}

// IsNoInternet — зручний хелпер.
func IsNoInternet(err error) bool {
	var ne *NetError
	if errors.As(err, &ne) {
		return ne.IsNoInternet
	}
	return false
}
