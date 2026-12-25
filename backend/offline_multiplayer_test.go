package main

import (
	"testing"

	"shaurma-launcher-backend/internal/model"
)

func TestOfflineMultiplayerJVMArgs(t *testing.T) {
	offline := model.Account{Type: "offline"}
	licensed := model.Account{Type: "microsoft", IsLicensed: true, AccessToken: "t"}
	agent := []string{"-javaagent:/x/" + authlibInjectorJarName + "=http://127.0.0.1:1"}
	for _, c := range []struct {
		name    string
		account model.Account
		version string
		args    []string
		want    int
	}{
		{"1.16.4", offline, "1.16.4", nil, 4},
		{"1.16.5", offline, "1.16.5", nil, 4},
		{"інша версія", offline, "1.20.1", nil, 0},
		{"ліцензія", licensed, "1.16.5", nil, 0},
		{"з інжектором", offline, "1.16.5", agent, 0},
	} {
		if got := offlineMultiplayerJVMArgs(c.account, c.version, c.args); len(got) != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
