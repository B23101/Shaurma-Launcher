package minecraft

import (
	"strings"
	"testing"
)

func TestServerJoinArgs(t *testing.T) {
	for _, c := range []struct{ mc, addr, want string }{
		{"1.20.1", "localhost:25566", "--quickPlayMultiplayer localhost:25566"},
		{"26.1", "localhost", "--quickPlayMultiplayer localhost"},
		{"23w14a", "localhost", "--quickPlayMultiplayer localhost"},
		{"1.19.2", "localhost:25566", "--server localhost --port 25566"},
		{"1.7.10", "play.example.com", "--server play.example.com --port 25565"},
	} {
		if got := strings.Join(serverJoinArgs(c.mc, c.addr), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.mc, got, c.want)
		}
	}
}
