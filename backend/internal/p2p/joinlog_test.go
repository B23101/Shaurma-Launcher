package p2p

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"

	"tailscale.com/ipn/ipnstate"
)

func TestJoinLogKeepsReason(t *testing.T) {
	dir := t.TempDir()
	log := newJoinLog(dir)
	changes := 0
	log.changed = func() { changes++ }

	try := log.begin("g1", "Prlool-482917.play.shaurma-launcher.org")
	try.fail(RejHostNoResponse, "dial tcp 100.64.0.9:25565: i/o timeout", "dial tcp 100.64.0.9:25565: i/o timeout", "")
	try.ok(false) // підсумок спроби лише один
	log.explain("prlool-482917", "хоста prlool-482917 немає, наш IP 203.0.113.7")
	log.begin("g2", "other-111111").ok(true)

	got := log.recent()
	if len(got) != 2 || got[0].State != JoinOK || !got[0].Local {
		t.Fatalf("%+v", got)
	}
	bad := got[1]
	if bad.State != JoinFailed || bad.Reason != "hostNoResponse" || bad.Address != "prlool-48••••" {
		t.Errorf("%+v", bad)
	}
	if want := []string{"dial tcp 100.64.0.9:25565: i/o timeout", "хоста prlool-48•••• немає, наш IP ‹IP›"}; fmt.Sprint(bad.Details) != fmt.Sprint(want) {
		t.Errorf("%q", bad.Details)
	}
	if changes != 5 {
		t.Errorf("сповіщень про зміни: %d", changes)
	}

	log.begin("g3", "slow-222222") // лаунчер закрили посеред входу
	again := newJoinLog(dir)
	if got := again.recent(); len(got) != 3 || got[0].State != JoinFailed {
		t.Errorf("після перезапуску: %+v", got)
	}
	for i := range joinLogMax + 5 {
		again.begin(fmt.Sprint(i), "x-333333")
	}
	if len(again.recent()) != joinLogMax {
		t.Errorf("журнал росте: %d", len(again.recent()))
	}
	again.clear()
	if len(newJoinLog(dir).recent()) != 0 {
		t.Error("очищений журнал не повертається з диска")
	}
	var none *joinLog
	none.begin("g", "a-1").fail(RejInternal) // без журналу вхід працює
	none.explain("a-1", "x")
}

func TestCleanDetail(t *testing.T) {
	for in, want := range map[string]string{
		"read tcp 192.168.1.5:5000->1.2.3.4:443":            "read tcp ‹IP›:5000->‹IP›:443",
		"dial tcp [2a02:1810::7]:443: refused":              "dial tcp ‹IP›:443: refused",
		"listen 127.0.0.2:25565: in use":                    "listen 127.0.0.2:25565: in use",
		"о 12:30:45 не відповів":                            "о 12:30:45 не відповів",
		`{"authKey":"abc"} tskey-auth-xyz`:                  `{"authKey":"***"} tskey-***`,
		"рядок\nдругий   рядок " + strings.Repeat("a", 500): "рядок другий рядок " + strings.Repeat("a", 381) + "…",
	} {
		if got := cleanDetail(in); got != want {
			t.Errorf("%q → %q, очікували %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"localhost": "localhost", "a-12": "a-12", "x-1234567890\x00FML2": "x-12••••••••"} {
		if got := maskAddress(in); got != want {
			t.Errorf("%q → %q, очікували %q", in, got, want)
		}
	}
}

func TestExplainJoinErr(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"адреси немає":        {withReason(RejHostOffline, &LobbyError{Status: 404, Text: "x"}), "адреси НЕМАЄ"},
		"мережа не піднялась": {withReason(RejNetworkDown, errors.New("lookup vpn: no such host")), "DNS"},
		"хост мовчить":        {withReason(RejHostNoResponse, errors.New("i/o timeout")), "ТАЙМ-АУТ"},
	} {
		if got := explainJoinErr(c.err); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := dialVerdict(&ipnstate.Status{BackendState: "Running"}, "100.64.0.1"); !strings.Contains(got, "уже вийшов") {
		t.Error(got)
	}
}

func TestNetReport(t *testing.T) {
	a := NewAPI(t.TempDir(), func() string { return "" }, func() string { return "" })
	if got := a.NetReport(true, false); got.State != NetOff || got.Hosts == nil || got.Rooms == nil || got.Joins == nil {
		t.Errorf("вимкнено: %+v", got)
	}
	if got := a.NetReport(false, false); got.State != NetIdle {
		t.Errorf("ще не знадобився: %+v", got)
	}
	a.netSeen = netSeen{NetNoControl, "dial tcp 203.0.113.7:443: timeout"}
	if got := a.NetReport(false, false); got.State != NetBroken || got.Reason != NetNoControl || strings.Contains(got.Detail, "203.0") {
		t.Errorf("сервер мовчить: %+v", got)
	}
	a.guest, a.guestErr = NewGuestService(GuestConfig{}), &net.OpError{Op: "listen", Err: errors.New("only one usage of each socket address")}
	if got := a.NetReport(false, false); got.Reason != NetPortBusy || !strings.Contains(got.Detail, "ПОРТ ЗАЙНЯТИЙ") {
		t.Errorf("порт зайнято: %+v", got)
	}
	a.guestErr = nil
	a.guest.nodeErr = errors.New("context deadline exceeded")
	if got := a.NetReport(false, false); got.Reason != "networkDown" {
		t.Errorf("вузол не піднявся: %+v", got)
	}

	a.joins.begin("1", "a-111111").fail(RejOnlyFriends)
	if got := a.NetReport(false, false).Health(); got.Fail != "onlyFriends" || got.FailAt == 0 {
		t.Errorf("останній збій: %+v", got)
	}
	a.joins.begin("2", "a-111111").ok(false)
	if got := a.NetReport(false, false).Health(); got.Fail != "" {
		t.Errorf("після вдалого входу збою немає: %+v", got)
	}
}
