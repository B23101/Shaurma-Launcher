package mods

import "testing"

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"Sodium-0.5.8.jar":           "Sodium-0.5.8.jar",
		"ImmediatelyFast%2B1.20.jar": "ImmediatelyFast+1.20.jar",
		"../../evil.jar":             ".._.._evil.jar",
		`..\..\evil.jar`:             ".._.._evil.jar",
		"mod.jar:hidden":             "mod.jar_hidden",
		`a<b>c"d|e?f*g.jar`:          "a_b_c_d_e_f_g.jar",
		"line\nbreak.jar":            "line_break.jar",
		"CON.jar":                    "_CON.jar",
		"nul":                        "_nul",
		"trailing.jar. ":             "trailing.jar",
		"..":                         "_",
		"":                           "_",
	}
	for in, want := range cases {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeFileNameOr(t *testing.T) {
	if got := SafeFileNameOr("   ", "fallback.jar"); got != "fallback.jar" {
		t.Fatal(got)
	}
	if got := SafeFileNameOr(" mod.jar ", "fallback.jar"); got != "mod.jar" {
		t.Fatal(got)
	}
}
