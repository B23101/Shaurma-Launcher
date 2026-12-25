package outage

import (
	"crypto/x509"
	"errors"
	"fmt"
	"testing"
)

func TestRequestFailureNamesTheRightSide(t *testing.T) {
	refused := errors.New("dial tcp: connection refused")
	for _, c := range []struct {
		err    error
		online bool
		want   Code
	}{
		{refused, false, Offline},
		{refused, true, Unreachable},
		{fmt.Errorf("get: %w", x509.UnknownAuthorityError{}), true, Untrusted},
	} {
		online = connectivity{probe: func() bool { return c.online }}
		if got := OfRequest(c.err); got != c.want {
			t.Errorf("%v (інтернет %v): %s, очікував %s", c.err, c.online, got, c.want)
		}
	}
}

func TestInternetIsCheckedOncePerOutage(t *testing.T) {
	probes := 0
	online = connectivity{probe: func() bool { probes++; return true }}
	for range 20 {
		OfRequest(errors.New("timeout"))
	}
	if probes != 1 {
		t.Fatalf("інтернет перевірено %d разів", probes)
	}
}

func TestServerFailureCodes(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   Code
		ok     bool
	}{
		{500, `{"error":"server_error","ref":"ABCD2345"}`, Down, true},
		{503, `{"error":"overloaded"}`, Busy, true},
		{503, `{"error":"draining"}`, Maintenance, true},
		{522, `<html>cloudflare</html>`, Down, true},
		{403, `{"error":"forbidden"}`, "", false},
	} {
		if got, ok := OfResponse(c.status, []byte(c.body)); got != c.want || ok != c.ok {
			t.Errorf("%d %s: %q %v", c.status, c.body, got, ok)
		}
	}
}

func TestEveryCodeHasText(t *testing.T) {
	for _, c := range []Code{Offline, Untrusted, Unreachable, Down, Busy, Maintenance} {
		if c.Text() == "" {
			t.Errorf("немає тексту для %s", c)
		}
	}
}
