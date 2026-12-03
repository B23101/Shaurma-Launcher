package main

import (
	"errors"
	"shaurma-launcher-backend/internal/skinproxy"
	"strings"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/model"
)

func TestSkinProxyFailureFallbackByAccount(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account model.Account
		direct  bool
	}{
		{"offline", model.Account{Type: "offline"}, true},
		{"offline placeholder", model.Account{Type: "offline", AccessToken: "0"}, true},
		{"microsoft", model.Account{Type: "microsoft", AccessToken: "synthetic-session"}, false},
		{"licensed without token", model.Account{IsLicensed: true}, false},
		{"mislabelled game token", model.Account{Type: "offline", AccessToken: "synthetic-session"}, false},
		{"refresh token", model.Account{Type: "offline", RefreshToken: "synthetic-refresh"}, false},
		{"ms token", model.Account{Type: "offline", MsAccessToken: "synthetic-ms"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newSkinsTestApp(t, false)
			authlibLocalProxyFn = func(*App, string, string, []string) (string, string, error) {
				return "", "", errors.New("local proxy unavailable")
			}
			args := a.prepareOfflineAccount(tc.account, "build", t.TempDir())
			if tc.direct {
				if !hasAgent(args) || !strings.Contains(args[0], "=https://skin-test.invalid/api/yggdrasil/") {
					t.Fatalf("offline fallback missing: %v", args)
				}
			} else if len(args) != 0 {
				t.Fatalf("credential-bearing account got remote agent: %v", args)
			}
		})
	}
}

func TestSkinProxyRestartsAfterLocalServerStops(t *testing.T) {
	a := newSkinsTestApp(t, false)
	account := model.Account{Type: "microsoft", IsLicensed: true, AccessToken: "synthetic-session"}
	if args := a.prepareOfflineAccount(account, "build", t.TempDir()); !hasAgent(args) {
		t.Fatal("initial local proxy missing")
	}
	previous := skinproxy.Current()
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		if previous.Dead() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed proxy not marked dead")
		}
		time.Sleep(time.Millisecond)
	}
	args := a.prepareOfflineAccount(account, "build", t.TempDir())
	if !hasAgent(args) || !strings.Contains(args[0], "=http://127.0.0.1:") {
		t.Fatalf("restart did not use loopback: %v", args)
	}
	if skinproxy.Current() == previous {
		t.Fatal("closed proxy reused")
	}
}
