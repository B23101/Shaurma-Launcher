// guest.go — сторона Guest у схемі «розумного маршрутизатора».
package p2p

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"shaurma-launcher-backend/internal/crashguard"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/launchlog"

	"tailscale.com/tsnet"
)

const guestExternalAddr = "127.0.0.2:25565"

// guestExternalIP — IP зовнішнього входу.
const guestExternalIP = "127.0.0.2"

// roomIdleTimeout — скільки кімната живе без жодного активного з'єднання.
const roomIdleTimeout = 5 * time.Minute

// nodeRetryAfter — якщо спільна гостьова нода не піднялась, не битимемо Headscale на кожному пакеті.
const nodeRetryAfter = 30 * time.Second

// GuestService — фоновий слухач гостьової сторони.
type GuestService struct {
	cfg GuestConfig

	tickets    sync.Map
	p2pTickets *ticketStore
	resolver   resolveGate

	mu       sync.Mutex
	listener net.Listener
	closed   chan struct{}
	stopOnce sync.Once

	nodeMu    sync.Mutex
	node      *tsnet.Server
	nodeDir   string
	nodeErr   error
	nodeErrAt time.Time
	nodeStop  func()

	dialFails     atomic.Int32
	lastNodeReset atomic.Int64

	pool *localIPPool

	createMu sync.Mutex

	roomsMu sync.Mutex
	rooms   map[string]*guestRoom

	udpMu      sync.Mutex
	udpEnabled bool

	udpInMu sync.Mutex
	udpIn   map[int]*udpInbound

	roomMu   sync.Mutex
	lastRoom *RoomInfo
}

// udpInbound — один UDP-сокет 127.0.0.2:<port>.
type udpInbound struct {
	port int
	pc   net.PacketConn

	mu      sync.Mutex
	bySrc   map[string]*guestRoom
	current *guestRoom

	localTarget string
	localRelay  *udpRelay
	localSrc    map[string]bool
	preferLocal bool

	dropGate *logGate
}

// udpNoTunnelGate — ліміт логів «хост не публікує UDP-тунель» на рівні пакета.
var udpNoTunnelGate = newLogGate(10 * time.Second)

// guestRoom — одна конкретна P2P-адреса (кімната), до якої гість підключився.
type guestRoom struct {
	address   string
	localIP   string
	tcpPort   string
	listener  net.Listener
	closed    chan struct{}
	closeOnce sync.Once

	mu         sync.Mutex
	active     int
	lastActive time.Time
	roomInfo   RoomInfo
	dialErr    error // чому не вийшов останній тунель до хоста; nil — вийшов

	udpMu      sync.Mutex
	udpRelay   *udpRelay
	tunnelPort int
}

func (r *guestRoom) touch() {
	r.mu.Lock()
	r.lastActive = time.Now()
	r.mu.Unlock()
}

func (r *guestRoom) setRoomInfo(info RoomInfo) {
	r.mu.Lock()
	r.roomInfo = info
	r.mu.Unlock()
}

func (r *guestRoom) getRoomInfo() RoomInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.roomInfo
}

func (r *guestRoom) setTunnelErr(err error) {
	r.mu.Lock()
	r.dialErr = err
	r.mu.Unlock()
}

func (r *guestRoom) tunnelErr() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dialErr
}

func (r *guestRoom) connOpened() {
	r.mu.Lock()
	r.active++
	r.lastActive = time.Now()
	r.mu.Unlock()
}

func (r *guestRoom) connClosed() {
	r.mu.Lock()
	if r.active > 0 {
		r.active--
	}
	r.lastActive = time.Now()
	r.mu.Unlock()
}

func (r *guestRoom) idleFor() (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Since(r.lastActive), r.active == 0
}

// GuestConfig — параметри для NewGuestService.
type GuestConfig struct {
	StateDir     string
	ControlURL   string
	PlaySuffix   string
	LobbyBaseURL string
	// LobbyBaseFunc — актуальна база лобі на момент запиту (пул VPS може завантажитись уже після старту).
	// Якщо задано — має пріоритет над LobbyBaseURL.
	LobbyBaseFunc func() string
	LobbyToken    string
	LobbyAuth     AuthFunc

	AuthKeyFunc func(ctx context.Context) (string, error)

	LocalHostPort func(subdomain string) (string, bool)

	LocalHostUDPPort func(subdomain string) (string, bool)

	// Joins — журнал входів; nil — не вести.
	Joins *joinLog
}

// lobbyBase — поточна база лобі: функція (якщо задана) має пріоритет над рядком,
// зафіксованим при створенні конфігу.
func (c GuestConfig) lobbyBase() string {
	if c.LobbyBaseFunc != nil {
		if b := c.LobbyBaseFunc(); b != "" {
			return b
		}
	}
	return c.LobbyBaseURL
}

// NewGuestService створює сервіс, ще нічого мережевого не роблячи.
func NewGuestService(cfg GuestConfig) *GuestService {
	g := &GuestService{
		cfg:    cfg,
		closed: make(chan struct{}),
		pool:   newLocalIPPool(),
		rooms:  make(map[string]*guestRoom),
		udpIn:  make(map[int]*udpInbound),
	}
	g.p2pTickets = newTicketStore()
	g.p2pTickets.refresh = func(address string) error {
		_, err := g.resolveHost(address, "tk")
		return err
	}
	g.p2pTickets.alive = func(address string) bool {
		_, ok := g.existingRoom(address)
		return ok
	}
	g.p2pTickets.stopped = func() bool {
		select {
		case <-g.closed:
			return true
		default:
			return false
		}
	}
	return g
}

