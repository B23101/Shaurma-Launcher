package blockinfo

import (
	"image"
	"math"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

// Top — вигляд блока згори: справжня модель у його стані (поворот, форма сходів, з'єднання парканів).
type Top struct {
	Image *image.NRGBA // size×size; nil — є лише колір
	Hued  *image.NRGBA // пікселі, які гра фарбує кольором біома; nil — таких немає
	Look  Look
	// Solid — під блоком нічого не видно.
	Solid bool
	// Hidden — згори блока не видно зовсім.
	Hidden bool
}

type topStore struct {
	mu   sync.Mutex
	tops map[topKey]*Top
}

type topKey struct {
	id, state string
	size      int
}

// Сталі відтінки, які гра не бере з біома.
var fixedTints = map[string]uint32{"minecraft:spruce_leaves": 0x619961, "minecraft:birch_leaves": 0x80A755, "minecraft:lily_pad": 0x208030,
	"minecraft:redstone_wire": 0xB00000, "minecraft:melon_stem": 0xE0C71C, "minecraft:pumpkin_stem": 0xE0C71C,
	"minecraft:attached_melon_stem": 0xE0C71C, "minecraft:attached_pumpkin_stem": 0xE0C71C}

// unseen — блоки, яких гравець у світі не бачить.
var unseen = map[string]bool{"barrier": true, "light": true, "light_block": true, "structure_void": true, "moving_piston": true,
	"tripwire": true, "invisible_block": true, "invisible_bedrock": true}

// Unseen — чи невидимий цей блок у грі.
func Unseen(id string) bool {
	_, name := splitID(id)
	return unseen[name] || strings.HasSuffix(name, "_barrier") && !strings.Contains(name, "road")
}

// Top малює блок згори у квадраті size×size. state — властивості блока «a=b,c=d». Спершу викликається Prepare.
func (c *Catalog) Top(id, state string, size int) *Top {
	key := topKey{id, state, size}
	c.tops.mu.Lock()
	t := c.tops.tops[key]
	c.tops.mu.Unlock()
	if t != nil {
		return t
	}
	t = &Top{Hidden: Unseen(id)}
	if !t.Hidden {
		look, known := c.Look(id)
		t.Look = look
		if known {
			c.drawTop(t, id, state, size)
		}
		if t.Image == nil {
			t.Solid = known && !look.Thin && !t.Hidden
		} else {
			t.Solid = true
			for i := 3; i < len(t.Image.Pix); i += 4 {
				a := int(t.Image.Pix[i])
				if t.Hued != nil {
					a += int(t.Hued.Pix[i])
				}
				if a < 250 {
					t.Solid = false
					break
				}
			}
		}
	}
	c.tops.mu.Lock()
	defer c.tops.mu.Unlock()
	if c.tops.tops == nil {
		c.tops.tops = map[topKey]*Top{}
	}
	c.tops.tops[key] = t
	return t
}

// ForgetTops звільняє пам'ять після знімка.
func (c *Catalog) ForgetTops() {
	c.tops.mu.Lock()
	c.tops.tops = nil
	c.tops.mu.Unlock()
}

func parseState(state string) map[string]string {
	props := map[string]string{}
	for _, kv := range strings.Split(state, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			props[k] = v
		}
	}
	return props
}

func (c *Catalog) drawTop(t *Top, id, state string, size int) {
	jar, ok := c.sourceOf(id)
	s := c.session()
	defer s.close()
	if ok {
		s.first = s.open(jar)
	}
	// Більше полотно зберігає тонкі деталі похилих граней.
	full := max(size, 32)
	model := modelOf(s.read, id)
	if ns, _ := splitID(model); ns == bakerNS {
		if img, mask := bakedPixels(s.read, s.texture, model, full); img != nil {
			t.Image, t.Hued = splitHued(img, mask)
		}
	} else {
		p := &photographer{read: s.read, load: s.texture, above: true, textures: map[string]*image.NRGBA{}, states: map[string][]quad{}}
		if quads := p.quadsOf(id, parseState(state)); len(quads) > 0 {
			if t.Image, t.Hued = fromAbove(quads, full, fixedTints[id]); t.Image == nil {
				t.Hidden = true
				return
			}
		} else if t.Look.Thin {
			t.Hidden = true
			return
		}
	}
	if t.Image == nil {
		// Модель, яку читає лише сам мод (OBJ тощо): замість неї текстура верху.
		_, tex, _ := lookWith(s.read, s.texture, id)
		if tex == "" {
			return
		}
		src := s.texture(tex)
		if src == nil {
			return
		}
		t.Image = scaled(src, full)
		if t.Look.Tint != TintNone {
			t.Hued, t.Image = t.Image, image.NewNRGBA(t.Image.Rect)
		}
	}
	if size < full {
		t.Image = scaled(t.Image, size)
		if t.Hued != nil {
			t.Hued = scaled(t.Hued, size)
		}
	}
}

