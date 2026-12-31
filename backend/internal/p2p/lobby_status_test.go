package p2p

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/outage"
)

func lobbyServer(t *testing.T, status int, body string) *LobbyClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewLobbyClient(srv.URL, "token-1234567890abcdef")
}

func TestClaimNotConfiguredGivesHumanMessage(t *testing.T) {
	c := lobbyServer(t, http.StatusServiceUnavailable,
		`{"error":"p2p_not_configured","errorMessage":"P2P не налаштований на сервері: немає Headscale"}`)

	_, err := c.ClaimAddress(context.Background(), "prlool", strings.Repeat("a", 32))
	if err == nil {
		t.Fatal("очікували помилку")
	}
	msg := err.Error()
	if !strings.Contains(msg, "вимкнено на сервері") {
		t.Errorf("у тексті немає пояснення про вимкнений сервер: %q", msg)
	}
	if strings.Contains(msg, "Headscale") {
		t.Errorf("гравцю показано нутрощі сервера: %q", msg)
	}
	if strings.Contains(msg, "HTTP 503") || strings.Contains(msg, "HTTP 500") {
		t.Errorf("користувачу не має показуватись голий HTTP-код: %q", msg)
	}
}

func TestClaimUpstreamErrorHidesServerInternals(t *testing.T) {
	c := lobbyServer(t, http.StatusBadGateway,
		`{"error":"p2p_headscale_error","errorMessage":"Headscale відмовив у видачі ключа (HTTP 401)"}`)

	_, err := c.ClaimAddress(context.Background(), "prlool", strings.Repeat("a", 32))
	if err == nil {
		t.Fatal("очікували помилку")
	}
	if msg := err.Error(); strings.Contains(msg, "Headscale") || strings.Contains(msg, "401") || !strings.Contains(msg, outage.Down.Text()) {
		t.Errorf("гравець має бачити лише, що збій на сервері: %q", msg)
	}
}

func TestClaimRateLimitedMessage(t *testing.T) {
	c := lobbyServer(t, http.StatusTooManyRequests, `{"error":"Забагато активних адрес на цей лаунчер (максимум 5)."}`)
	_, err := c.ClaimAddress(context.Background(), "prlool", strings.Repeat("a", 32))
	if err == nil {
		t.Fatal("очікували помилку")
	}
	if !strings.Contains(err.Error(), "максимум 5") {
		t.Errorf("429 має нести повідомлення сервера: %q", err.Error())
	}

	c = lobbyServer(t, http.StatusTooManyRequests, ``)
	_, err = c.ClaimAddress(context.Background(), "prlool", strings.Repeat("a", 32))
	if err == nil || !strings.Contains(err.Error(), "зачекайте") {
		t.Errorf("429 без пояснення має давати пораду зачекати: %v", err)
	}
}

// TestHostUpdateForbiddenKeepsServerMessage — чужий ownerSecret: worker віддає 403 з поясненням.
func TestHostUpdateForbiddenKeepsServerMessage(t *testing.T) {
	c := lobbyServer(t, http.StatusForbidden, `{"error":"Невірний ownerSecret — це не ваша адреса"}`)

	_, err := c.HostUpdate(context.Background(), HostUpdateRequest{
		Subdomain: "prlool-482917", OwnerSecret: strings.Repeat("b", 32),
		HostIP: "100.64.0.5", HostPort: "25565",
	})
	if err == nil {
		t.Fatal("очікували помилку")
	}
	if !strings.Contains(err.Error(), "не ваша адреса") {
		t.Errorf("текст 403 загубився: %q", err.Error())
	}
}

func TestFetchStatusParsesNotConfigured(t *testing.T) {
	c := lobbyServer(t, http.StatusOK,
		`{"configured":false,"roomDomain":"play.shaurma-launcher.org","reason":"На сервері не налаштований Headscale"}`)

	st, err := c.FetchStatus(context.Background())
	if err != nil {
		t.Fatalf("FetchStatus: %v", err)
	}
	if st.Configured {
		t.Error("configured має бути false")
	}
	if st.Reason == "" {
		t.Error("reason має бути заповнений, щоб UI показав пояснення")
	}
	if st.RoomDomain != "play.shaurma-launcher.org" {
		t.Errorf("roomDomain: отримано %q", st.RoomDomain)
	}
}

// TestGetStatusNetworkErrorNotDisabled — мережева помилка НЕ має виглядати як «фічу вимкнено».
func TestGetStatusNetworkErrorNotDisabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	baseURL := srv.URL
	srv.Close()

	api := NewAPI(t.TempDir(), func() string { return "token-1234567890abcdef" }, func() string { return baseURL })
	st := api.GetStatus(false, true, "")
	if st.DisabledByUser {
		t.Error("DisabledByUser має бути false (користувач нічого не вимикав)")
	}
	if !st.Configured {
		t.Error("при мережевій помилці фічу НЕ можна вважати вимкненою")
	}
	if st.Reason == "" {
		t.Error("причина має бути вказана")
	}
}

// TestGetStatusDisabledByUser — вимикач у налаштуваннях.
func TestGetStatusDisabledByUser(t *testing.T) {
	called := false
	api := NewAPI(t.TempDir(), func() string { return "t" }, func() string { called = true; return "https://example.invalid" })

	st := api.GetStatus(true, true, "")
	if !st.DisabledByUser {
		t.Error("DisabledByUser має бути true")
	}
	if st.Configured {
		t.Error("вимкнена фіча не може бути configured")
	}
	if called {
		t.Error("при вимкненій фічі не має бути жодних мережевих запитів")
	}
}