// ActiveRoomCount — скільки P2P-кімнат гість тримає відкритими просто зараз (для показу "2/3" у статусі UI).
func (g *GuestService) ActiveRoomCount() int { return g.pool.count() }

// hasLiveConns — чи є зараз з'єднання хоч в одній кімнаті (порожня кімната ще живе roomIdleTimeout).
func (g *GuestService) hasLiveConns() bool {
	g.roomsMu.Lock()
	defer g.roomsMu.Unlock()
	for _, r := range g.rooms {
		if _, idle := r.idleFor(); !idle {
			return true
		}
	}
	return false
}

// Start піднімає єдиний зовнішній TCP-listener на guestExternalAddr.
func (g *GuestService) Start() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.listener != nil {
		return nil
	}
	logP2PEnvironment(g.cfg.ControlURL, g.cfg.lobbyBase(), g.cfg.PlaySuffix)
	ln, err := net.Listen("tcp", guestExternalAddr)
	if err != nil {
		launchlog.Error(compGuest, "СТАРТ гостьового входу %s ПРОВАЛЕНО: %v  ⇒ %s", guestExternalAddr, err, explainListenErr(guestExternalAddr, err))
		return fmt.Errorf("p2p: не вдалося слухати %s (порт зайнятий іншим процесом?): %w", guestExternalAddr, err)
	}
	g.listener = ln
	{
		_f, _a0 := g.acceptLoop, ln
		go func() {
			defer crashguard.Recover("g.acceptLoop")
			_f(_a0)
		}()
	}
	{
		_f := g.janitorLoop
		go func() {
			defer crashguard.Recover("g.janitorLoop")
			_f()
		}()
	}
	launchlog.Info(compGuest, "гостьовий вхід слухає на %s (play=*.%s, макс. кімнат %d, idle-таймаут кімнати %s)",
		guestExternalAddr, g.cfg.PlaySuffix, MaxConcurrentRooms, roomIdleTimeout)
	return nil
}

func (g *GuestService) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-g.closed:
				return
			default:
				launchlog.Error(compGuest, "accept на %s: %v (вхід більше не приймає з'єднань!)", guestExternalAddr, err)
				return
			}
		}
		{
			_f, _a0 := g.routeConn, conn
			go func() {
				defer crashguard.Recover("g.routeConn")
				_f(_a0)
			}()
		}
	}
}

// routeConn — «розумний маршрутизатор».
func (g *GuestService) routeConn(conn net.Conn) {
	defer conn.Close()
	cid := newTraceID("g")
	sw := startWatch()
	launchlog.Debug(compGuest, "[%s] ← вхідне з'єднання від %s", cid, conn.RemoteAddr())
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

	br := bufio.NewReader(conn)
	hs, err := ReadHandshake(br)
	if err != nil {
		launchlog.Debug(compGuest, "[%s] не Minecraft handshake з %s (%s): %v", cid, conn.RemoteAddr(), sw, err)
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	tuneConn(conn)
	conn = &bufConn{Conn: conn, r: br}
	launchlog.Debug(compGuest, "[%s] handshake за %s: протокол=%d адреса=%q порт=%d стан=%s (%d Б)",
		cid, sw, hs.ProtocolVersion, hs.ServerAddress, hs.ServerPort, nextStateName(hs.NextState), len(hs.Raw))

	address, err := hs.Address(g.cfg.PlaySuffix)
	if err != nil {
		launchlog.Error(compGuest, "[%s] домен із handshake не розпізнано: %v  ⇒ гравець ввів адресу не у форматі <адреса>.%s", cid, err, g.cfg.PlaySuffix)
		g.rejectClient(conn, hs, RejBadAddress, cid, false)
		if hs.NextState != 1 {
			g.cfg.Joins.begin(cid, hs.ServerAddress).fail(RejBadAddress, err.Error())
		}
		return
	}

	if port, ok := g.localHostPort(address); ok {
		launchlog.Info(compGuest, "[%s] %s: адресу хостить ЦЕЙ ЖЕ лаунчер → пряме проксі на 127.0.0.1:%s (стан=%s)", cid, address, port, nextStateName(hs.NextState))
		if hs.NextState != 1 {
			g.ensureLocalUDP(address, cid)
		}
		g.routeLocal(conn, hs, address, port, cid)
		return
	}

	if hs.NextState == 1 {
		launchlog.Debug(compGuest, "[%s] %s: статус (пінг списку серверів), слот кімнати не займаю", cid, address)
		g.routeStatus(conn, hs, address, cid)
		return
	}
	launchlog.Info(compGuest, "[%s] %s: ВХІД У ГРУ (стан=%s, протокол=%d) від %s", cid, address, nextStateName(hs.NextState), hs.ProtocolVersion, conn.RemoteAddr())
	g.routeLogin(conn, hs, address, cid)
}

func nextStateName(n int64) string {
	switch n {
	case 1:
		return "1(status)"
	case 2:
		return "2(login)"
	case 3:
		return "3(transfer)"
	}
	return fmt.Sprintf("%d(?)", n)
}

// localHostPort звертається до колбеку API: чи хостить цю адресу цей же лаунчер (тоді — локальний порт гри).
func (g *GuestService) localHostPort(address string) (string, bool) {
	if g.cfg.LocalHostPort == nil {
		return "", false
	}
	return g.cfg.LocalHostPort(address)
}

// routeLocal — пряме проксі на локальну гру (без tsnet).
func (g *GuestService) routeLocal(conn net.Conn, hs Handshake, address, port, cid string) {
	dsw := startWatch()
	local, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 5*time.Second)
	var try *joinTry
	if hs.NextState != 1 {
		try = g.cfg.Joins.begin(cid, address)
	}
	if err != nil {
		launchlog.Warn(compGuest, "[%s] локальна гра на 127.0.0.1:%s недоступна (%s): %v  ⇒ світ/сервер хоста на цьому ПК не запущений", cid, port, dsw, err)
		g.rejectClient(conn, hs, RejGameNotRunning, cid, false)
		try.fail(RejGameNotRunning, "сервер на цьому ж ПК, порт "+port+": "+explainLocalDial(err))
		return
	}
	try.ok(true)
	defer local.Close()
	if _, err := local.Write(hs.Raw); err != nil {
		launchlog.Warn(compGuest, "[%s] локальний replay handshake: %v", cid, err)
		return
	}
	stats := pipeBothStats(conn, local)
	launchlog.Info(compGuest, "[%s] локальна сесія завершена: %s", cid, stats.describe("клієнт", "гра"))
}

