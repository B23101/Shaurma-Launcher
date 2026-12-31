package linkmeter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReport(t *testing.T) {
	for name, c := range map[string]struct {
		samples []int
		want    string
		ping    int
		loss    int
	}{
		"ще не міряли":               {nil, Unknown, 0, 0},
		"рівний пінг":                {[]int{40, 42, 41, 40}, Good, 40, 0},
		"далекий сервер":             {[]int{180, 182, 181}, Fair, 181, 0},
		"стрибає":                    {[]int{30, 100, 30, 100}, Fair, 100, 0},
		"дуже повільно":              {[]int{400, 410}, Poor, 410, 0},
		"губляться запити":           {[]int{40, -1, 40, 40}, Poor, 40, 25},
		"один загублений — не обрив": {[]int{40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, -1}, Fair, 40, 8},
		"обрив":                      {[]int{40, 40, -1, -1}, Down, 40, 50},
		"жодної відповіді":           {[]int{-1}, Down, 0, 100},
	} {
		var m Meter
		for _, ms := range c.samples {
			m.Add(ms)
		}
		if got := m.Report(); got.State != c.want || got.PingMs != c.ping || got.LossPct != c.loss {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestProbe(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Errorf("шлях %s", r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	var m Meter
	if err := m.Probe(context.Background(), server.URL+"/"); err != nil || m.Report().State != Good {
		t.Fatalf("%v %+v", err, m.Report())
	}
	status = http.StatusBadGateway
	var bad *StatusError
	if err := m.Probe(context.Background(), server.URL); !errors.As(err, &bad) || bad.Status != status {
		t.Errorf("збій сервера: %v", err)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	before := len(m.Report().Samples)
	if err := m.Probe(stopped, server.URL); err == nil || len(m.Report().Samples) != before {
		t.Errorf("скасований запит не рахується: %v", err)
	}
	if err := m.Probe(context.Background(), ""); !errors.Is(err, ErrNoServer) {
		t.Errorf("без адреси: %v", err)
	}
}
