package main

import (
	"testing"

	"shaurma-launcher-backend/internal/model"
)

// Однаковий скін із плащем Mojang і з плащем Шаурми — різні пресети.
func TestCapeMatcherChecksCapeSystem(t *testing.T) {
	for _, c := range []struct {
		licensed        bool
		source, active  string
		system, capeID  string
		decided, wantOK bool
	}{
		{true, "mojang", "", "mojang", "", true, true},
		{true, "mojang", "", "shaurma", "s1", true, false},
		{true, "shaurma", "s1", "mojang", "", true, false},
		{true, "shaurma", "s1", "shaurma", "s1", true, true},
		{true, "shaurma", "s1", "shaurma", "s2", true, false},
		{true, "shaurma", "s1", "", "", true, false},
		{true, "mojang", "", "", "", true, true},
		{false, "shaurma", "s1", "", "", false, false},
	} {
		decided, ok := capeMatcherFor(c.licensed, c.source, c.active)(model.SkinPreset{CapeSystem: c.system, ShaurmaCapeID: c.capeID})
		if decided != c.decided || ok != c.wantOK {
			t.Errorf("%+v: decided=%v ok=%v", c, decided, ok)
		}
	}
}