// routeLogin — гравець реально заходить у гру.
func (g *GuestService) routeLogin(conn net.Conn, hs Handshake, address, cid string) {
	try := g.cfg.Joins.begin(cid, address)
	room, err := g.roomFor(address, cid)
	if err != nil {
		launchlog.Error(compGuest, "[%s] %s: %v", cid, address, err)
		g.rejectClient(conn, hs, g.reasonFor(err), cid, false)
		try.fail(g.reasonFor(err), err.Error(), explainJoinErr(err))
		return
	}

	dsw := startWatch()
	local, err := net.DialTimeout("tcp", net.JoinHostPort(room.localIP, room.tcpPort), 5*time.Second)
	if err != nil {
		launchlog.Error(compGuest, "[%s] внутрішній маршрут %s (%s:%s) недоступний (%s): %v  ⇒ кімнату скинуто, наступний вхід створить її наново", cid, address, room.localIP, room.tcpPort, dsw, err)
		g.evictRoom(room)
		g.rejectClient(conn, hs, RejInternal, cid, false)
		try.fail(RejInternal, "внутрішній маршрут лаунчера недоступний: "+err.Error())
		return
	}
	defer local.Close()
	tuneConn(local)

	room.connOpened()
	defer room.connClosed()

	if _, err := local.Write(withPreamble(g.preambleFor(address), hs.Raw)); err != nil {
		launchlog.Error(compGuest, "[%s] replay handshake у внутрішній маршрут %s: %v", cid, address, err)
		g.rejectClient(conn, hs, RejInternal, cid, false)
		try.fail(RejInternal, "внутрішній маршрут лаунчера обірвався: "+err.Error())
		return
	}
	sniff := newRejectSniffConn(local, func(r RejectReason) {
		sent := writeReject(conn, hs.ProtocolVersion, hs.NextState, r, false)
		launchlog.Info(compGuest, "[%s] %s: хост не пустив: %s (надіслано=%v)", cid, address, RejectKey(r), sent)
		if tunnel := room.tunnelErr(); r == RejHostNoResponse && tunnel != nil {
			try.fail(r, tunnel.Error(), explainDialErr(tunnel))
		} else {
			try.fail(r)
		}
	})
	sniff.onAccept = func() { try.ok(false) }
	stats := pipeBothStats(conn, sniff)
	try.fail(RejHostNoResponse, "з'єднання закрито раніше, ніж сервер щось відповів") // лише якщо підсумку ще немає
	lvl := launchlog.Info
	extra := ""
	if sniff.Rejected() {
		extra = "  ⇒ гравцеві показано причину відмови"
	} else if stats.BtoA == 0 {
		lvl = launchlog.Warn
		extra = "  ⚠ від хоста НЕ прийшло жодного байта — дивіться рядки [t…] про тунель до хоста"
	}
	lvl(compGuest, "[%s] %s: сесія завершена: %s%s", cid, address, stats.describe("клієнт", "кімната"), extra)
}

