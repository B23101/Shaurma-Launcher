package main

import "testing"

func TestShouldHideOnClose(t *testing.T) {
	for reply, want := range map[string]bool{
		`{"action":"hide"}`: true, "hide": true,
		`{"action":"close"}`: false, "close": false, "": false, "invalid": false,
	} {
		if got := shouldHideOnClose(reply); got != want {
			t.Errorf("shouldHideOnClose(%q) = %v, want %v", reply, got, want)
		}
	}
}
