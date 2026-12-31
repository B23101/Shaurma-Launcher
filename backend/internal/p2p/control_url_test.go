package p2p

import "testing"

func TestResolveControlURL(t *testing.T) {
	serverControlURL.Store(nil)
	const fb = "https://vpn.example.org"
	if got := resolveControlURL(fb); got != fb {
		t.Fatalf("без адреси від сервера: %q", got)
	}
	for _, bad := range []string{"", "http://vpn.example.org:45660", "https://", "https://u:p@vpn.example.org", "https://vpn.example.org/x", "::bad"} {
		rememberServerControlURL(bad)
		if got := resolveControlURL(fb); got != fb {
			t.Fatalf("некоректну %q прийнято: %q", bad, got)
		}
	}
	rememberServerControlURL("https://vpn.example.org:45660/")
	if got := resolveControlURL(fb); got != "https://vpn.example.org:45660" {
		t.Fatalf("адреса від сервера: %q", got)
	}
	rememberServerControlURL("") // відповідь без цього поля — лишається попередня
	if got := resolveControlURL(fb); got != "https://vpn.example.org:45660" {
		t.Fatalf("після порожнього: %q", got)
	}
	serverControlURL.Store(nil)
}
