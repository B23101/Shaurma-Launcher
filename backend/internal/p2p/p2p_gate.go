// p2p_gate.go — допуск гостей до хоста за квитком вузла (режими доступу friends/accounts/list).
package p2p

import (
	"bufio"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	p2pPreambleMagic = "SHP2P1 "
	p2pPreambleLen   = len(p2pPreambleMagic) + 64 + 1

	p2pTicketTTL         = 24 * time.Hour
	p2pTicketRefreshLead = 60 * time.Second
	p2pTicketRetry       = 30 * time.Second

	gateAdmitOKTTL    = 60 * time.Second
	gateAdmitDenyTTL  = 10 * time.Second
	gateRecheckEvery  = 30 * time.Second
	gateRecheckMargin = 45 * time.Second
)

var (
	reP2PPreamble = regexp.MustCompile(`^SHP2P1 ([a-f0-9]{64})\n$`)
	reP2PTicket   = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// P2PPreamble — що гість пише в тунель перед хендшейком.
func P2PPreamble(ticket string) []byte { return []byte(p2pPreambleMagic + ticket + "\n") }

// readP2PPreamble читає рівно преамбулу (5 с) і повертає квиток.
func readP2PPreamble(c net.Conn) (string, *bufio.Reader, bool) {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer c.SetReadDeadline(time.Time{}) //nolint:errcheck
	r := bufio.NewReaderSize(c, 512)
	buf := make([]byte, p2pPreambleLen)
	n := len(p2pPreambleMagic)
	if _, err := io.ReadFull(r, buf[:n]); err != nil || string(buf[:n]) != p2pPreambleMagic {
		return "", nil, false
	}
	if _, err := io.ReadFull(r, buf[n:]); err != nil {
		return "", nil, false
	}
	m := reP2PPreamble.FindSubmatch(buf)
	if m == nil {
		return "", nil, false
	}
	return string(m[1]), r, true
}

// AdmitFunc питає вузол про квиток (виклик admit від імені хоста).
type AdmitFunc func(ticket string) (AdmitResult, error)

// P2PGate — перевірка квитків на хості (режим доступу != all).
type P2PGate struct {
	Admit AdmitFunc
	Mode  func() string
	now   func() time.Time

	mu       sync.Mutex
	cache    map[string]gateVerdict
	accounts map[string]*gateAccount
}

type gateVerdict struct {
	res   AdmitResult
	until time.Time
}

// gateAccount — підключення одного акаунта й найсвіжіший квиток, яким він проходив.
type gateAccount struct {
	ticket string
	exp    time.Time
	conns  map[net.Conn]struct{}
}

// NewP2PGate створює гейт.
func NewP2PGate(admit AdmitFunc) *P2PGate { return &P2PGate{Admit: admit} }

func (g *P2PGate) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// check — рішення за квитком (з кешем).
func (g *P2PGate) check(ticket string) (AdmitResult, bool) {
	res, ok, _ := g.checkErr(ticket)
	return res, ok
}

// checkErr — рішення за квитком; unavailable=true, якщо сервер квитків не відповів.
func (g *P2PGate) checkErr(ticket string) (res AdmitResult, ok, unavailable bool) {
	now := g.clock()
	g.mu.Lock()
	if v, hit := g.cache[ticket]; hit && now.Before(v.until) {
		g.mu.Unlock()
		return v.res, v.res.OK, false
	}
	g.mu.Unlock()

	res, err := g.Admit(ticket)
	if err != nil {
		return AdmitResult{}, false, true
	}
	ttl := gateAdmitOKTTL
	if !res.OK {
		ttl = gateAdmitDenyTTL
	}
	g.mu.Lock()
	if g.cache == nil || len(g.cache) > 256 {
		g.cache = map[string]gateVerdict{}
	}
	g.cache[ticket] = gateVerdict{res: res, until: now.Add(ttl)}
	g.mu.Unlock()
	return res, res.OK, false
}

// Accept читає преамбулу гостя й питає вузол.
func (g *P2PGate) Accept(c net.Conn) (conn net.Conn, release func(), ok bool) {
	conn, release, ok, _ = g.AcceptReason(c)
	return conn, release, ok
}

// AcceptReason — Accept, що ще й каже, чому відмовлено.
func (g *P2PGate) AcceptReason(c net.Conn) (conn net.Conn, release func(), ok bool, deny RejectReason) {
	ticket, r, pok := readP2PPreamble(c)
	if !pok {
		return nil, nil, false, RejNone
	}
	res, allowed, unavailable := g.checkErr(ticket)
	if !allowed {
		if unavailable {
			return nil, nil, false, RejCheckUnavailable
		}
		mode := ""
		if g.Mode != nil {
			mode = g.Mode()
		}
		return nil, nil, false, rejectForMode(mode)
	}
	return &bufConn{Conn: c, r: r}, g.track(res, ticket, c), true, RejNone
}

func (g *P2PGate) track(res AdmitResult, ticket string, c net.Conn) func() {
	if res.AccountID == "" {
		return func() {}
	}
	id := res.AccountID
	exp := time.UnixMilli(res.ExpiresAt)
	g.mu.Lock()
	if g.accounts == nil {
		g.accounts = map[string]*gateAccount{}
	}
	a := g.accounts[id]
	if a == nil {
		a = &gateAccount{conns: map[net.Conn]struct{}{}}
		g.accounts[id] = a
	}
	if a.ticket == "" || exp.After(a.exp) {
		a.ticket, a.exp = ticket, exp
	}
	a.conns[c] = struct{}{}
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		if cur := g.accounts[id]; cur != nil {
			delete(cur.conns, c)
			if len(cur.conns) == 0 {
				delete(g.accounts, id)
			}
		}
		g.mu.Unlock()
	}
}

