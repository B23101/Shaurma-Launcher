// netreport.go — стан P2P одним поглядом: чи працює, чому ні, хто зараз під'єднаний.
package p2p

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

// Стани P2P на цьому ПК.
const (
	NetOK     = "ok"     // вузол P2P-мережі піднято й він на зв'язку
	NetIdle   = "idle"   // перешкод не видно, але вузол підніметься лише під час входу чи перевірки
	NetOff    = "off"    // вимкнено в налаштуваннях
	NetBroken = "broken" // не працює, причина в Reason
)

// Причини, яких немає серед відмов у вході (RejectReason).
const (
	NetPortBusy    = "portBusy"           // 127.0.0.2:25565 зайняла інша програма
	NetNoControl   = "controlUnreachable" // сервер P2P-мережі не відповідає
	NetServerOff   = "serverOff"          // P2P вимкнено на сервері Шаурми
	netStatusLimit = 1500 * time.Millisecond
	netCheckLimit  = 45 * time.Second
)

// NetReport — стан P2P для інтерфейсу.
type NetReport struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"` // ключ NetPortBusy… або RejectReason
	Detail string `json:"detail,omitempty"` // технічне пояснення, вже без справжніх IP
	IP     string `json:"ip,omitempty"`     // адреса цього ПК у P2P-мережі

	Hosts []NetHost     `json:"hosts"`
	Rooms []NetRoom     `json:"rooms"`
	Joins []JoinAttempt `json:"joins"`
}

// NetHost — сервер, який цей ПК роздає друзям.
type NetHost struct {
	Subdomain string `json:"subdomain"`
	LocalPort string `json:"localPort"`
	Guests    int    `json:"guests"`
	PingMs    int    `json:"pingMs,omitempty"` // до найповільнішого гостя
	Relayed   int    `json:"relayed"`          // гостей, що грають через сервер-посередник
	Disabled  bool   `json:"disabled,omitempty"`
	Problem   string `json:"problem,omitempty"` // publish — адресу не вдалось оновити на сервері; closed — тунель упав
}

// NetRoom — чужий сервер, на якому гравець зараз грає.
type NetRoom struct {
	Address string `json:"address"`
	PingMs  int    `json:"pingMs,omitempty"`
	Route   string `json:"route,omitempty"` // direct | relay
}

// NetReport описує поточний стан. withPing — ще й поміряти пінг до серверів, де гравець грає.
func (a *API) NetReport(disabledByUser, withPing bool) NetReport {
	out := NetReport{Hosts: []NetHost{}, Rooms: []NetRoom{}, Joins: a.joins.recent()}
	if disabledByUser {
		out.State = NetOff
		return out
	}
	a.mu.Lock()
	guest, guestErr := a.guest, a.guestErr
	hosts := make([]*HostSession, 0, len(a.hosts))
	for _, h := range a.hosts {
		hosts = append(hosts, h)
	}
	seen := a.netSeen
	a.mu.Unlock()

	hosting := ""
	for _, h := range hosts {
		view := h.netHost()
		if view.Problem != "closed" {
			hosting = h.hostIP
		}
		out.Hosts = append(out.Hosts, view)
	}
	slices.SortFunc(out.Hosts, func(x, y NetHost) int { return strings.Compare(x.Subdomain, y.Subdomain) })

	var node *tsnet.Server
	var nodeErr error
	if guest != nil {
		node, nodeErr = guest.nodeNow()
	}
	switch {
	case guestErr != nil:
		out.State, out.Reason = NetBroken, NetPortBusy
		out.Detail = explainListenErr(guestExternalAddr, guestErr)
	case node != nil:
		status, err := nodeStatus(node)
		out.State, out.IP = NetOK, nodeIP(status)
		if err != nil || status.BackendState != "Running" || out.IP == "" {
			out.State, out.Reason, out.Detail = NetBroken, NetNoControl, nodeTrouble(status, err)
			break
		}
		out.Rooms = guest.netRooms(node, status, withPing)
	case hosting != "":
		out.State, out.IP = NetOK, hosting
	case nodeErr != nil:
		out.State, out.Reason = NetBroken, RejectKey(RejNetworkDown)
		out.Detail = firstNonEmpty(explainNodeErr(nodeErr), nodeErr.Error())
	case seen.reason != "":
		out.State, out.Reason, out.Detail = NetBroken, seen.reason, seen.detail
	default:
		out.State = NetIdle
	}
	out.Detail = cleanDetail(out.Detail)
	return out
}

// netSeen — чим закінчилась остання перевірка серверів, від яких залежить P2P.
type netSeen struct{ reason, detail string }

// CheckNet по-справжньому перевіряє P2P: питає сервери й піднімає вузол мережі так само, як під час входу.
func (a *API) CheckNet() {
	ctx, cancel := context.WithTimeout(context.Background(), netCheckLimit)
	defer cancel()
	seen := a.checkServers(ctx)
	a.mu.Lock()
	a.netSeen = seen
	err := a.ensureGuestLocked()
	guest := a.guest
	a.mu.Unlock()
	if err != nil || seen.reason != "" {
		return
	}
	guest.forgetNodeErr()
	_, _ = guest.ensureNode(ctx) // помилка лишається в nodeErr, її покаже NetReport
}

// CheckServers перепитує сервери, не піднімаючи вузол мережі.
func (a *API) CheckServers() {
	seen := a.checkServers(context.Background())
	a.mu.Lock()
	a.netSeen = seen
	a.mu.Unlock()
}

