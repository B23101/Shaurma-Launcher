package main

import (
	"testing"
	"time"

	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/p2p"
)

func TestClassifyServerPingP2PReject(t *testing.T) {
	addr := "snipers-shaurma-174013." + p2p.PlaySuffix
	motd := "§c● §7" + p2p.RejectText(p2p.RejHostOffline)
	res := classifyServerPing(addr, minecraft.ServerPing{Online: true, Version: p2p.RejectTitle, Motd: motd}, 40*time.Millisecond)
	if res.Online || res.State != "hostOffline" || !res.P2P || res.Players != 0 || res.Motd != "" {
		t.Fatalf("відмова P2P має бути офлайном із причиною: %+v", res)
	}
	ok := classifyServerPing(addr, minecraft.ServerPing{Online: true, Version: "1.20.1", Players: 2, MaxPlayers: 8}, 55*time.Millisecond)
	if !ok.Online || ok.State != "online" || !ok.P2P || ok.LatencyMS != 55 {
		t.Fatalf("живий P2P-хост: %+v", ok)
	}
	off := classifyServerPing("localhost:65017", minecraft.ServerPing{Online: false, Error: "x"}, time.Second)
	if off.Online || off.State != "offline" || off.P2P {
		t.Fatalf("звичайний офлайн: %+v", off)
	}
}
