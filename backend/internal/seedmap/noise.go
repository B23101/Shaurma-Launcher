package seedmap

import (
	"math"
	"strconv"
)

type perlin struct {
	xo, yo, zo float64
	p          [512]uint8
}

func newPerlin(r random) *perlin {
	n := &perlin{xo: r.float() * 256, yo: r.float() * 256, zo: r.float() * 256}
	for i := range 256 {
		n.p[i] = uint8(i)
	}
	for i := range 256 {
		j := i + int(r.intn(int32(256-i)))
		n.p[i], n.p[j] = n.p[j], n.p[i]
	}
	copy(n.p[256:], n.p[:256])
	return n
}

var grads = [16][3]float64{{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0}, {1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1}, {1, 1, 0}, {0, -1, 1}, {-1, 1, 0}, {0, -1, -1}}

func grad(h uint8, x, y, z float64) float64 {
	g := &grads[h&15]
	return g[0]*x + g[1]*y + g[2]*z
}

func fade(t float64) float64       { return t * t * t * (t*(t*6-15) + 10) }
func lerp(t, a, b float64) float64 { return a + t*(b-a) }

func (n *perlin) at(x, y, z float64) float64 {
	x, y, z = x+n.xo, y+n.yo, z+n.zo
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	x, y, z = x-fx, y-fy, z-fz
	ix, iy, iz := uint8(int64(fx)), uint8(int64(fy)), uint8(int64(fz))
	p := &n.p
	a, b := p[ix], p[ix+1]
	aa, ab, ba, bb := p[a+iy], p[a+iy+1], p[b+iy], p[b+iy+1]
	u, v, w := fade(x), fade(y), fade(z)
	return lerp(w,
		lerp(v, lerp(u, grad(p[aa+iz], x, y, z), grad(p[ba+iz], x-1, y, z)), lerp(u, grad(p[ab+iz], x, y-1, z), grad(p[bb+iz], x-1, y-1, z))),
		lerp(v, lerp(u, grad(p[aa+iz+1], x, y, z-1), grad(p[ba+iz+1], x-1, y, z-1)), lerp(u, grad(p[ab+iz+1], x, y-1, z-1), grad(p[bb+iz+1], x-1, y-1, z-1))))
}

type octave struct {
	n         *perlin
	freq, amp float64
}

// normal — «NormalNoise»: сума двох стосів октав.
type normal []octave

type noiseParams struct {
	O int       `json:"o"`
	A []float64 `json:"a"`
}

func (p noiseParams) scale() float64 {
	lo, hi := len(p.A), -1
	for i, a := range p.A {
		if a != 0 {
			lo, hi = min(lo, i), max(hi, i)
		}
	}
	return 1.0 / 6 / (0.1 * (1 + 1/float64(hi-lo+1)))
}

const secondInput = 1.0181268882175227

func newNormal(r *xoro, p noiseParams) normal {
	var out normal
	k := p.scale()
	for _, in := range [2]float64{1, secondInput} {
		f := r.fork()
		freq, amp := math.Pow(2, float64(p.O))*in, math.Pow(2, float64(len(p.A)-1))/(math.Pow(2, float64(len(p.A)))-1)
		for i, a := range p.A {
			if a != 0 {
				out = append(out, octave{newPerlin(f.of("octave_" + strconv.Itoa(p.O+i))), freq, amp * a * k})
			}
			freq, amp = freq*2, amp/2
		}
	}
	return out
}

// newNether — шум біомів Незера: гра досі створює його старим способом.
func newNether(seed int64) normal {
	p := noiseParams{-7, []float64{1, 1}}
	r := newLegacy(seed)
	var out normal
	for _, in := range [2]float64{1, secondInput} {
		// Октави створюються від найдрібнішої (0) до -7; у хід ідуть лише дві останні.
		var levels [8]*perlin
		levels[7] = newPerlin(r)
		for i := 6; i >= 0; i-- {
			if i < 2 {
				levels[i] = newPerlin(r)
			} else {
				r.skip(262)
			}
		}
		out = append(out, octave{levels[0], 0x1p-7 * in, 2.0 / 3 * p.scale()}, octave{levels[1], 0x1p-6 * in, 1.0 / 3 * p.scale()})
	}
	return out
}

func (n normal) at(x, y, z float64) float64 {
	v := 0.0
	for i := range n {
		o := &n[i]
		v += o.n.at(x*o.freq, y*o.freq, z*o.freq) * o.amp
	}
	return v
}

// simplex — двовимірний шум островів Краю.
type simplex struct{ p [512]int }

func newSimplex(r *legacy) *simplex {
	s := &simplex{}
	r.float()
	r.float()
	r.float()
	for i := range 256 {
		s.p[i] = i
	}
	for i := range 256 {
		j := i + int(r.intn(int32(256-i)))
		s.p[i], s.p[j] = s.p[j], s.p[i]
	}
	copy(s.p[256:], s.p[:256])
	return s
}

func (s *simplex) at(x, y float64) float64 {
	f2, g2 := 0.5*(math.Sqrt(3)-1), (3-math.Sqrt(3))/6
	d := (x + y) * f2
	i, j := math.Floor(x+d), math.Floor(y+d)
	t := (i + j) * g2
	x0, y0 := x-(i-t), y-(j-t)
	i1, j1 := 0, 1
	if x0 > y0 {
		i1, j1 = 1, 0
	}
	x1, y1 := x0-float64(i1)+g2, y0-float64(j1)+g2
	x2, y2 := x0-1+2*g2, y0-1+2*g2
	a, b := int(i)&255, int(j)&255
	corner := func(g int, x, y float64) float64 {
		k := 0.5 - x*x - y*y
		if k < 0 {
			return 0
		}
		h := &grads[g%12]
		return k * k * k * k * (h[0]*x + h[1]*y)
	}
	return 70 * (corner(s.p[a+s.p[b]], x0, y0) + corner(s.p[a+i1+s.p[b+j1]], x1, y1) + corner(s.p[a+1+s.p[b+1]], x2, y2))
}
