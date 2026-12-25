package modmatch

import "testing"

func TestSameProject(t *testing.T) {
	const name = "Explosion Overhaul: A new level of destruction"
	for _, c := range []struct {
		name, authors, title, by string
		want                     bool
	}{
		{name, "Vinlanx", "Explosion Overhaul: A New Level of Destruction", "vinlanx", true},
		{name, "Vinlanx", "Explosion Overhaul", "LuckyMcDev", false},
		{name, "Vinlanx", name, "SomeoneElse", false},
		{name, "", name, "Vinlanx", false},
		{"Create", "simibubi, Team", "Create", "simibubi", true},
	} {
		if got := SameProject(c.name, c.authors, c.title, c.by); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
