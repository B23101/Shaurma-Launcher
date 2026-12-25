package skinproxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfflinePrivileges(t *testing.T) {
	p := &Proxy{port: 12345}
	for _, auth := range []string{"", "Bearer", "Bearer ", "Bearer 0"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:12345/minecraftservices/privileges", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"multiplayerServer":{"enabled":true}`) {
			t.Errorf("%q: %d %s", auth, rec.Code, rec.Body.String())
		}
	}
}