// checkServers питає сервер Шаурми й сервер P2P-мережі. Порожня відповідь — обидва на зв'язку.
func (a *API) checkServers(ctx context.Context) netSeen {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	status, err := a.lobbyClient().FetchStatus(ctx)
	if err != nil {
		reason := RejLobbyUnreachable
		if le, ok := AsLobbyError(err); ok && le.IsGateDenied() {
			reason = RejGateDenied
		}
		return netSeen{RejectKey(reason), firstNonEmpty(explainLobbyErr(err), err.Error())}
	}
	if !status.Configured {
		return netSeen{NetServerOff, status.Reason}
	}
	rememberServerControlURL(status.ControlURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolveControlURL(ControlURL)+"/health", nil)
	if err != nil {
		return netSeen{NetNoControl, err.Error()}
	}
	req.Header.Set("User-Agent", lobbyUserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return netSeen{NetNoControl, firstNonEmpty(explainNodeErr(err), err.Error())}
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return netSeen{NetNoControl, "сервер P2P-мережі відповів HTTP " + itoa(resp.StatusCode)}
	}
	return netSeen{}
}

// ClearJoins прибирає журнал входів.
func (a *API) ClearJoins() { a.joins.clear() }

// OnJoins — що робити, коли журнал входів змінився. Викликати до першого входу.
func (a *API) OnJoins(do func()) { a.joins.changed = do }

func (s *HostSession) netHost() NetHost {
	view := NetHost{Subdomain: s.Subdomain, LocalPort: s.LocalPort, Disabled: s.Disabled}
	for _, g := range s.connectionsWithRoutes() {
		view.Guests++
		view.PingMs = max(view.PingMs, g.PingMs)
		if g.Route == "relay" {
			view.Relayed++
		}
	}
	if text, _ := s.pubErr.Load().(string); text != "" {
		view.Problem = "publish"
	}
	select {
	case <-s.closed:
		view.Problem = "closed"
	default:
	}
	return view
}

// nodeNow — вузол гостя, якщо він піднятий, інакше остання помилка підйому. Нічого не піднімає й не чекає:
// доки вузол саме піднімається, відповідь порожня.
func (g *GuestService) nodeNow() (*tsnet.Server, error) {
	if !g.nodeMu.TryLock() {
		return nil, nil
	}
	defer g.nodeMu.Unlock()
	return g.node, g.nodeErr
}

// forgetNodeErr дозволяє нову спробу, не чекаючи nodeRetryAfter: гравець попросив перевірити зараз.
func (g *GuestService) forgetNodeErr() {
	g.nodeMu.Lock()
	g.nodeErr = nil
	g.nodeMu.Unlock()
}

func (g *GuestService) netRooms(node *tsnet.Server, status *ipnstate.Status, withPing bool) []NetRoom {
	g.roomsMu.Lock()
	rooms := make([]*guestRoom, 0, len(g.rooms))
	for _, r := range g.rooms {
		if _, idle := r.idleFor(); !idle { // без гравця кімната лише чекає закриття
			rooms = append(rooms, r)
		}
	}
	g.roomsMu.Unlock()
	out := make([]NetRoom, 0, len(rooms))
	for _, r := range rooms {
		view, ip := NetRoom{Address: maskAddress(r.address)}, r.getRoomInfo().HostTailscaleIP
		for _, peer := range status.Peer {
			if peer == nil || peerIP(peer) != ip {
				continue
			}
			if peer.CurAddr != "" {
				view.Route = "direct"
			} else if peer.PeerRelay != "" || peer.Relay != "" {
				view.Route = "relay"
			}
		}
		if withPing {
			_, view.PingMs = pingPeer(node, ip, netStatusLimit)
		}
		out = append(out, view)
	}
	slices.SortFunc(out, func(x, y NetRoom) int { return strings.Compare(x.Address, y.Address) })
	return out
}

func nodeStatus(ts *tsnet.Server) (*ipnstate.Status, error) {
	lc, err := ts.LocalClient()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), netStatusLimit)
	defer cancel()
	status, err := lc.Status(ctx)
	if err == nil && status == nil {
		err = errors.New("вузол не відповів")
	}
	return status, err
}

func nodeIP(status *ipnstate.Status) string {
	if status == nil {
		return ""
	}
	for _, ip := range status.TailscaleIPs {
		if ip.Is4() {
			return ip.String()
		}
	}
	return ""
}

func nodeTrouble(status *ipnstate.Status, err error) string {
	if err != nil {
		return "вузол P2P не відповідає: " + err.Error()
	}
	return strings.TrimSpace("вузол P2P у стані " + status.BackendState + " " + strings.Join(status.Health, "; "))
}

// ── Звіт для сервера ────────────────────────────────────────────────────────

// HealthReport — що сервер Шаурми дізнається про P2P гравця: чи працює, код причини й адресу в P2P-мережі.
// Ні адрес серверів, ні технічних подробиць, ні справжнього IP тут немає.
type HealthReport struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
	IP     string `json:"ip"`
	Fail   string `json:"fail"`
	FailAt int64  `json:"failAt"`
}

// Health стискає стан до звіту. Останній невдалий вхід іде лише кодом.
func (r NetReport) Health() HealthReport {
	out := HealthReport{State: r.State, Reason: r.Reason, IP: r.IP}
	for _, j := range r.Joins {
		if j.State == JoinFailed {
			out.Fail, out.FailAt = j.Reason, j.At
			break
		}
		if j.State == JoinOK { // після невдач гравець зайшов: питання закрите
			break
		}
	}
	return out
}

// SendHealth надсилає звіт від імені акаунта. Без акаунта нічого не йде.
func (a *API) SendHealth(ctx context.Context, report HealthReport) error {
	if a.auth == nil {
		return ErrAccountRequired
	}
	if bearer, _ := a.auth(); bearer == "" {
		return ErrAccountRequired
	}
	return a.lobbyClient().doJSON(ctx, http.MethodPost, "/p2p/health", report, nil)
}