// routeStatus — оновлення списку серверів (ping).
func (g *GuestService) routeStatus(conn net.Conn, hs Handshake, address, cid string) {
	sw := startWatch()
	if room, ok := g.existingRoom(address); ok {
		local, err := net.DialTimeout("tcp", net.JoinHostPort(room.localIP, room.tcpPort), 3*time.Second)
		if err != nil {
			launchlog.Debug(compGuest, "[%s] статус %s: внутрішній маршрут недоступний: %v", cid, address, err)
			g.evictRoom(room)
			g.rejectClient(conn, hs, RejHostNoResponse, cid, false)
			return
		}
		defer local.Close()
		room.connOpened()
		defer room.connClosed()
		g.statusTransit(conn, hs, local, address, cid)
		launchlog.Debug(compGuest, "[%s] статус %s через існуючу кімнату за %s", cid, address, sw)
		return
	}

	host, err := g.resolveHostPing(address, cid)
	if err != nil {
		reason := g.reasonFor(err)
		launchlog.Debug(compGuest, "[%s] статус %s: %v  ⇒ %s", cid, address, err, explainLobbyErr(err))
		g.rejectClient(conn, hs, reason, cid, false)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	upstream, err := g.dialHost(ctx, host, cid)
	if err != nil {
		launchlog.Debug(compGuest, "[%s] статус %s: діал хоста не вдався: %v", cid, address, err)
		g.rejectClient(conn, hs, g.reasonFor(err), cid, false)
		return
	}
	defer upstream.Close()
	g.statusTransit(conn, hs, upstream, address, cid)
	launchlog.Debug(compGuest, "[%s] статус %s транзитом до хоста за %s", cid, address, sw)
}

// existingRoom повертає вже підняту кімнату для адреси, якщо вона є.
func (g *GuestService) existingRoom(address string) (*guestRoom, bool) {
	g.roomsMu.Lock()
	defer g.roomsMu.Unlock()
	r, ok := g.rooms[address]
	return r, ok
}

// roomFor повертає вже підняту кімнату для цієї адреси.
func (g *GuestService) roomFor(address, cid string) (*guestRoom, error) {
	if r, ok := g.existingRoom(address); ok {
		r.touch()
		launchlog.Debug(compGuest, "[%s] кімната %s вже піднята (%s:%s) — перевикористовую", cid, address, r.localIP, r.tcpPort)
		return r, nil
	}

	g.createMu.Lock()
	defer g.createMu.Unlock()

	if r, ok := g.existingRoom(address); ok {
		r.touch()
		launchlog.Debug(compGuest, "[%s] кімнату %s тим часом підняло інше з'єднання — перевикористовую", cid, address)
		return r, nil
	}

	csw := startWatch()
	launchlog.Info(compGuest, "[%s] створюю кімнату %s (зайнято слотів %d/%d)", cid, address, g.pool.count(), MaxConcurrentRooms)

	localIP, err := g.pool.acquire(address)
	if err != nil {
		launchlog.Error(compGuest, "[%s] немає вільного слота для %s: %v  ⇒ уже відкрито %d/%d P2P-кімнат; слот звільниться, коли одна простоїть %s без з'єднань", cid, address, err, g.pool.count(), MaxConcurrentRooms, roomIdleTimeout)
		return nil, err
	}
	launchlog.Debug(compGuest, "[%s] кімнаті %s виділено внутрішню адресу %s", cid, address, localIP)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	nsw := startWatch()
	if _, err := g.ensureNode(ctx); err != nil {
		g.pool.release(address)
		launchlog.Error(compGuest, "[%s] гостьова нода недоступна (%s): %v  ⇒ %s", cid, nsw, err, explainNodeErr(err))
		return nil, withReason(RejNetworkDown, fmt.Errorf("не вдалося підняти мережу: %w", err))
	}
	launchlog.Debug(compGuest, "[%s] гостьова нода готова за %s", cid, nsw)

	roomInfo, err := g.resolveHostJoin(address, cid)
	if err != nil {
		g.pool.release(address)
		return nil, err
	}

	tcpPort := roomInfo.HostPort
	if p, perr := strconv.Atoi(tcpPort); perr != nil || p < 1 || p > 65535 {
		g.pool.release(address)
		launchlog.Error(compGuest, "[%s] хост %s опублікував некоректний TCP-порт %q", cid, address, roomInfo.HostPort)
		return nil, fmt.Errorf("хост %s опублікував некоректний TCP-порт %q", address, roomInfo.HostPort)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(localIP, tcpPort))
	if err != nil {
		g.pool.release(address)
		launchlog.Error(compGuest, "[%s] не вдалося слухати %s:%s: %v  ⇒ %s", cid, localIP, tcpPort, err, explainListenErr(net.JoinHostPort(localIP, tcpPort), err))
		return nil, fmt.Errorf("не вдалося слухати на %s:%s: %w", localIP, tcpPort, err)
	}

	r := &guestRoom{
		address:    address,
		localIP:    localIP,
		tcpPort:    tcpPort,
		listener:   ln,
		closed:     make(chan struct{}),
		lastActive: time.Now(),
		roomInfo:   *roomInfo,
	}

	g.roomsMu.Lock()
	g.rooms[address] = r
	g.roomsMu.Unlock()

	g.setLastRoom(r, *roomInfo)

	{
		_f, _a0, _a1 := g.roomAcceptLoop, r, *roomInfo
		go func() {
			defer crashguard.Recover("g.roomAcceptLoop")
			_f(_a0, _a1)
		}()
	}
	launchlog.Info(compGuest, "[%s] ✔ кімната %s ГОТОВА за %s: внутрішній %s:%s → хост %s:%s (udp=%q)",
		cid, address, csw, localIP, tcpPort, roomInfo.HostTailscaleIP, roomInfo.HostPort, roomInfo.UDPPort)
	return r, nil
}

// resolveHostOnce — один справжній запит до lobby.
func (g *GuestService) resolveHostOnce(address, tag string) (*RoomInfo, error) {
	client := NewLobbyClient(g.cfg.lobbyBase(), g.cfg.LobbyToken).WithAuth(g.cfg.LobbyAuth)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	sw := startWatch()
	roomInfo, err := client.JoinAddress(ctx, address)
	if err != nil {
		reason := g.reasonForResolveErr(err)
		launchlog.Warn(compGuest, "[%s] резолв %s НЕ вдався за %s: %v  ⇒ %s | гравцеві буде показано: %s", tag, address, sw, err, explainLobbyErr(err), RejectKey(reason))
		return nil, withReason(reason, fmt.Errorf("адресу не знайдено: %w", err))
	}
	roomInfo.Subdomain = address
	g.p2pTickets.remember(address, roomInfo.Ticket, roomInfo.TicketExpiresAt)
	launchlog.Debug(compGuest, "[%s] резолв %s → хост %s:%s udp=%q за %s", tag, address, roomInfo.HostTailscaleIP, roomInfo.HostPort, roomInfo.UDPPort, sw)
	return &roomInfo, nil
}

// roomAcceptLoop приймає з'єднання на внутрішньому listener'і кімнати.
func (g *GuestService) roomAcceptLoop(r *guestRoom, roomInfo RoomInfo) {
	for {
		conn, err := r.listener.Accept()
		if err != nil {
			select {
			case <-r.closed:
				return
			default:
				launchlog.Error(compGuest, "внутрішній accept %s: %v (кімната більше не приймає з'єднань!) ⇒ скидаю її, наступний вхід створить наново", r.address, err)
				g.evictRoom(r)
				return
			}
		}
		{
			_f, _a0, _a1 := g.tunnelToHost, conn, r
			go func() {
				defer crashguard.Recover("g.tunnelToHost")
				_f(_a0, _a1)
			}()
		}
	}
}

// tunnelToHost тунелює одне з'єднання до Host.
func (g *GuestService) tunnelToHost(conn net.Conn, r *guestRoom) {
	defer conn.Close()
	r.touch()
	tid := newTraceID("t")
	sw := startWatch()

	prev := r.getRoomInfo()
	roomInfo := prev
	if fresh, err := g.resolveHost(r.address, tid); err == nil {
		if fresh.HostTailscaleIP != prev.HostTailscaleIP || fresh.HostPort != prev.HostPort || fresh.UDPPort != prev.UDPPort {
			launchlog.Warn(compGuest, "[%s] адреса хоста %s ЗМІНИЛАСЬ: %s:%s(udp %q) → %s:%s(udp %q) — хост перезапускав P2P; стара закешована адреса була б мертвою",
				tid, r.address, prev.HostTailscaleIP, prev.HostPort, prev.UDPPort, fresh.HostTailscaleIP, fresh.HostPort, fresh.UDPPort)
		}
		roomInfo = *fresh
		r.setRoomInfo(*fresh)
		g.setLastRoom(r, *fresh)
	} else {
		launchlog.Warn(compGuest, "[%s] оновлення адреси хоста %s не вдалось, використовую останню відому %s:%s: %v", tid, r.address, prev.HostTailscaleIP, prev.HostPort, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	dsw := startWatch()
	upstream, err := g.dialHost(ctx, &roomInfo, tid)
	if err != nil {
		launchlog.Error(compGuest, "[%s] не вдалося з'єднатись з хостом %s (%s:%s) за %s (разом %s): %v  ⇒ %s",
			tid, r.address, roomInfo.HostTailscaleIP, roomInfo.HostPort, dsw, sw, err, explainDialErr(err))
		r.setTunnelErr(err)
		g.noteDialResult(false, tid)
		return
	}
	r.setTunnelErr(nil)
	g.noteDialResult(true, tid)
	defer upstream.Close()
	launchlog.Info(compGuest, "[%s] ✓ тунель до хоста %s встановлено за %s (діал %s): %s → %s",
		tid, r.address, sw, dsw, addrOf(upstream.LocalAddr()), addrOf(upstream.RemoteAddr()))

	stats := pipeBothStats(conn, upstream)
	lvl := launchlog.Info
	extra := ""
	if stats.BtoA == 0 {
		lvl = launchlog.Warn
		extra = "  ⚠ хост (tsnet) НЕ відповів жодним байтом — перевірте, чи у хоста запущена гра на опублікованому порту"
	}
	lvl(compGuest, "[%s] тунель %s закрито: %s%s", tid, r.address, stats.describe("клієнт", "хост"), extra)
}

// dialHost відкриває TCP-з'єднання до хоста через спільну гостьову ноду.
func (g *GuestService) dialHost(ctx context.Context, roomInfo *RoomInfo, tag string) (net.Conn, error) {
	ts, err := g.ensureNode(ctx)
	if err != nil {
		launchlog.Error(compGuest, "[%s] діал хоста: гостьова нода недоступна: %v  ⇒ %s", tag, err, explainNodeErr(err))
		return nil, withReason(RejNetworkDown, err)
	}
	hostAddr := net.JoinHostPort(roomInfo.HostTailscaleIP, roomInfo.HostPort)
	launchlog.Debug(compGuest, "[%s] діал tsnet tcp %s …", tag, hostAddr)
	conn, err := ts.Dial(ctx, "tcp", hostAddr)
	if err != nil {
		{
			hostIP, hostPort, room, dialErr := roomInfo.HostTailscaleIP, roomInfo.HostPort, roomInfo.Subdomain, err
			go func() {
				defer crashguard.Recover("diagDialFailure")
				g.cfg.Joins.explain(room, diagDialFailure("guest", tag, ts, hostIP, hostPort, dialErr))
			}()
		}
		return nil, withReason(RejHostNoResponse, err)
	}
	warmDirectPath(ts, roomInfo.HostTailscaleIP, tag)
	return conn, nil
}

// focusIPs — tailnet-адреси хостів усіх активних кімнат (для логу пірів).
func (g *GuestService) focusIPs() []string {
	g.roomsMu.Lock()
	rooms := make([]*guestRoom, 0, len(g.rooms))
	for _, r := range g.rooms {
		rooms = append(rooms, r)
	}
	g.roomsMu.Unlock()
	var out []string
	for _, r := range rooms {
		if ip := r.getRoomInfo().HostTailscaleIP; ip != "" {
			out = append(out, ip)
		}
	}
	return out
}

// ensureNode повертає спільну гостьову tsnet-ноду, піднімаючи її лінько при першому використанні.
func (g *GuestService) ensureNode(ctx context.Context) (*tsnet.Server, error) {
	g.nodeMu.Lock()
	defer g.nodeMu.Unlock()

	if g.node != nil {
		return g.node, nil
	}
	if g.nodeErr != nil && time.Since(g.nodeErrAt) < nodeRetryAfter {
		launchlog.Debug(compGuest, "гостьова нода: повтор підйому заблоковано ще на %s — віддаю кешовану помилку: %v",
			fmtDur(nodeRetryAfter-time.Since(g.nodeErrAt)), g.nodeErr)
		return nil, g.nodeErr
	}

	gid := newTraceID("n")
	total := startWatch()
	launchlog.Info(compGuest, "[%s] гостьової ноди немає — піднімаю (ліниво, спільна для всіх кімнат)", gid)

	ksw := startWatch()
	authKey, err := g.cfg.AuthKeyFunc(ctx)
	if err != nil {
		launchlog.Error(compGuest, "[%s] auth key НЕ отримано за %s: %v  ⇒ %s", gid, ksw, err, explainLobbyErr(err))
		g.cacheNodeErr(fmt.Errorf("отримання auth key: %w", err))
		return nil, g.nodeErr
	}
	launchlog.Debug(compGuest, "[%s] auth key отримано за %s: %s", gid, ksw, maskSecret(authKey))

	stateDir, err := freshNodeStateDir(g.cfg.StateDir, "guest")
	if err != nil {
		launchlog.Error(compGuest, "[%s] не вдалося створити теку стану: %v", gid, err)
		g.cacheNodeErr(err)
		return nil, g.nodeErr
	}

	ts, err := upFreshNode(ctx, nodeUpConfig{
		Role:        "guest",
		Tag:         gid,
		Prefix:      "shaurma-guest-",
		StateDir:    stateDir,
		AuthKey:     authKey,
		AuthKeyFunc: g.cfg.AuthKeyFunc,
		ControlURL:  g.cfg.ControlURL,
		OnFreshState: func() (string, error) {
			dropNodeStateDir(stateDir)
			d, derr := freshNodeStateDir(g.cfg.StateDir, "guest")
			if derr != nil {
				return "", derr
			}
			stateDir = d
			return d, nil
		},
	})
	if err != nil {
		dropNodeStateDir(stateDir)
		launchlog.Error(compGuest, "[%s] ✗ гостьова нода НЕ піднялась за %s: %v", gid, total, err)
		g.cacheNodeErr(err)
		return nil, g.nodeErr
	}

	g.node = ts
	g.nodeDir = stateDir
	g.nodeErr = nil
	g.nodeStop = watchNode("guest", gid, ts, nodePulseInterval, g.focusIPs)
	launchlog.Info(compGuest, "[%s] ✔ гостьова нода ГОТОВА за %s", gid, total)
	return ts, nil
}

// cacheNodeErr — лише з-під nodeMu.
func (g *GuestService) cacheNodeErr(err error) {
	g.nodeErr = err
	g.nodeErrAt = time.Now()
	launchlog.Warn(compGuest, "помилку підйому гостьової ноди закешовано на %s (наступні спроби до цього часу не б'ють Headscale): %v", nodeRetryAfter, err)
}

// dropNode гасить спільну ноду (Stop сервісу) і прибирає її стан.
func (g *GuestService) dropNode() {
	g.nodeMu.Lock()
	ts := g.node
	dir := g.nodeDir
	stop := g.nodeStop
	g.node = nil
	g.nodeDir = ""
	g.nodeErr = nil
	g.nodeStop = nil
	g.nodeMu.Unlock()
	if stop != nil {
		stop()
	}
	if ts != nil {
		launchlog.Info(compGuest, "гашу гостьову ноду")
		if err := ts.Close(); err != nil {
			launchlog.Warn(compGuest, "ts.Close гостьової ноди: %v", err)
		}
	}
	dropNodeStateDir(dir)
}

// janitorLoop закриває кімнати.
func (g *GuestService) janitorLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-g.closed:
			return
		case <-ticker.C:
			g.evictIdleRooms()
		}
	}
}

