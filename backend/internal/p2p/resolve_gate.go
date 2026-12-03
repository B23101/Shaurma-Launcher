// resolve_gate.go — захист VPS (lobby) від лавини запитів /p2p/join.
package p2p

import (
	"errors"
	"sync"
	"time"
)

type resolveMode int

const (
	resolveFresh resolveMode = iota
	resolvePing
)

const (
	resolvePosTTL    = 3 * time.Second
	resolveCacheSize = 256

	resolvePingMaxFlights = 16
)

// errResolveBusy — забагато паралельних резолвів пінгу; запит до VPS не робився.
var errResolveBusy = errors.New("p2p: забагато одночасних запитів адрес")

type resolveNeg struct {
	err   error
	until time.Time
}

type resolvePos struct {
	info  RoomInfo
	until time.Time
}

type resolveFlight struct {
	done chan struct{}
	info *RoomInfo
	err  error
}

// resolveGate — нульове значення готове до роботи.
type resolveGate struct {
	mu      sync.Mutex
	neg     map[string]resolveNeg
	pos     map[string]resolvePos
	flights map[string]*resolveFlight
	now     func() time.Time
}

func (r *resolveGate) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// do виконує fn для key з урахуванням режиму.
func (r *resolveGate) do(key string, mode resolveMode, negTTL func(error) time.Duration, fn func() (*RoomInfo, error)) (*RoomInfo, error) {
	now := r.clock()
	r.mu.Lock()
	if mode == resolvePing {
		if n, ok := r.neg[key]; ok && now.Before(n.until) {
			r.mu.Unlock()
			return nil, n.err
		}
		if p, ok := r.pos[key]; ok && now.Before(p.until) {
			cp := p.info
			r.mu.Unlock()
			return &cp, nil
		}
	}
	if f, ok := r.flights[key]; ok {
		r.mu.Unlock()
		<-f.done
		if f.err != nil {
			return nil, f.err
		}
		cp := *f.info
		return &cp, nil
	}
	if mode == resolvePing && len(r.flights) >= resolvePingMaxFlights {
		r.mu.Unlock()
		return nil, errResolveBusy
	}
	f := &resolveFlight{done: make(chan struct{})}
	if r.flights == nil {
		r.flights = map[string]*resolveFlight{}
	}
	r.flights[key] = f
	r.mu.Unlock()

	f.info, f.err = safeResolve(fn)

	r.mu.Lock()
	delete(r.flights, key)
	end := r.clock()
	if f.err != nil {
		if ttl := negTTL(f.err); ttl > 0 {
			if r.neg == nil || len(r.neg) > resolveCacheSize {
				r.neg = map[string]resolveNeg{}
			}
			r.neg[key] = resolveNeg{err: f.err, until: end.Add(ttl)}
		}
		delete(r.pos, key)
	} else {
		delete(r.neg, key)
		if r.pos == nil || len(r.pos) > resolveCacheSize {
			r.pos = map[string]resolvePos{}
		}
		r.pos[key] = resolvePos{info: *f.info, until: end.Add(resolvePosTTL)}
	}
	r.mu.Unlock()
	close(f.done)

	if f.err != nil {
		return nil, f.err
	}
	cp := *f.info
	return &cp, nil
}

// forget стирає кеш адреси (гравець гарантовано пробує ще раз).
func (r *resolveGate) forget(key string) {
	r.mu.Lock()
	delete(r.neg, key)
	delete(r.pos, key)
	r.mu.Unlock()
}

var errResolvePanic = errors.New("p2p: збій під час резолву адреси")

// safeResolve — паніка в fn не має лишити запит «в польоті» назавжди.
func safeResolve(fn func() (*RoomInfo, error)) (info *RoomInfo, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			info, err = nil, errResolvePanic
		}
	}()
	return fn()
}
