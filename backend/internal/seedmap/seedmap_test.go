package seedmap

import "testing"

// Координати взято зі справжнього світу 1.20.1: гра згенерувала структури саме тут.
func TestMatchesRealWorld(t *testing.T) {
	m := New(157240393971256920, 3465, false)
	for _, w := range []struct {
		set  string
		x, z int
	}{{"mineshafts", -584, -1496}, {"mineshafts", -600, -1416}, {"mineshafts", -616, -1032}, {"shipwrecks", -696, -1400}} {
		cx, cz := w.x>>4, w.z>>4
		got := m.Structures(Overworld, w.set, cx, cz, cx+1, cz+1)
		if len(got) != 1 || got[0].X != w.x || got[0].Z != w.z {
			t.Errorf("%s %d, %d: %+v", w.set, w.x, w.z, got)
		}
	}
	if got := m.Structures(Overworld, "woodland_mansions", 0, 0, 1, 1); got == nil {
		t.Error("порожній набір має бути [], а не null")
	}
}

func TestVersionsAndColors(t *testing.T) {
	if Supported(2859) || !Supported(Min118) || Newer(verLast) || !Newer(verLast+1) {
		t.Error("межі версій")
	}
	for _, p := range profiles() {
		for _, b := range p.table.names {
			if _, ok := biomeColors[b]; !ok {
				t.Errorf("%s: немає кольору %s", p.Version, b)
			}
		}
	}
	m := New(1, 2975, false)
	for _, s := range m.Sets(Overworld) {
		if s == "trail_ruins" || s == "ancient_cities" || s == "trial_chambers" {
			t.Errorf("у 1.18 немає %s", s)
		}
	}
}
