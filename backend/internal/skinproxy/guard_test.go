package skinproxy

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	pass, release, err := Guard("REAL")
	if err != nil {
		t.Fatal(err)
	}
	join := httptest.NewRequest("POST", "/sessionserver/session/minecraft/join", nil)
	_, body, ok := unwrapGuard(join, []byte(`{"accessToken":"`+pass+`","serverId":"x"}`))
	if !ok || !strings.Contains(string(body), `"REAL"`) || !strings.Contains(string(body), `"serverId":"x"`) {
		t.Fatalf("%v %s", ok, body)
	}
	r := httptest.NewRequest("POST", "/minecraftservices/player/certificates", nil)
	r.Header.Set("Authorization", "Bearer "+pass)
	if auth, _, ok := unwrapGuard(r, nil); !ok || auth != "Bearer REAL" {
		t.Fatal(auth, ok)
	}
	for _, x := range [][2]string{{"POST", "/minecraftservices/minecraft/profile/skins"}, {"PUT", "/minecraftservices/minecraft/profile/name/Hacker"}, {"PUT", "/minecraftservices/privacy/blocklist"}} {
		r := httptest.NewRequest(x[0], x[1], nil)
		r.Header.Set("Authorization", "Bearer "+pass)
		if _, _, ok := unwrapGuard(r, nil); ok {
			t.Errorf("%v дозволено", x)
		}
	}
	release()
	if _, _, ok := unwrapGuard(join, []byte(`{"accessToken":"`+pass+`"}`)); ok {
		t.Fatal("перепустка діє після виходу з гри")
	}
	plain := httptest.NewRequest("POST", "/minecraftservices/minecraft/profile/skins", nil)
	plain.Header.Set("Authorization", "Bearer normal")
	if auth, _, ok := unwrapGuard(plain, nil); !ok || auth != "Bearer normal" {
		t.Fatal("звичайний запуск зламано")
	}
}
