package main

import "testing"

func TestLaunchArgJoinsUnquotedPackID(t *testing.T) {
	reset := func() { launchPackID, launchAccountID, launchAutoJoinServer, launchWorld = "", "", "", "" }
	defer reset()
	for _, args := range [][]string{
		{"x.exe", "--launch", "Снайпера", "дикий", "захід", "--account", "a"},
		{"x.exe", "--launch", "Снайпера дикий захід", "--account", "a"},
	} {
		reset()
		if got := parseLaunchArg(args); got != "Снайпера дикий захід" || launchAccountID != "a" {
			t.Errorf("%v → %q %q", args, got, launchAccountID)
		}
	}
	if got := parseLaunchLinkArg([]string{"x", "shaurma://launch/p?world=a"}); got == "" {
		t.Error("посилання не розпізнано")
	}
}
