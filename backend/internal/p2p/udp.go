// udp.go — UDP-тунель для голосових чатів через P2P (галочка в лаунчері).
package p2p

import (
	"errors"
	"net"
	"shaurma-launcher-backend/internal/crashguard"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
)

// udpPeerIdleTimeout — скільки «мовчання» тримаємо UDP-сесію джерела.
const udpPeerIdleTimeout = 30 * time.Second

// udpDatagramSize — більше за типовий MTU не має сенсу (фрагментація тільки зашкодила б голосу).
const udpDatagramSize = 2048

// udpSessionsPerIP — скільки сесій дозволено одному гостю (друга потрібна на час перепідключення).
const udpSessionsPerIP = 2

type udpPeer struct {
	conn net.Conn
	last atomic.Int64 // UnixNano останнього пакета в будь-який бік

	created           time.Time
	outPkts, outBytes atomic.Int64
	inPkts, inBytes   atomic.Int64
	firstOutNano      atomic.Int64
	firstInNano       atomic.Int64
}

// udpRelay — набір «сесій» (по одній на джерело пакетів).
type udpRelay struct {
	mu      sync.Mutex
	peers   map[string]*udpPeer
	history map[string]*UDPPeer // підсумок за IP: сесія могла закритися, але доказ голосу лишається
	closed  bool

	limit     atomic.Int64 // стеля сесій = max-players сервера; 0 = без ліміту (бік гостя)
	limitGate *logGate

	label        string
	writeErrGate *logGate

	totalOut, totalIn atomic.Int64
	totalSessions     atomic.Int64
}

func newUDPRelay() *udpRelay {
	return &udpRelay{peers: make(map[string]*udpPeer), history: make(map[string]*UDPPeer), label: "?", writeErrGate: newLogGate(5 * time.Second), limitGate: newLogGate(10 * time.Second)}
}

// withLabel задає підпис для логів і повертає той самий релей.
func (r *udpRelay) withLabel(label string) *udpRelay {
	r.label = label
	return r
}

// forward пересилає один датаграм від src на ціль.
func (r *udpRelay) forward(pc net.PacketConn, src net.Addr, payload []byte, dial func() (net.Conn, error)) {
	if r.isClosed() {
		return
	}
	key := src.String()

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	peer := r.peers[key]
	r.mu.Unlock()

	if peer == nil {
		if !r.makeRoom(key) {
			if ok, skipped := r.limitGate.allow(); ok {
				launchlog.Warn(compUDP, "[%s] ліміт %d UDP-сесій (max-players) — пакет від %s відкинуто (проковтнуто схожих: %d)", r.label, r.limit.Load(), key, skipped)
			}
			return
		}
		dsw := startWatch()
		conn, err := dial()
		if err != nil {
			launchlog.Error(compUDP, "[%s] не вдалося відкрити сесію для %s (%s): %v", r.label, key, dsw, err)
			return
		}
		peer = &udpPeer{conn: conn, created: time.Now()}
		peer.last.Store(time.Now().UnixNano())
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			_ = conn.Close()
			return
		}
		if existing := r.peers[key]; existing != nil {
			r.mu.Unlock()
			_ = conn.Close()
			peer = existing
		} else {
			r.peers[key] = peer
			r.mu.Unlock()
			r.totalSessions.Add(1)
			launchlog.Info(compUDP, "[%s] нова UDP-сесія для %s: %s → %s (діал %s, сесій тепер: %d)",
				r.label, key, addrOf(conn.LocalAddr()), addrOf(conn.RemoteAddr()), dsw, r.sessionCount())
			{
				_f, _a0, _a1, _a2, _a3 := r.readReplies, pc, src, peer, key
				go func() {
					defer crashguard.Recover("r.readReplies")
					_f(_a0, _a1, _a2, _a3)
				}()
			}
		}
	}

	peer.last.Store(time.Now().UnixNano())
	if _, err := peer.conn.Write(payload); err != nil {
		if ok, skipped := r.writeErrGate.allow(); ok {
			launchlog.Error(compUDP, "[%s] запис у сесію %s: %v (проковтнуто схожих: %d)", r.label, key, err, skipped)
		}
		r.drop(key, peer, "помилка запису: "+err.Error())
		return
	}
	peer.outPkts.Add(1)
	peer.outBytes.Add(int64(len(payload)))
	r.totalOut.Add(1)
	peer.firstOutNano.CompareAndSwap(0, time.Now().UnixNano())
}

