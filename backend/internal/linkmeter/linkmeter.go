// Package linkmeter міряє зв'язок із сервером Шаурми: пінг, розкид і втрати за останні запити.
package linkmeter

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

// Стани зв'язку.
const (
	Unknown = "unknown" // ще не міряли
	Good    = "good"
	Fair    = "fair" // працює, але з помітною затримкою або розкидом
	Poor    = "poor" // губляться запити або пінг дуже великий
	Down    = "down" // сервер не відповідає
)

const (
	keep    = 30 // стільки останніх вимірів лишається
	timeout = 4 * time.Second

	fairPing, poorPing     = 150, 350 // мс
	fairJitter, poorJitter = 40, 120  // мс
	poorLoss               = 10       // відсотків
)

// Report — зв'язок за останні виміри. Samples — пінги від найдавнішого, -1 — запит загубився.
type Report struct {
	State    string `json:"state"`
	PingMs   int    `json:"pingMs"` // останній вдалий
	JitterMs int    `json:"jitterMs"`
	LossPct  int    `json:"lossPct"`
	Samples  []int  `json:"samples"`
}

// Meter пам'ятає виміри. Нульове значення готове до роботи.
type Meter struct {
	mu      sync.Mutex
	samples []int
	client  *http.Client
}

// Add записує вимір; ms < 0 — відповіді не було.
func (m *Meter) Add(ms int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples = append(m.samples, max(ms, -1))
	if extra := len(m.samples) - keep; extra > 0 {
		m.samples = append([]int(nil), m.samples[extra:]...)
	}
}

// Report рахує підсумок.
func (m *Meter) Report() Report {
	m.mu.Lock()
	samples := append([]int{}, m.samples...)
	m.mu.Unlock()
	out := Report{State: Unknown, Samples: samples}
	if len(samples) == 0 {
		return out
	}
	lost, steps, spread, last := 0, 0, 0, -1
	for _, ms := range samples {
		if ms < 0 {
			lost++
			continue
		}
		if last >= 0 {
			steps++
			spread += max(ms-last, last-ms)
		}
		last = ms
	}
	out.PingMs, out.LossPct = max(last, 0), lost*100/len(samples)
	if steps > 0 {
		out.JitterMs = spread / steps
	}
	n := len(samples)
	switch {
	// Один загублений запит — ще не обрив: каже про нього лише відсоток втрат.
	case last < 0, n > 1 && samples[n-1] < 0 && samples[n-2] < 0:
		out.State = Down
	case out.LossPct >= poorLoss || out.PingMs >= poorPing || out.JitterMs >= poorJitter:
		out.State = Poor
	case lost > 0 || out.PingMs >= fairPing || out.JitterMs >= fairJitter:
		out.State = Fair
	default:
		out.State = Good
	}
	return out
}

// ErrNoServer — адреси сервера ще немає.
var ErrNoServer = errors.New("адреса сервера ще невідома")

// StatusError — сервер відповів, але не так, як здоровий.
type StatusError struct {
	Status int
	Body   []byte
}

func (e *StatusError) Error() string { return fmt.Sprintf("сервер відповів HTTP %d", e.Status) }

// Probe питає base/healthz і записує час відповіді. З'єднання тримається відкритим, тож рахується лише дорога
// запиту туди й назад, без DNS і TLS.
func (m *Meter) Probe(ctx context.Context, base string) error {
	if base == "" {
		m.Add(-1)
		return ErrNoServer
	}
	m.mu.Lock()
	if m.client == nil {
		m.client = &http.Client{Timeout: timeout, Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, MaxIdleConns: 2, IdleConnTimeout: 2 * time.Minute,
			TLSHandshakeTimeout: timeout, ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		}}
	}
	client := m.client
	m.mu.Unlock()

	var sent, answered time.Time
	trace := &httptrace.ClientTrace{
		WroteRequest:         func(httptrace.WroteRequestInfo) { sent = time.Now() },
		GotFirstResponseByte: func() { answered = time.Now() },
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, strings.TrimRight(base, "/")+"/healthz", nil)
	if err != nil {
		m.Add(-1)
		return err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+ping)")
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return err // скасували ми самі: про зв'язок це нічого не каже
		}
		m.Add(-1)
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != http.StatusOK {
		m.Add(-1)
		return &StatusError{Status: resp.StatusCode, Body: body}
	}
	if sent.IsZero() || answered.Before(sent) {
		sent = answered
	}
	m.Add(max(int(answered.Sub(sent).Milliseconds()), 1))
	return nil
}
