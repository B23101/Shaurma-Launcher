// connection_api.go — вікно «З'єднання»: зв'язок із сервером Шаурми, стан P2P і журнал входів на сервери друзів.
package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/linkmeter"
	"shaurma-launcher-backend/internal/outage"
	"shaurma-launcher-backend/internal/p2p"
)

const (
	serversCheckEvery = 5 * time.Minute  // як часто перепитувати сервери P2P, коли все гаразд
	serversCheckRetry = time.Minute      // …і коли вони не відповідали
	issueFresh        = time.Minute      // скільки вірити знайденій причині збою
	healthReportEvery = 20 * time.Second // не частіше надсилати стан P2P на сервер
)

// ConnectionState — усе для вікна «З'єднання».
type ConnectionState struct {
	Server          linkmeter.Report `json:"server"`
	ServerIssue     string           `json:"serverIssue,omitempty"` // код outage, коли сервер не відповідає
	P2P             p2p.NetReport    `json:"p2p"`
	FirewallBlocked bool             `json:"firewallBlocked"` // Windows блокує вхідні з'єднання (відомо після перевірки)
	Account         bool             `json:"account"`         // є акаунт Шаурми: без нього не можна роздавати свій сервер
}

// connection — виміри й кеш для вікна «З'єднання».
type connection struct {
	meter    linkmeter.Meter
	probing  sync.Mutex
	firewall atomic.Bool

	mu        sync.Mutex
	issue     outage.Code
	issueAt   time.Time
	checkedAt time.Time

	sending  sync.Mutex
	sent     string // останній надісланий стан
	sentAt   time.Time
	checking atomic.Bool
}

// GetConnectionState міряє пінг і описує поточний стан. open — вікно відкрите: тоді ще й пінг до серверів друзів.
func (a *App) GetConnectionState(open bool) ConnectionState {
	a.probeServer()
	state := a.connectionState(open)
	a.refreshP2PServers(state.P2P)
	a.reportP2PHealth(state.P2P)
	return state
}

func (a *App) connectionState(open bool) ConnectionState {
	c := &a.conn
	c.mu.Lock()
	issue := c.issue
	c.mu.Unlock()
	out := ConnectionState{Server: c.meter.Report(), FirewallBlocked: c.firewall.Load(), Account: a.currentSocialIdent().key != ""}
	if out.Server.State == linkmeter.Down {
		out.ServerIssue = string(issue)
	}
	if a.p2pAPI != nil {
		out.P2P = a.p2pAPI.NetReport(a.p2pDisabled(), open)
	}
	return out
}

func (a *App) probeServer() {
	c := &a.conn
	if !c.probing.TryLock() { // вимір уже йде
		return
	}
	defer c.probing.Unlock()
	vpsPool().Prime()
	base := ""
	if bases := vpsPool().GatewayBases("p2p"); len(bases) > 0 {
		base = bases[0]
	}
	err := c.meter.Probe(context.Background(), base)
	c.mu.Lock()
	known := c.issue
	stale := time.Since(c.issueAt) > issueFresh
	c.mu.Unlock()
	if err != nil && known != "" && !stale { // причину шукаємо раз на хвилину збою, а не з кожним виміром
		return
	}
	known = ""
	if err != nil {
		known = outageCode(err)
	}
	c.mu.Lock()
	c.issue, c.issueAt = known, time.Now()
	c.mu.Unlock()
}

func outageCode(err error) outage.Code {
	var bad *linkmeter.StatusError
	if errors.As(err, &bad) {
		if code, failed := outage.OfResponse(bad.Status, bad.Body); failed {
			return code
		}
		return outage.Down
	}
	return outage.OfRequest(err)
}

// refreshP2PServers тихо перепитує сервери P2P, щоб «готовий» не означало «ніхто не перевіряв». Вузол мережі
// при цьому не піднімається.
func (a *App) refreshP2PServers(now p2p.NetReport) {
	c := &a.conn
	if a.p2pAPI == nil || now.State == p2p.NetOff || now.State == p2p.NetOK {
		return
	}
	every := serversCheckEvery
	if now.State == p2p.NetBroken {
		every = serversCheckRetry
	}
	c.mu.Lock()
	due := time.Since(c.checkedAt) > every
	if due {
		c.checkedAt = time.Now()
	}
	c.mu.Unlock()
	if !due || !c.checking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer crashguard.Recover("refreshP2PServers")
		defer c.checking.Store(false)
		a.p2pAPI.CheckServers()
		a.emit("connection:changed", nil)
	}()
}