// Recheck повторно питає вузол про вже підключених гостей і рве з'єднання тих.
func (g *P2PGate) Recheck() {
	now := g.clock()
	type job struct{ id, ticket string }
	var jobs []job
	g.mu.Lock()
	for id, a := range g.accounts {
		if len(a.conns) > 0 && now.Before(a.exp.Add(-gateRecheckMargin)) {
			jobs = append(jobs, job{id, a.ticket})
		}
	}
	g.mu.Unlock()

	for _, j := range jobs {
		res, err := g.Admit(j.ticket)
		if err != nil || res.OK {
			continue
		}
		g.mu.Lock()
		a := g.accounts[j.id]
		if a == nil || a.ticket != j.ticket {
			g.mu.Unlock()
			continue
		}
		conns := make([]net.Conn, 0, len(a.conns))
		for c := range a.conns {
			conns = append(conns, c)
		}
		delete(g.accounts, j.id)
		delete(g.cache, j.ticket)
		g.mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	}
}

// ticketStore — квитки допуску гостя за адресою кімнати (з відповіді join).
type ticketStore struct {
	mu sync.Mutex
	m  map[string]*guestTicket

	refresh func(address string) error
	alive   func(address string) bool
	stopped func() bool

	ttl, lead, retry time.Duration
}

type guestTicket struct {
	address string
	pre     []byte
	until   time.Time
	timer   *time.Timer
}

func newTicketStore() *ticketStore {
	return &ticketStore{
		m:   map[string]*guestTicket{},
		ttl: p2pTicketTTL, lead: p2pTicketRefreshLead, retry: p2pTicketRetry,
	}
}

func ticketKey(address string) string { return strings.ToLower(strings.TrimSpace(address)) }

// remember зберігає квиток із відповіді join і планує його оновлення.
func (s *ticketStore) remember(address, ticket string, expiresAtMs int64) {
	if s == nil {
		return
	}
	key := ticketKey(address)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.m[key]; old != nil && old.timer != nil {
		old.timer.Stop()
	}
	if !reP2PTicket.MatchString(ticket) {
		delete(s.m, key)
		return
	}
	now := time.Now()
	life := s.ttl
	if expiresAtMs > 0 {
		if d := time.UnixMilli(expiresAtMs).Sub(now); d > 0 && d < life {
			life = d
		}
	}
	t := &guestTicket{address: address, pre: P2PPreamble(ticket), until: now.Add(life)}
	delay := life - s.lead
	if delay < s.retry {
		delay = s.retry
	}
	t.timer = time.AfterFunc(delay, func() { s.refreshOne(key, t) })
	s.m[key] = t
}

// get — преамбула з чинним квитком або nil (немає чи прострочений: краще не слати нічого, ніж чужий формат).
func (s *ticketStore) get(address string) []byte {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.m[ticketKey(address)]; t != nil && time.Now().Before(t.until) {
		return t.pre
	}
	return nil
}

func (s *ticketStore) refreshOne(key string, t *guestTicket) {
	s.mu.Lock()
	cur := s.m[key]
	s.mu.Unlock()
	if cur != t {
		return
	}
	if (s.stopped != nil && s.stopped()) || (s.alive != nil && !s.alive(t.address)) {
		s.mu.Lock()
		if s.m[key] == t {
			delete(s.m, key)
		}
		s.mu.Unlock()
		return
	}
	if s.refresh != nil && s.refresh(t.address) == nil {
		return
	}
	s.mu.Lock()
	if s.m[key] == t {
		t.timer = time.AfterFunc(s.retry, func() { s.refreshOne(key, t) })
	}
	s.mu.Unlock()
}

// stopAll зупиняє оновлення й забуває квитки (зупинка сервісу).
func (s *ticketStore) stopAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	for k, t := range s.m {
		if t.timer != nil {
			t.timer.Stop()
		}
		delete(s.m, k)
	}
	s.mu.Unlock()
}
