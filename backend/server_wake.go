package main

// Вимкнення сервера без гравців (таймер) і запуск сервера, коли хтось заходить.
//
// Таймер: раз на 5 с для кожного запущеного сервера з IdleStopMin > 0 дивимось кількість гравців. Нікого немає —
// починається відлік (подія "server:idle" з дедлайном); хтось зайшов — відлік скидається. Відлік можна продовжити
// (ExtendIdleTimer) або відкласти до наступного виходу гравців (CancelIdleTimer). Час вийшов — сервер зупиняється
// звичайною зупинкою, приходить сповіщення.
//
// Запуск при вході: поки сервер з WakeOnJoin вимкнений, його порт слухає wakeproxy («сервер спить»). Перша спроба
// зайти запускає сервер, гравець бачить «сервер запускається», власник — сповіщення, хто хоче зайти.

import (
	"fmt"
	"log"
	"net"
	"strconv"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/wakeproxy"
)

const (
	idleTick       = 5 * time.Second
	idleMinUptime  = 60 * time.Second // перша хвилина після запуску — гравці ще не встигли зайти
	idleMaxExtends = 24 * 60          // хвилин, не більше доби
)

type idleTimer struct {
	deadline time.Time
	snoozed  bool // відкладено до наступного «хтось зайшов → усі вийшли»
}

type serverWakeState struct {
	mu      sync.Mutex
	timers  map[string]*idleTimer
	proxies map[string]*wakeproxy.Proxy
	failed  map[string]bool // порт зайнятий кимось іншим — не смикаємо щоразу
	started bool
}

var wakeState = serverWakeState{timers: map[string]*idleTimer{}, proxies: map[string]*wakeproxy.Proxy{}, failed: map[string]bool{}}

// startServerWakeLoop — один раз при старті лаунчера.
func (a *App) startServerWakeLoop() {
	wakeState.mu.Lock()
	if wakeState.started {
		wakeState.mu.Unlock()
		return
	}
	wakeState.started = true
	wakeState.mu.Unlock()
	a.srvAPI.SetPreStartHook(a.wakeClose)
	go func() {
		t := time.NewTicker(idleTick)
		defer t.Stop()
		for range t.C {
			a.serverWakeTick()
		}
	}()
}

// IdleTimerView — стан відліку для інтерфейсу.
type IdleTimerView struct {
	ServerID    string `json:"serverId"`
	Active      bool   `json:"active"`
	Deadline    int64  `json:"deadline"` // unix ms
	SecondsLeft int    `json:"secondsLeft"`
}

func idleView(id string, t *idleTimer) IdleTimerView {
	if t == nil || t.snoozed {
		return IdleTimerView{ServerID: id}
	}
	left := int(time.Until(t.deadline).Seconds())
	if left < 0 {
		left = 0
	}
	return IdleTimerView{ServerID: id, Active: true, Deadline: t.deadline.UnixMilli(), SecondsLeft: left}
}

func (a *App) emitIdle(id string, t *idleTimer) { a.emit("server:idle", idleView(id, t)) }

// GetIdleTimers — поточні відліки (для першого показу сторінки).
func (a *App) GetIdleTimers() []IdleTimerView {
	wakeState.mu.Lock()
	defer wakeState.mu.Unlock()
	out := []IdleTimerView{}
	for id, t := range wakeState.timers {
		if v := idleView(id, t); v.Active {
			out = append(out, v)
		}
	}
	return out
}

// ExtendIdleTimer — додати хвилин до відліку (+1, +5…).
func (a *App) ExtendIdleTimer(serverID string, minutes int) IdleTimerView {
	if minutes <= 0 {
		minutes = 1
	}
	if minutes > idleMaxExtends {
		minutes = idleMaxExtends
	}
	wakeState.mu.Lock()
	t := wakeState.timers[serverID]
	if t != nil && !t.snoozed {
		t.deadline = t.deadline.Add(time.Duration(minutes) * time.Minute)
	}
	v := idleView(serverID, t)
	wakeState.mu.Unlock()
	a.emit("server:idle", v)
	return v
}

// CancelIdleTimer — не вимикати зараз; відлік почнеться знову, коли хтось зайде й усі вийдуть.
func (a *App) CancelIdleTimer(serverID string) {
	wakeState.mu.Lock()
	if t := wakeState.timers[serverID]; t != nil {
		t.snoozed = true
	}
	wakeState.mu.Unlock()
	a.emit("server:idle", IdleTimerView{ServerID: serverID})
}

func (a *App) serverWakeTick() {
	list, err := a.srvAPI.ListServers()
	if err != nil {
		return
	}
	for _, srv := range list {
		switch srv.Status {
		case "running":
			a.wakeClose(srv.ID)
			a.idleCheck(srv)
		case "starting", "stopping", "installing":
			a.wakeClose(srv.ID)
			a.idleClear(srv.ID)
		default: // stopped / crashed / error
			a.idleClear(srv.ID)
			if srv.WakeOnJoin && srv.NetworkRole == "" {
				a.wakeEnsure(srv)
			} else {
				a.wakeClose(srv.ID)
			}
		}
	}
}

