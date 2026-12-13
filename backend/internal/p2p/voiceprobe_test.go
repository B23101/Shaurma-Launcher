package p2p

import (
	"net"
	"strconv"
	"testing"
)

func TestProbeVoicePortLiveListener(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 64)
		_, _, _ = pc.ReadFrom(buf)
	}()
	port := strconv.Itoa(pc.LocalAddr().(*net.UDPAddr).Port)

	res := probeVoicePort(port)
	if !res.Checked {
		t.Fatal("перевірка мала відбутися")
	}
	if !res.Listening {
		t.Fatalf("живий UDP-порт виглядає закритим: %q", res.Detail)
	}
}

func TestProbeVoicePortClosed(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	port := strconv.Itoa(pc.LocalAddr().(*net.UDPAddr).Port)
	_ = pc.Close()

	res := probeVoicePort(port)
	if !res.Checked {
		t.Fatal("перевірка мала відбутися")
	}
	if res.Listening {
		t.Fatalf("закритий UDP-порт виглядає живим: %q", res.Detail)
	}
}

func TestMergeVoiceGuestsStates(t *testing.T) {
	guests := []HostConnection{
		{GuestIP: "100.64.0.2", RemoteAddr: "100.64.0.2:50000", ConnectedAt: 1000},
		{GuestIP: "100.64.0.3", RemoteAddr: "100.64.0.3:50001", ConnectedAt: 2000},
		{GuestIP: "100.64.0.4", RemoteAddr: "100.64.0.4:50002", ConnectedAt: 3000},
	}
	peers := []UDPPeer{
		{IP: "100.64.0.2", Addr: "100.64.0.2:6000", PktsOut: 12, PktsIn: 8},
		{IP: "100.64.0.3", Addr: "100.64.0.3:6001", PktsOut: 5, PktsIn: 0},
	}

	got := mergeVoiceGuests(guests, peers)
	if len(got) != 3 {
		t.Fatalf("очікували 3 гравці, отримали %d", len(got))
	}
	want := map[string]string{"100.64.0.2": "ok", "100.64.0.3": "silent", "100.64.0.4": "no-udp"}
	for _, g := range got {
		if want[g.GuestIP] != g.State {
			t.Errorf("%s: стан %q, очікували %q", g.GuestIP, g.State, want[g.GuestIP])
		}
	}
}