// splitHued розкладає картинку на звичайні пікселі й ті, що фарбуються кольором біома.
func splitHued(img *image.NRGBA, mask []bool) (base, hued *image.NRGBA) {
	if !slices.Contains(mask, true) {
		return img, nil
	}
	hued = image.NewNRGBA(img.Rect)
	for i, m := range mask {
		if m {
			copy(hued.Pix[i*4:i*4+4], img.Pix[i*4:i*4+4])
			clear(img.Pix[i*4 : i*4+4])
		}
	}
	if rgb, _ := average(hued); !gray(rgb) { // текстура вже має свій колір
		for i, m := range mask {
			if m {
				copy(img.Pix[i*4:i*4+4], hued.Pix[i*4:i*4+4])
			}
		}
		return img, nil
	}
	return img, hued
}

type pixel [4]float32 // колір, помножений на непрозорість, і сама непрозорість

func (p *pixel) under(c []uint8, k, a float32) {
	for i := range 3 {
		p[i] = p[i]*(1-a) + float32(c[i])*k*a
	}
	p[3] = p[3]*(1-a) + a
}

func (p *pixel) fade(a float32) {
	for i := range p {
		p[i] *= 1 - a
	}
}

// fromAbove малює грані просто згори. fixed — сталий відтінок замість кольору біома (0 — немає).
func fromAbove(quads []quad, n int, fixed uint32) (base, hued *image.NRGBA) {
	top := func(q *quad) float64 { return q.o[1] + max(0, q.u[1]) + max(0, q.v[1]) }
	list := slices.Clone(quads)
	highest := math.Inf(-1)
	for i := range list {
		highest = max(highest, top(&list[i]))
	}
	slices.SortStableFunc(list, func(a, b quad) int {
		switch d := top(&a) - top(&b); {
		case d < -1e-6:
			return -1
		case d > 1e-6:
			return 1
		}
		return 0
	})
	plain, green := make([]pixel, n*n), make([]pixel, n*n)
	depth := make([]float64, n*n)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	grays := map[*image.NRGBA]bool{}
	tintable := func(tex *image.NRGBA) bool {
		g, ok := grays[tex]
		if !ok {
			rgb, _ := average(tex)
			g = gray(rgb)
			grays[tex] = g
		}
		return g
	}
	anyGreen, anything := false, false
	put := func(q *quad, i int, y, u, v float64) {
		if y < depth[i]-1e-6 {
			return
		}
		tw, th := q.tex.Rect.Dx(), q.tex.Rect.Dy()
		c := q.tex.Pix[min(max(int(v*float64(th)), 0), th-1)*q.tex.Stride+min(max(int(u*float64(tw)), 0), tw-1)*4:]
		if c[3] < 26 {
			return
		}
		a := float32(c[3]) / 255
		// Нижчі частини блока трохи темніші: так видно сходинки й заглиблення.
		k := float32(1 - 0.16*min(highest-y, 1))
		to, other := &plain[i], &green[i]
		rgb := c[:3]
		if q.tinted && tintable(q.tex) {
			if fixed != 0 {
				rgb = []uint8{uint8(uint32(c[0]) * (fixed >> 16 & 255) / 255), uint8(uint32(c[1]) * (fixed >> 8 & 255) / 255), uint8(uint32(c[2]) * (fixed & 255) / 255)}
			} else {
				to, other, anyGreen = other, to, true
			}
		}
		to.under(rgb, k, a)
		other.fade(a)
		if a > 0.95 {
			depth[i] = y
		}
		anything = true
	}
	for i := range list {
		if q := &list[i]; math.Abs(q.u[0]*q.v[2]-q.u[2]*q.v[0]) > 1e-6 {
			q.lay(n, put)
		} else if q.flat {
			q.edge(n, put)
		}
	}
	if !anything {
		return nil, nil
	}
	if anyGreen {
		hued = toImage(green, n)
	}
	return toImage(plain, n), hued
}

func toImage(px []pixel, n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		if p[3] <= 0.002 {
			continue
		}
		o := img.Pix[i*4:]
		for k := range 3 {
			o[k] = uint8(min(p[k]/p[3]+0.5, 255))
		}
		o[3] = uint8(min(p[3]*255+0.5, 255))
	}
	return img
}