func (g *GuestService) evictIdleRooms() {
	g.roomsMu.Lock()
	var victims []*guestRoom
	for address, r := range g.rooms {
		if idle, noConns := r.idleFor(); noConns && idle > roomIdleTimeout {
			launchlog.Info(compGuest, "кімната %s (%s) без з'єднань %s > %s — закриваю, слот повертається в пул", address, r.localIP, fmtDur(idle), roomIdleTimeout)
			victims = append(victims, r)
			delete(g.rooms, address)
		}
	}
	g.roomsMu.Unlock()
	for _, r := range victims {
		g.closeRoom(r)
	}
}

// evictRoom прибирає кімнату з мапи й гасить її — якщо вона досі та сама.
func (g *GuestService) evictRoom(r *guestRoom) {
	if r == nil {
		return
	}
	g.roomsMu.Lock()
	if cur, ok := g.rooms[r.address]; ok && cur == r {
		delete(g.rooms, r.address)
	}
	g.roomsMu.Unlock()
	g.closeRoom(r)
}

// noteDialResult веде лічильник невдалих діалів до хоста підряд.
func (g *GuestService) noteDialResult(ok bool, tag string) {
	if ok {
		g.dialFails.Store(0)
		return
	}
	if g.dialFails.Add(1) < 2 {
		return
	}
	now := time.Now().UnixNano()
	last := g.lastNodeReset.Load()
	if last != 0 && time.Duration(now-last) < 20*time.Second {
		return
	}
	if !g.lastNodeReset.CompareAndSwap(last, now) {
		return
	}
	g.dialFails.Store(0)
	launchlog.Warn(compGuest, "[%s] діали до хоста провалились підряд — перестворюю гостьову tsnet-ноду (самовідновлення)", tag)
	g.dropNode()
	reportNetworkFailure()
}

