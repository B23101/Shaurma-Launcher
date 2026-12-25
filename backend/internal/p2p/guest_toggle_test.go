package p2p

import "testing"

func newTestAPI(t *testing.T) *API {
	t.Helper()
	return NewAPI(t.TempDir(), func() string { return "token-1234567890abcdef" }, func() string { return "https://example.invalid" })
}

func TestStopGuestServiceIsIdempotent(t *testing.T) {
	api := newTestAPI(t)
	if err := api.StopP2PGuestService(); err != nil {
		t.Fatalf("StopP2PGuestService на незапущеному сервісі: %v", err)
	}
	if err := api.SetGuestEnabled(false); err != nil {
		t.Fatalf("SetGuestEnabled(false) на незапущеному сервісі: %v", err)
	}
	api.mu.Lock()
	started := api.guestStarted
	guest := api.guest
	api.mu.Unlock()
	if started || guest != nil {
		t.Error("після вимкнення стан має бути скинутий: інакше фічу не можна буде увімкнути назад")
	}
}

// TestStopGuestServiceAllowsRestart: після зупинки гостьовий сервіс можна запустити знову.
func TestStopGuestServiceAllowsRestart(t *testing.T) {
	api := newTestAPI(t)
	api.mu.Lock()
	api.guestStarted = true
	api.mu.Unlock()

	if err := api.StopP2PGuestService(); err != nil {
		t.Fatalf("StopP2PGuestService: %v", err)
	}
	api.mu.Lock()
	started := api.guestStarted
	api.mu.Unlock()
	if started {
		t.Error("після Stop прапорець guestStarted має бути false — інакше SetGuestEnabled(true) ніколи не підніме слухач знову")
	}
}
