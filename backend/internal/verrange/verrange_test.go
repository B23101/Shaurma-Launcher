package verrange

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		expr, v string
		want    bool
	}{
		{"", "1.20.1", true}, {"*", "24w10a", true},
		{"1.21.1+", "1.21.1", true}, {"1.21.1+", "1.21.4", true}, {"1.21.1+", "26.1", true}, {"1.21.1+", "1.21", false}, {"1.21.1+", "1.20.6", false},
		{"1.20-1.20.6", "1.20.4", true}, {"1.20-1.20.6", "1.21", false},
		{"<1.19", "1.18.2", true}, {"<1.19", "1.19", false}, {">=1.20", "1.20", true},
		{"1.21.x", "1.21.4", true}, {"1.21", "1.21.1", true}, {"1.21", "1.20.1", false},
		{"1.20.1", "1.20.1", true}, {"1.20.1", "1.20.2", false},
		{"1.21+, !1.21.4", "1.21.4", false}, {"1.21+, !1.21.4", "1.21.3", true},
		{"!1.16-1.16.5", "1.20.1", true}, {"!1.16-1.16.5", "1.16.3", false},
		{"1.20.1, 1.21.1+", "1.20.1", true}, {"1.20.1, 1.21.1+", "1.20.4", false},
		{"1.21+", "24w10a", false},
	}
	for _, c := range cases {
		if got := Match(c.expr, c.v); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.expr, c.v, got, c.want)
		}
	}
	for _, bad := range []string{"abc", "1.2a+", "-1.20", "!", ">"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) мав дати помилку", bad)
		}
	}
}
