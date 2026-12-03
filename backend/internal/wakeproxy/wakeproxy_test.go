package wakeproxy

import (
	"bufio"
	"bytes"
	"net"
	"strings"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/minecraft"
)

func TestStatusAndJoin(t *testing.T) {
	joined := make(chan string, 2)
	p, err := Listen("127.0.0.1:0", Texts{MOTD: "Сервер спить", Starting: "Сервер запускається", Version: "Shaurma"}, 20,
		func(n string) { joined <- n })
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	addr := p.Addr().String()

	st := minecraft.PingMinecraftServer(addr, 2*time.Second)
	if !st.Online || !strings.Contains(st.Motd, "Сервер спить") || st.MaxPlayers != 20 {
		t.Fatalf("пінг: %+v", st)
	}

	login := func(nick string) string {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		hs := appendVarInt(nil, 0x00)
		hs = appendVarInt(hs, 767)
		hs = appendString(hs, "localhost")
		hs = append(hs, 0x63, 0xdd)
		hs = appendVarInt(hs, 2)
		ls := appendVarInt(nil, 0x00)
		ls = appendString(ls, nick)
		var buf bytes.Buffer
		buf.Write(appendVarInt(nil, int32(len(hs))))
		buf.Write(hs)
		buf.Write(appendVarInt(nil, int32(len(ls))))
		buf.Write(ls)
		_, _ = c.Write(buf.Bytes())
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		body, err := readPacket(bufio.NewReader(c))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	if msg := login("Bogdan"); !strings.Contains(msg, "Сервер запускається") {
		t.Fatalf("відключення: %q", msg)
	}
	select {
	case n := <-joined:
		if n != "Bogdan" {
			t.Fatalf("нік %q", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnJoin не викликано")
	}
	login("Друг") // друга спроба — лише текст, без повторного запуску
	select {
	case n := <-joined:
		t.Fatalf("повторний OnJoin: %q", n)
	case <-time.After(300 * time.Millisecond):
	}
	if st := minecraft.PingMinecraftServer(addr, 2*time.Second); !strings.Contains(st.Motd, "запускається") {
		t.Fatalf("після спроби входу MOTD має казати, що сервер запускається: %+v", st)
	}
}
