package seedmap

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed offset.json
var offsetJSON []byte

// spline — крива висот рельєфу: число або координата з вузлами.
type spline struct {
	value  float64
	coord  int
	points []knot
}

type knot struct {
	at, slope float64
	next      *spline
}

func parseSpline(raw json.RawMessage) *spline {
	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return &spline{value: n}
	}
	var list []json.RawMessage
	_ = json.Unmarshal(raw, &list)
	s := &spline{}
	_ = json.Unmarshal(list[0], &s.coord)
	for _, p := range list[1:] {
		var k [3]json.RawMessage
		_ = json.Unmarshal(p, &k)
		var x knot
		_ = json.Unmarshal(k[0], &x.at)
		_ = json.Unmarshal(k[1], &x.slope)
		x.next = parseSpline(k[2])
		s.points = append(s.points, x)
	}
	return s
}

var heights = sync.OnceValue(func() *spline { return parseSpline(offsetJSON) })

func (s *spline) at(v [4]float64) float64 {
	if len(s.points) == 0 {
		return s.value
	}
	f, i := v[s.coord], -1
	for i+1 < len(s.points) && f >= s.points[i+1].at {
		i++
	}
	if i < 0 {
		return s.points[0].next.at(v) + s.points[0].slope*(f-s.points[0].at)
	}
	a := s.points[i]
	if i == len(s.points)-1 {
		return a.next.at(v) + a.slope*(f-a.at)
	}
	b := s.points[i+1]
	w := b.at - a.at
	t, x, y := (f-a.at)/w, a.next.at(v), b.next.at(v)
	return lerp(t, x, y) + t*(1-t)*lerp(t, a.slope*w-(y-x), -b.slope*w+(y-x))
}