// makeRoom вирішує, чи можна відкрити ще одну сесію. Гість, що перепідключився з новим портом,
// витісняє власну найдавнішу сесію, а не займає чуже місце.
func (r *udpRelay) makeRoom(key string) bool {
	limit := int(r.limit.Load())
	if limit <= 0 {
		return true
	}
	ip := ipOf(key)
	var oldKey string
	var old *udpPeer
	same := 0
	r.mu.Lock()
	for k, p := range r.peers {
		if ipOf(k) != ip {
			continue
		}
		same++
		if old == nil || p.last.Load() < old.last.Load() {
			oldKey, old = k, p
		}
	}
	full := len(r.peers) >= limit
	r.mu.Unlock()
	if old != nil && (full || same >= udpSessionsPerIP) {
		r.drop(oldKey, old, "замінена новою сесією того ж гостя")
		return true
	}
	return !full
}

// readReplies читає відповіді з сесії та повертає їх джерелу через pc.
func (r *udpRelay) readReplies(pc net.PacketConn, src net.Addr, peer *udpPeer, key string) {
	buf := make([]byte, udpDatagramSize)
	for {
		_ = peer.conn.SetReadDeadline(time.Now().Add(udpPeerIdleTimeout))
		n, err := peer.conn.Read(buf)
		if err != nil {
			var ne net.Error
			timeout := errors.As(err, &ne) && ne.Timeout()
			// Джерело ще шле пакети — сесію не рвемо, інакше зміниться порт і мод загубить гравця.
			if timeout && time.Since(time.Unix(0, peer.last.Load())) < udpPeerIdleTimeout {
				continue
			}
			reason := "помилка читання: " + err.Error()
			if timeout {
				reason = "тиша " + fmtDur(udpPeerIdleTimeout) + " (простій)"
			}
			r.drop(key, peer, reason)
			return
		}
		if r.isClosed() {
			r.drop(key, peer, "релей закрито")
			return
		}
		peer.last.Store(time.Now().UnixNano())
		peer.inPkts.Add(1)
		peer.inBytes.Add(int64(n))
		r.totalIn.Add(1)
		if peer.firstInNano.CompareAndSwap(0, time.Now().UnixNano()) {
			var after time.Duration
			if f := peer.firstOutNano.Load(); f != 0 {
				after = time.Duration(time.Now().UnixNano() - f)
			}
			launchlog.Info(compUDP, "[%s] ПЕРША відповідь для %s через %s після першого пакета (%d Б) — двосторонній UDP-шлях працює", r.label, key, fmtDur(after), n)
		}
		if _, err := pc.WriteTo(buf[:n], src); err != nil {
			r.drop(key, peer, "помилка відправки джерелу: "+err.Error())
			return
		}
	}
}

func (r *udpRelay) drop(key string, peer *udpPeer, reason string) {
	r.mu.Lock()
	removed := false
	if r.peers[key] == peer {
		delete(r.peers, key)
		removed = true
	}
	left := len(r.peers)
	r.mu.Unlock()
	_ = peer.conn.Close()
	if !removed {
		return
	}
	r.remember(key, peer)
	in, out := peer.inPkts.Load(), peer.outPkts.Load()
	lvl := launchlog.Info
	warn := ""
	if out > 0 && in == 0 {
		lvl = launchlog.Warn
		warn = "  ⚠ відповідей НЕ БУЛО: на тому кінці ніхто не слухає UDP (голосовий мод не запущений / інший порт / файрвол)"
	}
	lvl(compUDP, "[%s] UDP-сесія %s закрита: %s | жила %s | →%d пак/%s ←%d пак/%s | лишилось сесій: %d%s",
		r.label, key, reason, fmtDur(time.Since(peer.created)),
		out, fmtBytes(peer.outBytes.Load()), in, fmtBytes(peer.inBytes.Load()), left, warn)
}

