package season

import (
	"testing"
	"time"
)

func TestActive(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2027, m, d, 12, 0, 0, 0, time.Local) }
	for _, c := range []struct {
		start, end string
		now        time.Time
		want       bool
	}{
		{"12-10", "01-07", day(12, 9), false},
		{"12-10", "01-07", day(12, 10), true},
		{"12-10", "01-07", day(1, 7), true},
		{"12-10", "01-07", day(1, 8), false},
		{"03-01", "03-05", day(3, 3), true},
		{"03-01", "03-05", day(12, 25), false},
		{"сміття", "", day(12, 25), true},
	} {
		if got := Active(true, c.start, c.end, c.now); got != c.want {
			t.Errorf("%s..%s %s = %v", c.start, c.end, c.now.Format("01-02"), got)
		}
	}
	if Active(false, "12-10", "01-07", day(12, 25)) {
		t.Error("вимкнене оформлення не може бути активним")
	}
}