// CheckConnection перевіряє P2P по-справжньому: сервери, брандмауер і підйом вузла мережі, як під час входу.
func (a *App) CheckConnection() (ConnectionState, error) {
	c := &a.conn
	if a.p2pAPI == nil || a.p2pDisabled() {
		return a.connectionState(true), nil
	}
	if !c.checking.CompareAndSwap(false, true) {
		return ConnectionState{}, errors.New("перевірка вже йде")
	}
	defer c.checking.Store(false)
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer crashguard.Recover("CheckConnection")
		defer wait.Done()
		wall := readP2PFirewall()
		c.firewall.Store(wall.Supported && wall.Blocked)
	}()
	a.p2pAPI.CheckNet()
	wait.Wait()
	a.probeServer()
	state := a.connectionState(true)
	a.reportP2PHealth(state.P2P)
	return state, nil
}

// ClearP2PJoins очищає журнал входів на цьому ПК.
func (a *App) ClearP2PJoins() {
	if a.p2pAPI != nil {
		a.p2pAPI.ClearJoins()
	}
}

// onP2PJoins: журнал входів змінився — оновлюємо вікно й стан на сервері. Гра в цей час поверх лаунчера, тож
// чекати, доки вікно саме спитає, не можна.
func (a *App) onP2PJoins() {
	a.emit("connection:changed", nil)
	go func() {
		defer crashguard.Recover("onP2PJoins")
		a.reportP2PHealth(a.p2pAPI.NetReport(a.p2pDisabled(), false))
	}()
}

// reportP2PHealth каже серверу Шаурми, чи працює P2P: код стану й адреса в P2P-мережі, без адрес серверів
// (див. PRIVACY.md). Йде лише після змін і лише з акаунтом Шаурми.
func (a *App) reportP2PHealth(now p2p.NetReport) {
	c := &a.conn
	if a.p2pAPI == nil || !c.sending.TryLock() {
		return
	}
	report := now.Health()
	key := fmt.Sprintf("%s|%+v", a.currentSocialIdent().key, report)
	if key == c.sent || time.Since(c.sentAt) < healthReportEvery {
		c.sending.Unlock()
		return
	}
	c.sentAt = time.Now()
	go func() {
		defer crashguard.Recover("reportP2PHealth")
		defer c.sending.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.p2pAPI.SendHealth(ctx, report)
		refused, answered := p2p.AsLobbyError(err)
		if err == nil || answered && refused.Status < 500 { // сервер відповів: удруге те саме не шлемо
			c.sent = key
		}
	}()
}

// GetP2PJoinReport — текст для повідомлення розробнику: одна спроба входу або, без id, останні десять.
func (a *App) GetP2PJoinReport(id string) string {
	state := a.connectionState(false)
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("Shaurma Launcher %s, %s, %s", a.GetVersion(), osVersion(), runtime.GOARCH)
	account := "без акаунта Шаурми"
	if _, nick, err := a.p2pIdentity(); err == nil {
		account = "акаунт " + nick
	}
	line("Гравець: %s", account)
	line("Сервер Шаурми: %s, пінг %d мс, розкид %d мс, втрати %d%%%s", state.Server.State, state.Server.PingMs, state.Server.JitterMs,
		state.Server.LossPct, optional(", причина: ", state.ServerIssue))
	line("P2P: %s%s%s", state.P2P.State, optional(", причина: ", state.P2P.Reason), optional(", адреса ", state.P2P.IP))
	if state.P2P.Detail != "" {
		line("  %s", state.P2P.Detail)
	}
	if state.FirewallBlocked {
		line("Брандмауер Windows блокує вхідні з'єднання лаунчера")
	}
	if names := p2p.VirtualAdapters(); len(names) > 0 {
		line("Віртуальні мережі (можуть заважати): %s", strings.Join(names, ", "))
	}
	if skew := p2p.ClockSkew(); skew > 0 {
		line("Годинник ПК розходиться із сервером на %s", skew.Round(time.Second))
	}
	shown := 0
	for _, j := range state.P2P.Joins {
		if id != "" && j.ID != id || shown == 10 {
			continue
		}
		shown++
		line("")
		line("%s → %s", time.UnixMilli(j.At).Format("2006-01-02 15:04:05 -07:00"), j.Address)
		switch j.State {
		case p2p.JoinOK:
			line("Зайшов за %.1f с", float64(j.TookMs)/1000)
		case p2p.JoinTrying:
			line("Ще заходить")
		default:
			line("Не зайшов [%s] через %.1f с: %s", j.Reason, float64(j.TookMs)/1000, p2p.RejectTextByKey(j.Reason))
		}
		for _, d := range j.Details {
			line("  %s", d)
		}
	}
	if shown == 0 {
		line("Входів на P2P-сервери ще не було")
	}
	launchlog.Info("p2p-report", "звіт про з'єднання скопійовано (спроб: %d)", shown)
	return strings.TrimSpace(b.String())
}

func optional(prefix, text string) string {
	if text == "" {
		return ""
	}
	return prefix + text
}