// lay кладе грань, яку видно згори.
func (q *quad) lay(n int, put func(q *quad, i int, y, u, v float64)) {
	det := q.u[0]*q.v[2] - q.u[2]*q.v[0]
	size := float64(n)
	span := func(k int) (int, int) {
		lo := q.o[k] + min(0, q.u[k]) + min(0, q.v[k])
		hi := q.o[k] + max(0, q.u[k]) + max(0, q.v[k])
		return max(int(math.Floor(lo*size)), 0), min(int(math.Ceil(hi*size)), n) - 1
	}
	x0, x1 := span(0)
	z0, z1 := span(2)
	for z := z0; z <= z1; z++ {
		for x := x0; x <= x1; x++ {
			px, pz := (float64(x)+0.5)/size, (float64(z)+0.5)/size
			dx, dz := px-q.o[0], pz-q.o[2]
			s, t := (dx*q.v[2]-dz*q.v[0])/det, (q.u[0]*dz-q.u[2]*dx)/det
			if s < -1e-6 || t < -1e-6 || s > 1+1e-6 || t > 1+1e-6 {
				continue
			}
			u, v := q.uv[0]+(q.uv[2]-q.uv[0])*s, q.uv[1]+(q.uv[3]-q.uv[1])*t
			if q.locked {
				u, v = px, pz
			}
			put(q, z*n+x, q.o[1]+s*q.u[1]+t*q.v[1], u, v)
		}
	}
}

// edge малює прямовисну площину (трава, квіти, ліана) лінією завширшки в піксель текстури: у кожному місці видно її
// найвищий непрозорий піксель.
func (q *quad) edge(n int, put func(q *quad, i int, y, u, v float64)) {
	along, down, swap := q.u, q.v, false
	if math.Hypot(q.u[0], q.u[2]) < math.Hypot(q.v[0], q.v[2]) {
		along, down, swap = q.v, q.u, true
	}
	length := math.Hypot(along[0], along[2])
	if length < 1e-6 || math.Hypot(down[0], down[2]) > 1e-6 {
		return
	}
	size := float64(n)
	ax, az := along[0]/length, along[2]/length
	const half = 1.0 / 32
	th := q.tex.Rect.Dy()
	if swap {
		th = q.tex.Rect.Dx()
	}
	type hit struct {
		ok      bool
		y, u, v float64
	}
	columns := map[int]hit{}
	find := func(s float64) hit {
		col := int(s * 64)
		if h, ok := columns[col]; ok {
			return h
		}
		var h hit
		for k := range th {
			t := (float64(k) + 0.5) / float64(th)
			if down[1] > 0 { // вектор іде вгору: найвище — його кінець
				t = 1 - t
			}
			a, b := s, t
			if swap {
				a, b = t, s
			}
			u, v := q.uv[0]+(q.uv[2]-q.uv[0])*a, q.uv[1]+(q.uv[3]-q.uv[1])*b
			tx := min(max(int(u*float64(q.tex.Rect.Dx())), 0), q.tex.Rect.Dx()-1)
			ty := min(max(int(v*float64(q.tex.Rect.Dy())), 0), q.tex.Rect.Dy()-1)
			if q.tex.Pix[ty*q.tex.Stride+tx*4+3] >= 26 {
				h = hit{true, q.o[1] + s*along[1] + t*down[1], u, v}
				break
			}
		}
		columns[col] = h
		return h
	}
	x0, x1 := min(q.o[0], q.o[0]+along[0])-half, max(q.o[0], q.o[0]+along[0])+half
	z0, z1 := min(q.o[2], q.o[2]+along[2])-half, max(q.o[2], q.o[2]+along[2])+half
	for z := max(int(z0*size), 0); z < min(int(math.Ceil(z1*size)), n); z++ {
		for x := max(int(x0*size), 0); x < min(int(math.Ceil(x1*size)), n); x++ {
			dx, dz := (float64(x)+0.5)/size-q.o[0], (float64(z)+0.5)/size-q.o[2]
			s := (dx*ax + dz*az) / length
			if s < 0 || s >= 1 || math.Abs(dx*az-dz*ax) > half+1e-9 {
				continue
			}
			if h := find(s); h.ok {
				put(q, z*n+x, h.y, h.u, h.v)
			}
		}
	}
}

func scaled(src *image.NRGBA, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	var how draw.Scaler = draw.NearestNeighbor
	if src.Rect.Dx() > size {
		how = draw.BiLinear // зменшення з усередненням, інакше зникають тонкі деталі
	}
	how.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}