// closeRoom гасить одну кімнату.
func (g *GuestService) closeRoom(r *guestRoom) {
	r.closeOnce.Do(func() {
		launchlog.Debug(compGuest, "закриваю кімнату %s (%s:%s), слот у пулі звільняється", r.address, r.localIP, r.tcpPort)
		close(r.closed)
		_ = r.listener.Close()
		r.udpMu.Lock()
		if r.udpRelay != nil {
			r.udpRelay.Close()
		}
		r.udpRelay = nil
		r.udpMu.Unlock()
		g.pool.release(r.address)
	})
}

// setLastRoom запам'ятовує останню активну кімнату і готує для неї прийом голосу (UDP).
func (g *GuestService) setLastRoom(r *guestRoom, room RoomInfo) {
	g.roomMu.Lock()
	g.lastRoom = &room
	g.roomMu.Unlock()
	if room.UDPPort == "" {
		return
	}
	p, err := strconv.Atoi(room.UDPPort)
	if err != nil || p < 1 || p > 65535 {
		return
	}
	g.ensureUDPInbound(r, p)
}

func (g *GuestService) lastRoomSnapshot() *RoomInfo {
	g.roomMu.Lock()
	defer g.roomMu.Unlock()
	if g.lastRoom == nil {
		return nil
	}
	r := *g.lastRoom
	return &r
}

