// health.go — жива діагностика хостингу для UI: не «тунель піднято», а «гість реально зможе зайти».
package p2p

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
)

// selfCheckTTL — як довго тримаємо результат самоперевірки (це мережевий запит до lobby).
const selfCheckTTL = 20 * time.Second

// SelfCheckResult — чи резолвиться наша адреса в lobby так, як бачить її гість.
type SelfCheckResult struct {
	Checked bool   `json:"checked"`
	OK      bool   `json:"ok"`
	At      int64  `json:"at"`
	Problem string `json:"problem,omitempty"`
}

// SelfCheck резолвить власну адресу так, як це робить гість, і порівнює з тим, що ми слухаємо.
func (s *HostSession) SelfCheck(force bool) SelfCheckResult {
	s.selfMu.Lock()
	if !force && !s.selfAt.IsZero() && time.Since(s.selfAt) < selfCheckTTL {
		r := s.selfRes
		s.selfMu.Unlock()
		return r
	}
	s.selfMu.Unlock()

	res := SelfCheckResult{At: time.Now().UnixMilli()}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	room, err := s.lobby.JoinAddress(ctx, s.Subdomain)
	switch {
	case err != nil:
		res.Problem = withHint(err, firstNonEmpty(explainLobbyErr(err), "не вдалося опитати lobby"))
		res.Checked = errorsIsNotFound(err)
	default:
		res.Checked = true
		want, wantUDP := s.hostIP, s.UDPPort()
		switch {
		case room.HostTailscaleIP != want:
			res.Problem = "lobby віддає гостям IP «" + room.HostTailscaleIP + "», а тунель слухає на " + want + " — гості підключаються в порожнечу (перезапусти P2P)"
		case room.HostPort != s.hostPort:
			res.Problem = "lobby віддає гостям порт " + room.HostPort + ", а тунель слухає на " + s.hostPort
		case room.UDPPort != wantUDP:
			res.Problem = "голосовий UDP у lobby (" + orDash(room.UDPPort) + ") не збігається з тунелем (" + orDash(wantUDP) + ")"
		default:
			res.OK = true
		}
	}
	s.selfMu.Lock()
	s.selfAt, s.selfRes = time.Now(), res
	s.selfMu.Unlock()
	return res
}

func errorsIsNotFound(err error) bool { return errors.Is(err, ErrAddressNotFound) }

func orDash(v string) string {
	if v == "" {
		return "вимкнено"
	}
	return v
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// HostLive — повна жива картина одного хоста для вкладки «Мережа».
type HostLive struct {
	Active       bool            `json:"active"`
	Subdomain    string          `json:"subdomain"`
	Address      string          `json:"address"`
	Alive        bool            `json:"alive"`
	TunnelIP     string          `json:"tunnelIp,omitempty"`
	LocalPort    string          `json:"localPort,omitempty"`
	UptimeSec    int64           `json:"uptimeSec"`
	Guests       int             `json:"guests"`
	Access       string          `json:"access,omitempty"`
	Disabled     bool            `json:"disabled,omitempty"`
	PublishedAt  int64           `json:"publishedAt,omitempty"`
	PublishError string          `json:"publishError,omitempty"`
	LocalGameOK  bool            `json:"localGameOk"`
	LocalGameErr string          `json:"localGameErr,omitempty"`
	UDPPort      string          `json:"udpPort,omitempty"`
	UDPError     string          `json:"udpError,omitempty"`
	UDP          UDPStats        `json:"udp"`
	VoiceProbe   VoiceProbe      `json:"voiceProbe"`
	VoiceGuests  []VoiceGuest    `json:"voiceGuests"`
	Self         SelfCheckResult `json:"self"`
}

// VoiceGuest — гравець, який реально зайшов через P2P, і стан його голосового UDP.
type VoiceGuest struct {
	GuestIP     string `json:"guestIp"`
	RemoteAddr  string `json:"remoteAddr,omitempty"`
	ConnectedAt int64  `json:"connectedAt"`
	State       string `json:"state"` // ok | silent | no-udp
	PktsOut     int64  `json:"pktsOut"`
	PktsIn      int64  `json:"pktsIn"`
}

// Live збирає знімок.
func (s *HostSession) Live(withSelfCheck, forceSelf bool) HostLive {
	alive := true
	select {
	case <-s.closed:
		alive = false
	default:
	}
	l := HostLive{
		Active:       true,
		Subdomain:    s.Subdomain,
		Address:      s.Address,
		Alive:        alive,
		TunnelIP:     s.hostIP,
		LocalPort:    s.LocalPort,
		UptimeSec:    int64(time.Since(s.started).Seconds()),
		Guests:       len(s.Connections()),
		Access:       s.Access(),
		Disabled:     s.Disabled,
		PublishedAt:  s.pubAt.Load(),
		UDPPort:      s.UDPPort(),
		UDP:          s.UDPStatsSnapshot(),
		LocalGameErr: "",
	}
	if e := s.UDPError(); e != nil {
		l.UDPError = e.Error()
	}
	if v, _ := s.pubErr.Load().(string); v != "" {
		l.PublishError = v
	}
	if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", s.LocalPort), 800*time.Millisecond); err != nil {
		l.LocalGameErr = explainLocalDial(err)
	} else {
		_ = c.Close()
		l.LocalGameOK = true
	}
	voicePeers := s.VoicePeers()
	l.VoiceGuests = mergeVoiceGuests(s.Connections(), voicePeers)
	if withSelfCheck {
		l.VoiceProbe = s.VoiceProbe()
		l.Self = s.SelfCheck(forceSelf)
	} else {
		s.selfMu.Lock()
		l.Self = s.selfRes
		s.selfMu.Unlock()
	}
	return l
}

// mergeVoiceGuests зіставляє TCP-гостей (реально зайшли в гру) з їхніми UDP-сесіями голосу.
func mergeVoiceGuests(guests []HostConnection, peers []UDPPeer) []VoiceGuest {
	byIP := make(map[string]*VoiceGuest, len(guests))
	order := make([]string, 0, len(guests))
	for _, g := range guests {
		if g.GuestIP == "" {
			continue
		}
		if _, ok := byIP[g.GuestIP]; !ok {
			byIP[g.GuestIP] = &VoiceGuest{GuestIP: g.GuestIP, RemoteAddr: g.RemoteAddr, ConnectedAt: g.ConnectedAt, State: "no-udp"}
			order = append(order, g.GuestIP)
		}
	}
	for _, p := range peers {
		g := byIP[p.IP]
		if g == nil {
			continue
		}
		g.PktsOut += p.PktsOut
		g.PktsIn += p.PktsIn
	}
	out := make([]VoiceGuest, 0, len(order))
	for _, ip := range order {
		g := byIP[ip]
		switch {
		case g.PktsIn > 0:
			g.State = "ok"
		case g.PktsOut > 0:
			g.State = "silent"
		}
		out = append(out, *g)
	}
	return out
}

func explainLocalDial(err error) string {
	m := strings.ToLower(err.Error())
	if strings.Contains(m, "refused") || strings.Contains(m, "actively") {
		return "Minecraft-сервер не слухає цей порт (не запущений, ще вантажиться або працює на іншому порту)"
	}
	if strings.Contains(m, "timeout") || strings.Contains(m, "deadline") {
		return "Minecraft-сервер не відповів вчасно (завис або перевантажений)"
	}
	return err.Error()
}
