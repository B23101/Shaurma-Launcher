package skinproxy

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

// Гра в пісочниці отримує не справжній токен акаунта, а тимчасову перепустку. Вона діє лише на цьому проксі,
// лише для входу на сервери й читання налаштувань профілю, і лише поки гра запущена.

const guardPrefix = "shaurma-sandbox-"

var guards = struct {
	sync.RWMutex
	m map[string]string // перепустка → справжній токен
}{m: map[string]string{}}

// Guard видає перепустку замість токена. release скасовує її.
func Guard(token string) (pass string, release func(), err error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	pass = guardPrefix + hex.EncodeToString(b)
	guards.Lock()
	guards.m[pass] = token
	guards.Unlock()
	return pass, func() {
		guards.Lock()
		delete(guards.m, pass)
		guards.Unlock()
	}, nil
}

func guarded(pass string) (string, bool) {
	guards.RLock()
	defer guards.RUnlock()
	t, ok := guards.m[pass]
	return t, ok
}

// guardAllowed — що дозволено за перепусткою. Змінити скін, плащ, нік чи список заблокованих мод не може.
func guardAllowed(method, path string) bool {
	switch method + " " + path {
	case "POST /sessionserver/session/minecraft/join",
		"GET /minecraftservices/player/attributes", "POST /minecraftservices/player/certificates",
		"GET /minecraftservices/privileges", "GET /minecraftservices/privacy/blocklist",
		"GET /minecraftservices/minecraft/profile", "GET /minecraftservices/publickeys":
		return true
	}
	return false
}

// unwrapGuard підставляє справжній токен. ok=false — запит слід відхилити.
func unwrapGuard(r *http.Request, body []byte) (auth string, out []byte, ok bool) {
	auth, out = r.Header.Get("Authorization"), body
	pass := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer"))
	inBody := bytes.Contains(body, []byte(guardPrefix))
	if !strings.HasPrefix(pass, guardPrefix) && !inBody {
		return auth, body, true
	}
	if !guardAllowed(r.Method, r.URL.Path) {
		return "", nil, false
	}
	if strings.HasPrefix(pass, guardPrefix) {
		token, known := guarded(pass)
		if !known {
			return "", nil, false
		}
		auth = "Bearer " + token
	}
	if inBody {
		var m map[string]any
		if json.Unmarshal(body, &m) != nil {
			return "", nil, false
		}
		p, _ := m["accessToken"].(string)
		token, known := guarded(p)
		if !known {
			return "", nil, false
		}
		m["accessToken"] = token
		b, err := json.Marshal(m)
		if err != nil {
			return "", nil, false
		}
		out = b
	}
	return auth, out, true
}