// ensureUDPInbound готує прийом голосу (UDP) для кімнати r на порту port.
func (g *GuestService) ensureUDPInbound(r *guestRoom, port int) {
	in := g.inboundFor(port)
	if in == nil {
		return
	}

	in.mu.Lock()
	if in.preferLocal {
		in.localSrc = make(map[string]bool)
	}
	in.preferLocal = false
	if in.current != r {
		prev := "—"
		if in.current != nil {
			prev = in.current.address
		}
		launchlog.Info(compGuest, "UDP-вхід порту %d: поточна кімната %s → %s", port, prev, r.address)
	}
	in.current = r
	in.mu.Unlock()

	r.udpMu.Lock()
	if r.udpRelay == nil {
		r.udpRelay = newUDPRelay().withLabel("guest " + r.address)
	}
	r.tunnelPort = port
	r.udpMu.Unlock()
}

// inboundFor повертає (створює при потребі) UDP-вхід guestExternalIP:<port>.
func (g *GuestService) inboundFor(port int) *udpInbound {
	g.udpInMu.Lock()
	defer g.udpInMu.Unlock()
	in := g.udpIn[port]
	if in == nil {
		pc, err := net.ListenPacket("udp", net.JoinHostPort(guestExternalIP, strconv.Itoa(port)))
		if err != nil {
			launchlog.Error(compGuest, "UDP: не вдалося слухати %s:%d: %v  ⇒ %s", guestExternalIP, port, err, explainListenErr(net.JoinHostPort(guestExternalIP, strconv.Itoa(port)), err))
			return nil
		}
		in = &udpInbound{port: port, pc: pc, bySrc: make(map[string]*guestRoom), localSrc: make(map[string]bool), dropGate: newLogGate(10 * time.Second)}
		g.udpIn[port] = in
		{
			_f, _a0 := g.udpInboundLoop, in
			go func() {
				defer crashguard.Recover("g.udpInboundLoop")
				_f(_a0)
			}()
		}
		launchlog.Info(compGuest, "UDP: вхід піднято на %s:%d (як і TCP-вхід, розкидає по кімнатах)", guestExternalIP, port)
	}
	return in
}

// ensureLocalUDP — гравець зайшов на адресу, яку хостить цей ЖЕ лаунчер.
func (g *GuestService) ensureLocalUDP(address, cid string) {
	if g.cfg.LocalHostUDPPort == nil {
		return
	}
	portStr, ok := g.cfg.LocalHostUDPPort(address)
	if !ok {
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return
	}
	in := g.inboundFor(port)
	if in == nil {
		return
	}
	in.mu.Lock()
	target := net.JoinHostPort("127.0.0.1", portStr)
	if in.localRelay == nil {
		in.localRelay = newUDPRelay().withLabel("local " + address)
	}
	if in.localTarget != target || !in.preferLocal {
		launchlog.Info(compGuest, "[%s] UDP-вхід порту %d: локальний сервер %s → голос напряму на %s", cid, port, address, target)
	}
	if !in.preferLocal {
		in.bySrc = make(map[string]*guestRoom)
	}
	in.localTarget = target
	in.preferLocal = true
	in.mu.Unlock()
}

func (g *GuestService) udpInboundLoop(in *udpInbound) {
	buf := make([]byte, udpDatagramSize)
	for {
		n, src, err := in.pc.ReadFrom(buf)
		if err != nil {
			select {
			case <-g.closed:
				return
			default:
			}
			launchlog.Error(compGuest, "UDP вхід %s:%d перестав читати: %v (голос більше не тунелюється!)", guestExternalIP, in.port, err)
			return
		}
		payload := append([]byte(nil), buf[:n]...)

		key := src.String()
		in.mu.Lock()
		if in.localTarget != "" && (in.localSrc[key] || (in.bySrc[key] == nil && in.preferLocal)) {
			if !in.localSrc[key] {
				in.localSrc[key] = true
				launchlog.Info(compGuest, "UDP: нове джерело %s на порту %d → локальний сервер %s (перший пакет %d Б)", src, in.port, in.localTarget, n)
			}
			relay, target := in.localRelay, in.localTarget
			in.mu.Unlock()
			relay.forward(in.pc, src, payload, func() (net.Conn, error) {
				return net.DialTimeout("udp", target, 3*time.Second)
			})
			continue
		}
		r := in.bySrc[key]
		newSrc := false
		if r == nil || r.isClosedRoom() {
			r = in.current
			if r != nil {
				in.bySrc[key] = r
				newSrc = true
			}
		}
		in.mu.Unlock()
		if r == nil {
			if ok, skipped := in.dropGate.allow(); ok {
				launchlog.Warn(compGuest, "UDP: пакет від %s відкинуто — немає активної кімнати для порту %d (проковтнуто схожих: %d)", src, in.port, skipped)
			}
			continue
		}
		if newSrc {
			launchlog.Info(compGuest, "UDP: нове джерело %s на порту %d → кімната %s (перший пакет %d Б)", src, in.port, r.address, n)
		}
		g.forwardToRoom(r, in.pc, src, payload)
	}
}