// UDPStats — підсумок роботи UDP-релея для статусу P2P.
type UDPStats struct {
	Sessions int64 `json:"sessions"`
	Active   int   `json:"active"`
	PktsOut  int64 `json:"pktsOut"`
	PktsIn   int64 `json:"pktsIn"`
}

// stats повертає знімок лічильників (безпечно для nil).
func (r *udpRelay) stats() UDPStats {
	if r == nil {
		return UDPStats{}
	}
	return UDPStats{Sessions: r.totalSessions.Load(), Active: r.sessionCount(), PktsOut: r.totalOut.Load(), PktsIn: r.totalIn.Load()}
}

// UDPPeer — одна жива UDP-сесія через тунель (одне джерело пакетів голосу).
type UDPPeer struct {
	Addr      string `json:"addr"`
	IP        string `json:"ip"`
	StartedAt int64  `json:"startedAt"`
	PktsOut   int64  `json:"pktsOut"`
	PktsIn    int64  `json:"pktsIn"`
	BytesOut  int64  `json:"bytesOut"`
	BytesIn   int64  `json:"bytesIn"`
}

// peersList повертає підсумок голосу за кожного гостя (живі сесії + вже закриті).
func (r *udpRelay) peersList() []UDPPeer {
	if r == nil {
		return nil
	}
	byIP := make(map[string]*UDPPeer)
	get := func(ip string) *UDPPeer {
		p := byIP[ip]
		if p == nil {
			p = &UDPPeer{IP: ip, StartedAt: time.Now().UnixMilli()}
			byIP[ip] = p
		}
		return p
	}
	r.mu.Lock()
	for ip, h := range r.history {
		p := get(ip)
		*p = *h
	}
	for addr, peer := range r.peers {
		ip := ipOf(addr)
		p := get(ip)
		p.Addr = addr
		p.PktsOut += peer.outPkts.Load()
		p.PktsIn += peer.inPkts.Load()
		p.BytesOut += peer.outBytes.Load()
		p.BytesIn += peer.inBytes.Load()
		if at := peer.created.UnixMilli(); at < p.StartedAt {
			p.StartedAt = at
		}
	}
	r.mu.Unlock()
	out := make([]UDPPeer, 0, len(byIP))
	for _, p := range byIP {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt < out[j].StartedAt })
	return out
}

// remember додає підсумок закритої сесії до історії голосу цього гостя.
func (r *udpRelay) remember(key string, peer *udpPeer) {
	out, in := peer.outPkts.Load(), peer.inPkts.Load()
	if out == 0 && in == 0 {
		return
	}
	ip := ipOf(key)
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.history[ip]
	if h == nil {
		h = &UDPPeer{IP: ip, Addr: key, StartedAt: peer.created.UnixMilli()}
		r.history[ip] = h
	}
	h.Addr = key
	h.PktsOut += out
	h.PktsIn += in
	h.BytesOut += peer.outBytes.Load()
	h.BytesIn += peer.inBytes.Load()
}

func ipOf(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

func (r *udpRelay) sessionCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.peers)
}

func addrOf(a net.Addr) string {
	if a == nil {
		return "?"
	}
	return a.String()
}

func (r *udpRelay) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// Close закриває всі UDP-сесії (викликається при Stop хостингу/сервісу).
func (r *udpRelay) Close() {
	r.mu.Lock()
	r.closed = true
	peers := r.peers
	r.peers = make(map[string]*udpPeer)
	r.mu.Unlock()
	if len(peers) > 0 {
		launchlog.Debug(compUDP, "[%s] релей закрито, обрізаю %d активних UDP-сесій", r.label, len(peers))
	}
	for key, p := range peers {
		r.remember(key, p)
		_ = p.conn.Close()
	}
}
