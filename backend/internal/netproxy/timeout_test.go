package netproxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResponseTimeout(t *testing.T) {
	defer SetResponseTimeout(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow-headers":
			time.Sleep(400 * time.Millisecond)
			io.WriteString(w, "late")
		case "/slow-body":
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			time.Sleep(400 * time.Millisecond) // довге тіло не обмежується тайм-аутом
			io.WriteString(w, "body")
		default:
			io.WriteString(w, "fast")
		}
	}))
	defer srv.Close()
	client := &http.Client{Transport: WithTimeout(&http.Transport{})}
	SetResponseTimeout(150 * time.Millisecond)

	if _, err := client.Get(srv.URL + "/slow-headers"); !errors.Is(err, ErrResponseTimeout) {
		t.Fatalf("повільний сервер не обірвано: %v", err)
	}
	for _, p := range []string{"/fast", "/slow-body"} {
		resp, err := client.Get(srv.URL + p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || len(b) == 0 {
			t.Fatalf("%s: тіло обрізано: %q %v", p, b, err)
		}
	}

	SetResponseTimeout(0)
	if resp, err := client.Get(srv.URL + "/slow-headers"); err != nil {
		t.Fatalf("0 — без обмеження: %v", err)
	} else {
		resp.Body.Close()
	}
}