func (r *guestRoom) isClosedRoom() bool {
	select {
	case <-r.closed:
		return true
	default:
		return false
	}
}

// closeUDPInbounds закриває всі UDP-входи (Stop сервісу).
func (g *GuestService) closeUDPInbounds() {
	g.udpInMu.Lock()
	ins := g.udpIn
	g.udpIn = make(map[int]*udpInbound)
	g.udpInMu.Unlock()
	for _, in := range ins {
		_ = in.pc.Close()
		in.mu.Lock()
		if in.localRelay != nil {
			in.localRelay.Close()
		}
		in.mu.Unlock()
	}
}

// forwardToRoom — пакет прийшов на тунельний слухач конкретної кімнати r.
func (g *GuestService) forwardToRoom(r *guestRoom, pc net.PacketConn, src net.Addr, payload []byte) {
	room := r.getRoomInfo()
	if room.HostTailscaleIP == "" || room.UDPPort == "" {
		if ok, skipped := udpNoTunnelGate.allow(); ok {
			launchlog.Warn(compGuest, "UDP: пакет від %s відкинуто — хост %s не публікує UDP-тунель (host=%q udpPort=%q, проковтнуто схожих: %d)", src, room.Subdomain, room.HostTailscaleIP, room.UDPPort, skipped)
		}
		return
	}
	r.udpMu.Lock()
	relay := r.udpRelay
	r.udpMu.Unlock()
	if relay == nil {
		return
	}
	relay.forward(pc, src, payload, func() (net.Conn, error) {
		return g.dialVoiceTunnel(room)
	})
}

// dialVoiceTunnel відкриває UDP-з'єднання до хоста через спільну гостьову ноду.
func (g *GuestService) dialVoiceTunnel(room RoomInfo) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ts, err := g.ensureNode(ctx)
	if err != nil {
		launchlog.Error(compGuest, "UDP: гостьова нода недоступна для голосу до %s: %v  ⇒ %s", room.Subdomain, err, explainNodeErr(err))
		return nil, err
	}
	conn, err := ts.Dial(ctx, "udp", net.JoinHostPort(room.HostTailscaleIP, room.UDPPort))
	if err != nil {
		launchlog.Error(compGuest, "UDP: не вдалося відкрити голосовий тунель до хоста %s (%s:%s): %v  ⇒ %s", room.Subdomain, room.HostTailscaleIP, room.UDPPort, err, explainDialErr(err))
		return nil, err
	}
	launchlog.Info(compGuest, "UDP: голосовий тунель до хоста %s (%s:%s) відкрито: %s → %s", room.Subdomain, room.HostTailscaleIP, room.UDPPort, addrOf(conn.LocalAddr()), addrOf(conn.RemoteAddr()))
	return conn, nil
}

// StopUDP вимикає тунель голосу. Уже відкриті кімнати закривають свої тунелі самі.
func (g *GuestService) StopUDP() error {
	g.udpMu.Lock()
	g.udpEnabled = false
	g.udpMu.Unlock()
	return nil
}

// SetVoicePort запам'ятовує вибір гравця: чи тунелювати голос.
func (g *GuestService) SetVoicePort(enabled bool, voicePort int) error {
	if enabled && (voicePort <= 0 || voicePort > 65535) {
		return fmt.Errorf("p2p: некоректний порт голосу: %d", voicePort)
	}
	g.udpMu.Lock()
	g.udpEnabled = enabled
	g.udpMu.Unlock()
	return nil
}

// UDPStatus повертає (увімкнено, порт тунелю) для UI.
func (g *GuestService) UDPStatus() (bool, int, int) {
	g.udpMu.Lock()
	enabled := g.udpEnabled
	g.udpMu.Unlock()

	tunnelPort := 0
	if room := g.lastRoomSnapshot(); room != nil {
		g.roomsMu.Lock()
		r, ok := g.rooms[room.Subdomain]
		g.roomsMu.Unlock()
		if ok {
			r.udpMu.Lock()
			tunnelPort = r.tunnelPort
			r.udpMu.Unlock()
		}
	}
	return enabled, tunnelPort, tunnelPort
}

// Stop зупиняє зовнішній listener, гасить усі активні кімнати і спільну tsnet-ноду.
func (g *GuestService) Stop() error {
	var err error
	g.stopOnce.Do(func() {
		close(g.closed)
		g.mu.Lock()
		if g.listener != nil {
			_ = g.listener.Close()
			g.listener = nil
		}
		g.mu.Unlock()

		g.udpMu.Lock()
		g.udpEnabled = false
		g.udpMu.Unlock()

		g.closeUDPInbounds()
		g.p2pTickets.stopAll()

		g.roomsMu.Lock()
		rooms := g.rooms
		g.rooms = make(map[string]*guestRoom)
		g.roomsMu.Unlock()
		for _, r := range rooms {
			g.closeRoom(r)
		}

		g.dropNode()
	})
	return err
}