func (a *App) idleClear(id string) {
	wakeState.mu.Lock()
	_, had := wakeState.timers[id]
	delete(wakeState.timers, id)
	wakeState.mu.Unlock()
	if had {
		a.emit("server:idle", IdleTimerView{ServerID: id})
	}
}

func (a *App) idleCheck(srv servers.ServerView) {
	if srv.IdleStopMin <= 0 || srv.NetworkRole != "" {
		a.idleClear(srv.ID)
		return
	}
	players := a.srvAPI.GetServerStats(srv.ID).PlayerCount
	wakeState.mu.Lock()
	t := wakeState.timers[srv.ID]
	switch {
	case players > 0:
		if t != nil {
			delete(wakeState.timers, srv.ID)
			wakeState.mu.Unlock()
			a.emit("server:idle", IdleTimerView{ServerID: srv.ID})
			return
		}
		wakeState.mu.Unlock()
		return
	case time.Duration(srv.UptimeSec)*time.Second < idleMinUptime:
		wakeState.mu.Unlock()
		return
	case t == nil:
		t = &idleTimer{deadline: time.Now().Add(time.Duration(srv.IdleStopMin) * time.Minute)}
		wakeState.timers[srv.ID] = t
		wakeState.mu.Unlock()
		a.emitIdle(srv.ID, t)
		return
	case t.snoozed || time.Now().Before(t.deadline):
		wakeState.mu.Unlock()
		return
	}
	delete(wakeState.timers, srv.ID)
	wakeState.mu.Unlock()
	a.emit("server:idle", IdleTimerView{ServerID: srv.ID})
	if err := a.srvAPI.StopServer(srv.ID, true); err != nil {
		log.Printf("idle-stop %s: %v", srv.ID, err)
		return
	}
	a.notifyServerEvent(srv, "Сервер вимкнено", fmt.Sprintf("«%s» вимкнено: %d хв без гравців.", srv.Name, srv.IdleStopMin))
}

// wakeEnsure — сторож на порту вимкненого сервера; true, якщо він слухає.
func (a *App) wakeEnsure(srv servers.ServerView) bool {
	port := srv.Port
	if port <= 0 {
		port = 25565
	}
	wakeState.mu.Lock()
	if _, ok := wakeState.proxies[srv.ID]; ok {
		wakeState.mu.Unlock()
		return true
	}
	if wakeState.failed[srv.ID] {
		wakeState.mu.Unlock()
		return false
	}
	wakeState.mu.Unlock()
	id, name := srv.ID, srv.Name
	p, err := wakeproxy.Listen(net.JoinHostPort("", strconv.Itoa(port)), wakeproxy.Texts{
		MOTD:     "Сервер спить — зайдіть, щоб запустити",
		Starting: "Сервер запускається, зайдіть ще раз за хвилину",
		Version:  "Shaurma",
	}, 20, func(nick string) { a.wakeOnJoin(id, name, nick) })
	if err != nil {
		wakeState.mu.Lock()
		wakeState.failed[srv.ID] = true
		wakeState.mu.Unlock()
		log.Printf("wake %s: порт %d зайнятий: %v", srv.ID, port, err)
		return false
	}
	wakeState.mu.Lock()
	wakeState.proxies[srv.ID] = p
	wakeState.mu.Unlock()
	return true
}

// wakeClose звільняє порт (перед запуском сервера або коли «запуск при вході» вимкнули).
func (a *App) wakeClose(serverID string) {
	wakeState.mu.Lock()
	p := wakeState.proxies[serverID]
	delete(wakeState.proxies, serverID)
	delete(wakeState.failed, serverID)
	wakeState.mu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

func (a *App) wakeOnJoin(serverID, name, nick string) {
	who := cleanNotifyText(nick)
	if who == "" {
		who = "Гравець"
	}
	srv, err := a.srvAPI.GetServer(serverID)
	if err != nil {
		return
	}
	a.notifyServerEvent(srv, "Запуск сервера", fmt.Sprintf("%s хоче зайти на «%s» — запускаю сервер.", who, name))
	a.emit("server:wake", map[string]any{"serverId": serverID, "nick": nick})
	if err := a.StartServer(serverID); err != nil {
		log.Printf("wake %s: запуск: %v", serverID, err)
		a.notifyServerEvent(srv, "Сервер не запустився", fmt.Sprintf("«%s»: %v", name, err))
	}
}

func (a *App) notifyServerEvent(srv servers.ServerView, title, body string) {
	if a.cfg == nil || !a.notificationsAllowed() {
		return
	}
	now := time.Now()
	a.pushNotify(NotifyPayload{
		Kind: "info", Title: title, Body: body, TS: now.UnixMilli(),
		ID: fmt.Sprintf("srv-%s-%d", srv.ID, now.UnixNano()), Color: srv.Color, IconName: "ti-server-2",
	})
}
