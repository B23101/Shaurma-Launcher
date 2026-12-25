package blockinfo

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"slices"
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// Мініатюри структур: ізометричне зображення з моделей і текстур встановленої гри. У лаунчері самих картинок немає.

const (
	photoSize  = 128
	photoScale = 4 // малюється більшим і зменшується: краї виходять гладкі
	photoMax   = 96
)

type vec [3]float64

// quad — грань: кут (0,0) текстури, вектори вздовж u та v, текстура і яскравість.
type quad struct {
	o, u, v vec
	tex     *image.NRGBA
	uv      [4]float64 // u0 v0 u1 v1, 0..1
	tint    uint32
	light   float64
	tinted  bool
	flat    bool // грань елемента без товщини: трава, скло, драбина
	locked  bool // текстура не повертається разом із моделлю
}

type placed struct {
	x, y, z int
	quads   []quad
}

// photographer малює з файлів одного клієнтського jar.
type photographer struct {
	read     reader
	textures map[string]*image.NRGBA
	states   map[string][]quad
	load     func(id string) *image.NRGBA
	above    bool // камера просто над блоком, а не збоку
}

func newPhotographer(j *openJar) *photographer {
	p := &photographer{textures: map[string]*image.NRGBA{}, states: map[string][]quad{},
		read: func(ns, path string, limit int64) []byte { return readZip(j.files["assets/"+ns+"/"+path], limit) }}
	p.load = func(id string) *image.NRGBA { return loadTexture(p.read, id) }
	return p
}

func (p *photographer) texture(id string) *image.NRGBA {
	t, ok := p.textures[id]
	if !ok {
		t = p.load(id)
		p.textures[id] = t
	}
	return t
}

type modelRef struct {
	Model  string  `json:"model"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	UVLock bool    `json:"uvlock"`
}

func refOf(raw json.RawMessage) (modelRef, bool) {
	var one modelRef
	if json.Unmarshal(raw, &one) == nil && one.Model != "" {
		return one, true
	}
	var many []modelRef
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		return many[0], true
	}
	return one, false
}

// matches — умова multipart: {"a":"x|y"}, {"OR":[…]} або {"AND":[…]}.
func matches(raw json.RawMessage, props map[string]string) bool {
	if raw == nil {
		return true
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	for k, v := range m {
		if k == "OR" || k == "AND" {
			var list []json.RawMessage
			_ = json.Unmarshal(v, &list)
			hit := 0
			for _, x := range list {
				if matches(x, props) {
					hit++
				}
			}
			if k == "OR" && hit == 0 || k == "AND" && hit < len(list) {
				return false
			}
			continue
		}
		want := strings.Trim(string(v), `"`)
		ok := false
		for _, w := range strings.Split(want, "|") {
			ok = ok || props[k] == w
		}
		if !ok {
			return false
		}
	}
	return true
}

// quadsOf — видимі грані блока з урахуванням його стану.
func (p *photographer) quadsOf(name string, props map[string]string) []quad {
	key := name
	raw, _ := json.Marshal(props)
	key += string(raw)
	if q, ok := p.states[key]; ok {
		return q
	}
	ns, path := splitID(name)
	var st struct {
		Variants  map[string]json.RawMessage `json:"variants"`
		Multipart []struct {
			When  json.RawMessage `json:"when"`
			Apply json.RawMessage `json:"apply"`
		} `json:"multipart"`
	}
	_ = json.Unmarshal(p.read(ns, "blockstates/"+path+".json", 4<<20), &st)
	var refs []modelRef
	best := -1
	keys := slices.SortedFunc(maps.Keys(st.Variants), func(a, b string) int {
		return cmp.Or(variantScore(a)-variantScore(b), strings.Compare(a, b))
	})
	for _, k := range keys {
		v, n, ok := st.Variants[k], 0, true
		for _, c := range strings.Split(k, ",") {
			a, b, has := strings.Cut(c, "=")
			if !has {
				continue
			}
			if got, set := props[a]; set && got == b {
				n++
			} else if set {
				ok = false
			}
		}
		if ok && n > best {
			if r, good := refOf(v); good {
				refs, best = []modelRef{r}, n
			}
		}
	}
	for _, m := range st.Multipart {
		if matches(m.When, props) {
			if r, ok := refOf(m.Apply); ok {
				refs = append(refs, r)
			}
		}
	}
	var out []quad
	for _, r := range refs {
		out = append(out, p.model(name, r)...)
	}
	p.states[key] = out
	return out
}

type photoElement struct {
	From     vec `json:"from"`
	To       vec `json:"to"`
	Rotation *struct {
		Origin vec     `json:"origin"`
		Axis   string  `json:"axis"`
		Angle  float64 `json:"angle"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Z      float64 `json:"z"`
	} `json:"rotation"`
	Faces map[string]struct {
		UV        []float64 `json:"uv"`
		Texture   string    `json:"texture"`
		Rotation  int       `json:"rotation"`
		TintIndex *int      `json:"tintindex"`
	} `json:"faces"`
}

func rotate(v vec, axis string, deg float64, o vec) vec {
	s, c := math.Sincos(deg * math.Pi / 180)
	x, y, z := v[0]-o[0], v[1]-o[1], v[2]-o[2]
	switch axis {
	case "x":
		y, z = y*c-z*s, y*s+z*c
	case "y":
		x, z = x*c+z*s, -x*s+z*c
	case "z":
		x, y = x*c-y*s, x*s+y*c
	}
	return vec{x + o[0], y + o[1], z + o[2]}
}

type photoModel struct {
	Parent   string                     `json:"parent"`
	Textures map[string]json.RawMessage `json:"textures"`
	Elements []photoElement             `json:"elements"`
	Loader   string                     `json:"loader"`
	// Складена модель Forge і NeoForge.
	Children map[string]json.RawMessage `json:"children"`
	Base     json.RawMessage            `json:"base"`
}

func (p *photographer) model(block string, ref modelRef) []quad {
	ns, path := splitID(ref.Model)
	data := p.read(ns, "models/"+path+".json", 4<<20)
	if data == nil && !strings.Contains(path, "/") {
		data = p.read(ns, "models/block/"+path+".json", 4<<20) // запис blockstates до 1.13
	}
	var m photoModel
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return p.build(block, ref, m, map[string]string{}, 0)
}

func (p *photographer) build(block string, ref modelRef, m photoModel, textures map[string]string, depth int) []quad {
	var elements []photoElement
	loader := false
	var out []quad
	for range 24 {
		for k, raw := range m.Textures {
			if _, set := textures[k]; !set {
				var s string
				if json.Unmarshal(raw, &s) != nil {
					var o struct {
						Sprite string `json:"sprite"`
					}
					_ = json.Unmarshal(raw, &o)
					s = o.Sprite
				}
				textures[k] = s
			}
		}
		if elements == nil {
			elements = m.Elements
		}
		loader = loader || m.Loader != ""
		if depth < 4 {
			parts := slices.Sorted(maps.Keys(m.Children))
			raws := make([]json.RawMessage, 0, len(parts)+1)
			if m.Base != nil {
				raws = append(raws, m.Base)
			}
			for _, k := range parts {
				raws = append(raws, m.Children[k])
			}
			for _, raw := range raws {
				var part photoModel
				if json.Unmarshal(raw, &part) == nil {
					own := maps.Clone(textures)
					for k, v := range part.Textures {
						var s string
						if json.Unmarshal(v, &s) == nil {
							own[k] = s
						}
					}
					out = append(out, p.build("", ref, part, own, depth+1)...)
				}
			}
		}
		if m.Parent == "" {
			break
		}
		ns, path := splitID(m.Parent)
		m = photoModel{}
		if json.Unmarshal(p.read(ns, "models/"+path+".json", 4<<20), &m) != nil {
			break
		}
	}
	if elements == nil && len(out) == 0 && !loader && block != "" {
		elements = p.boxFor(block, textures)
	}
	leaves := strings.Contains(block, "leaves") || strings.HasSuffix(block, "vine")
	for _, e := range elements {
		a, b := e.From, e.To
		for _, side := range []string{"down", "north", "south", "west", "east", "up"} {
			f, has := e.Faces[side]
			if !has {
				continue
			}
			id := f.Texture
			for range 16 {
				next, isRef := strings.CutPrefix(id, "#")
				if !isRef {
					break
				}
				id = textures[next]
			}
			tex := p.texture(id)
			if id == "" || tex == nil {
				continue
			}
			var c0, cu, cv vec
			uv := []float64{0, 0, 16, 16}
			switch side {
			case "up":
				c0, cu, cv = vec{a[0], b[1], a[2]}, vec{b[0], b[1], a[2]}, vec{a[0], b[1], b[2]}
				uv = []float64{a[0], a[2], b[0], b[2]}
			case "down":
				c0, cu, cv = vec{a[0], a[1], b[2]}, vec{b[0], a[1], b[2]}, vec{a[0], a[1], a[2]}
				uv = []float64{a[0], 16 - b[2], b[0], 16 - a[2]}
			case "north":
				c0, cu, cv = vec{b[0], b[1], a[2]}, vec{a[0], b[1], a[2]}, vec{b[0], a[1], a[2]}
				uv = []float64{16 - b[0], 16 - b[1], 16 - a[0], 16 - a[1]}
			case "south":
				c0, cu, cv = vec{a[0], b[1], b[2]}, vec{b[0], b[1], b[2]}, vec{a[0], a[1], b[2]}
				uv = []float64{a[0], 16 - b[1], b[0], 16 - a[1]}
			case "west":
				c0, cu, cv = vec{a[0], b[1], a[2]}, vec{a[0], b[1], b[2]}, vec{a[0], a[1], a[2]}
				uv = []float64{a[2], 16 - b[1], b[2], 16 - a[1]}
			case "east":
				c0, cu, cv = vec{b[0], b[1], b[2]}, vec{b[0], b[1], a[2]}, vec{b[0], a[1], b[2]}
				uv = []float64{16 - b[2], 16 - b[1], 16 - a[2], 16 - a[1]}
			default:
				continue
			}
			if len(f.UV) == 4 {
				uv = f.UV
			}
			for range (f.Rotation / 90) & 3 {
				// Поворот текстури за годинниковою: кут (0,0) переходить у наступний.
				far := vec{cu[0] + cv[0] - c0[0], cu[1] + cv[1] - c0[1], cu[2] + cv[2] - c0[2]}
				c0, cu, cv = cu, far, c0
			}
			pts := [3]vec{c0, cu, cv}
			for i := range pts {
				if r := e.Rotation; r != nil && r.Axis != "" {
					pts[i] = rotate(pts[i], r.Axis, r.Angle, r.Origin)
				} else if r != nil {
					pts[i] = rotate(rotate(rotate(pts[i], "x", r.X, r.Origin), "y", r.Y, r.Origin), "z", r.Z, r.Origin)
				}
				mid := vec{8, 8, 8}
				pts[i] = rotate(pts[i], "x", -ref.X, mid)
				pts[i] = rotate(pts[i], "y", -ref.Y, mid)
				for k := range 3 {
					pts[i][k] /= 16
				}
			}
			q := quad{o: pts[0], tex: tex, uv: [4]float64{uv[0] / 16, uv[1] / 16, uv[2] / 16, uv[3] / 16}, tint: 0xFFFFFF}
			for k := range 3 {
				q.u[k], q.v[k] = pts[1][k]-pts[0][k], pts[2][k]-pts[0][k]
			}
			// Нормаль назовні — це v × u; камера дивиться з (1, 1, 1).
			n := vec{q.v[1]*q.u[2] - q.v[2]*q.u[1], q.v[2]*q.u[0] - q.v[0]*q.u[2], q.v[0]*q.u[1] - q.v[1]*q.u[0]}
			q.flat = a[0] == b[0] || a[2] == b[2]
			q.locked = ref.UVLock && math.Abs(n[1]) > 1e-6
			if p.above && !q.flat && n[1] <= 1e-9 || !p.above && n[0]+n[1]+n[2] <= 1e-9 {
				continue
			}
			switch ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2]); {
			case ay >= ax && ay >= az:
				q.light = 1
			case az >= ax:
				q.light = 0.8
			default:
				q.light = 0.62
			}
			if f.TintIndex != nil && p.above {
				q.tinted = true
			} else if f.TintIndex != nil {
				if g, fol, _ := BiomeTint("plains"); leaves {
					q.tint = fol
				} else {
					q.tint = g
				}
			}
			out = append(out, q)
		}
	}
	return out
}

// boxFor — блоки, які гра малює окремо від моделей: замість них коробка схожого розміру. nil — блока не видно.
func (p *photographer) boxFor(block string, textures map[string]string) []photoElement {
	ns, name := splitID(block)
	from, to, tex := vec{0, 0, 0}, vec{16, 16, 16}, "#particle"
	switch {
	case ns == "minecraft" && strings.HasSuffix(name, "_bed"):
		from, to, tex = vec{0, 3, 0}, vec{16, 9, 16}, "minecraft:block/"+strings.TrimSuffix(name, "_bed")+"_wool"
	case strings.HasSuffix(name, "chest"):
		from, to = vec{1, 0, 1}, vec{15, 14, 15}
	case strings.HasSuffix(name, "shulker_box"):
	case name == "decorated_pot":
		from, to = vec{1, 0, 1}, vec{15, 16, 15}
	case strings.HasSuffix(name, "_skull") || strings.HasSuffix(name, "_head"):
		from, to = vec{4, 0, 4}, vec{12, 8, 12}
	case name == "conduit":
		from, to = vec{5, 5, 5}, vec{11, 11, 11}
	case strings.HasSuffix(name, "lava"):
		to = vec{16, 14, 16}
	default:
		return nil
	}
	if tex[0] == '#' && textures["particle"] == "" {
		return nil
	}
	var e photoElement
	_ = json.Unmarshal(fmt.Appendf(nil, `{"faces":{"up":{"texture":%[1]q},"south":{"texture":%[1]q},"east":{"texture":%[1]q},"north":{"texture":%[1]q},"west":{"texture":%[1]q}}}`, tex), &e)
	e.From, e.To = from, to
	return []photoElement{e}
}

const cos30 = 0.8660254037844386

func project(v vec) (x, y, depth float64) {
	return (v[0] - v[2]) * cos30, (v[0]+v[2])*0.5 - v[1], v[0] + v[1] + v[2]
}

// shoot малює блоки й повертає PNG photoSize×photoSize; nil — малювати нічого.
func shoot(blocks []placed) []byte {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, b := range blocks {
		if len(b.quads) == 0 {
			continue
		}
		for _, c := range [][3]int{{0, 0, 0}, {1, 0, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 0}, {1, 1, 0}, {0, 1, 1}, {1, 1, 1}} {
			x, y, _ := project(vec{float64(b.x + c[0]), float64(b.y + c[1]), float64(b.z + c[2])})
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
	}
	if math.IsInf(x0, 0) {
		return nil
	}
	const w = photoSize * photoScale
	scale := (w - 2*photoScale) / max(x1-x0, y1-y0)
	ox, oy := w/2-(x0+x1)/2*scale, w/2-(y0+y1)/2*scale
	color := make([][4]float32, w*w)
	depth := make([]float64, w*w)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	for _, b := range blocks {
		at := vec{float64(b.x), float64(b.y), float64(b.z)}
		for i := range b.quads {
			q := &b.quads[i]
			px, py, pd := project(vec{at[0] + q.o[0], at[1] + q.o[1], at[2] + q.o[2]})
			ux, uy, ud := project(q.u)
			vx, vy, vd := project(q.v)
			px, py, ux, uy, vx, vy = px*scale+ox, py*scale+oy, ux*scale, uy*scale, vx*scale, vy*scale
			det := ux*vy - uy*vx
			if math.Abs(det) < 1e-9 {
				continue
			}
			minX := int(math.Floor(min(px, px+ux, px+vx, px+ux+vx)))
			maxX := int(math.Ceil(max(px, px+ux, px+vx, px+ux+vx)))
			minY := int(math.Floor(min(py, py+uy, py+vy, py+uy+vy)))
			maxY := int(math.Ceil(max(py, py+uy, py+vy, py+uy+vy)))
			tw, th := q.tex.Rect.Dx(), q.tex.Rect.Dy()
			for y := max(minY, 0); y <= min(maxY, w-1); y++ {
				for x := max(minX, 0); x <= min(maxX, w-1); x++ {
					dx, dy := float64(x)+0.5-px, float64(y)+0.5-py
					s, t := (dx*vy-dy*vx)/det, (ux*dy-uy*dx)/det
					if s < -1e-6 || t < -1e-6 || s > 1+1e-6 || t > 1+1e-6 {
						continue
					}
					d := pd + s*ud + t*vd
					n := y*w + x
					if d <= depth[n] {
						continue
					}
					tx := min(max(int((q.uv[0]+(q.uv[2]-q.uv[0])*s)*float64(tw)), 0), tw-1)
					ty := min(max(int((q.uv[1]+(q.uv[3]-q.uv[1])*t)*float64(th)), 0), th-1)
					c := q.tex.Pix[ty*q.tex.Stride+tx*4:]
					if c[3] < 100 {
						continue
					}
					depth[n] = d
					k := float32(q.light) / 255
					color[n] = [4]float32{float32(c[0]) * float32(q.tint>>16&255) * k, float32(c[1]) * float32(q.tint>>8&255) * k, float32(c[2]) * float32(q.tint&255) * k, 255}
				}
			}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, photoSize, photoSize))
	for y := range photoSize {
		for x := range photoSize {
			var sum [4]float32
			for j := range photoScale {
				for i := range photoScale {
					c := color[(y*photoScale+j)*w+x*photoScale+i]
					for k := range sum {
						sum[k] += c[k]
					}
				}
			}
			if hit := sum[3] / 255; hit > 0 {
				p := img.Pix[y*img.Stride+x*4:]
				p[0], p[1], p[2] = uint8(sum[0]/hit), uint8(sum[1]/hit), uint8(sum[2]/hit)
				p[3] = uint8(sum[3] / (photoScale * photoScale))
			}
		}
	}
	var buf bytes.Buffer
	if (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}

// template читає модель структури (.nbt) з jar; from — нижній ряд, який ще показувати.
func (p *photographer) template(raw []byte, from int) []placed {
	root, _, err := nbt.ReadFile(raw)
	if err != nil {
		return nil
	}
	pal := root.List("palette")
	if many := root.List("palettes"); pal == nil && many != nil && len(many.Items) > 0 {
		pal, _ = many.Items[0].(*nbt.List)
	}
	blocks := root.List("blocks")
	if pal == nil || blocks == nil {
		return nil
	}
	looks := make([][]quad, len(pal.Items))
	jig := make([]bool, len(pal.Items))
	for i, it := range pal.Items {
		name, props := photoState(it)
		jig[i] = name == "minecraft:jigsaw"
		looks[i] = p.quadsOf(name, props)
		if hiddenInPhoto[name] {
			looks[i] = nil
		}
	}
	var out []placed
	for _, b := range blocks.Compounds() {
		s, _ := b.Int("state")
		x, y, z, ok := position(b.Get("pos"))
		if !ok || s < 0 || int(s) >= len(looks) || y < from || max(x, y, z) >= photoMax || min(x, y, z) < 0 {
			continue
		}
		q := looks[s]
		if jig[s] {
			// Стикувальний блок гра замінює на вказаний у ньому.
			name, rest, _ := strings.Cut(b.Compound("nbt").Str("final_state"), "[")
			props := map[string]string{}
			for _, c := range strings.Split(strings.TrimSuffix(rest, "]"), ",") {
				if k, v, ok := strings.Cut(c, "="); ok {
					props[k] = v
				}
			}
			q = nil
			if name != "" && !hiddenInPhoto[name] {
				q = p.quadsOf(name, props)
			}
		}
		if len(q) > 0 {
			out = append(out, placed{x, y, z, q})
		}
	}
	return out
}

var hiddenInPhoto = map[string]bool{"minecraft:structure_block": true, "minecraft:jigsaw": true, "minecraft:structure_void": true, "minecraft:air": true,
	"minecraft:cave_air": true, "minecraft:water": true, "minecraft:lava": true, "minecraft:barrier": true}

func position(v any) (x, y, z int, ok bool) {
	if a, is := v.([]int32); is && len(a) == 3 {
		return int(a[0]), int(a[1]), int(a[2]), true
	}
	l, _ := v.(*nbt.List)
	if l == nil || len(l.Items) != 3 {
		return
	}
	var n [3]int64
	for i := range n {
		n[i], _ = nbt.ToInt(l.Items[i])
	}
	return int(n[0]), int(n[1]), int(n[2]), true
}

// photoState розбирає запис палітри всіх версій (див. worldedit.stateName).
func photoState(it any) (string, map[string]string) {
	props := map[string]string{}
	switch v := it.(type) {
	case nbt.String:
		return string(v), props
	case *nbt.Compound:
		name := ""
		for _, k := range []string{"Name", "id", ""} {
			if s := v.Str(k); s != "" {
				name = s
				break
			}
		}
		for _, k := range []string{"Properties", "properties"} {
			if c := v.Compound(k); c != nil {
				for _, e := range c.Entries {
					props[e.Name] = c.Str(e.Name)
				}
			}
		}
		return name, props
	}
	return "", props
}

// structurePhotos — з яких моделей гри робити мініатюру; "@" — макет, бо гра будує цю структуру кодом.
var structurePhotos = map[string][]string{
	"villages":          {"village/plains/houses/plains_medium_house_1", "village/plains/houses/plains_big_house_1", "village/plains/houses/plains_small_house_1"},
	"strongholds":       {"@stronghold"},
	"ancient_cities":    {"ancient_city/city_center/city_center_1"},
	"woodland_mansions": {"@mansion"},
	"trial_chambers":    {"@trial"},
	"ocean_monuments":   {"@monument"},
	"pillager_outposts": {"pillager_outpost/watchtower"},
	"desert_pyramids":   {"@pyramid"},
	"jungle_temples":    {"@jungle"},
	"igloos":            {"igloo/top"},
	"swamp_huts":        {"@hut"},
	"trail_ruins":       {"trail_ruins/tower/tower_1", "trail_ruins/buildings/group_full_1"},
	"abandoned_camp":    {"abandoned_camp/camp/forest/campsite_forest_1", "abandoned_camp/camp/default/campsite_default_chest_1"},
	"nether_complexes":  {"@fortress"},
	"end_cities":        {"end_city/ship"},
	"ruined_portals":    {"ruined_portal/portal_1", "ruined_portal/giant_portal_1"},
	"shipwrecks":        {"shipwreck/with_mast"},
	"ocean_ruins":       {"underwater_ruin/big_warm_4", "underwater_ruin/big_brick_1", "underwater_ruin/warm_1"},
	"buried_treasures":  {"@treasure"},
	"mineshafts":        {"@mineshaft"},
	"nether_fossils":    {"nether_fossils/fossil_4", "nether_fossils/fossil_1"},
}

// StructurePhotos — мініатюри структур (data URL) з моделей гри. jars — клієнтські jar, новіші першими.
func StructurePhotos(jars []string) map[string]string {
	out := map[string]string{}
	for _, path := range jars {
		if len(out) == len(structurePhotos) {
			break
		}
		j := openPath(path)
		if j == nil {
			continue
		}
		p := newPhotographer(j)
		for set, list := range structurePhotos {
			if out[set] != "" {
				continue
			}
			for _, name := range list {
				var blocks []placed
				if model, ok := strings.CutPrefix(name, "@"); ok {
					blocks = p.scene(model)
				} else {
					for _, dir := range []string{"structure/", "structures/"} {
						if raw := readZip(j.files["data/minecraft/"+dir+name+".nbt"], 32<<20); raw != nil {
							blocks = p.template(raw, 0)
							break
						}
					}
				}
				if data := shoot(blocks); data != nil {
					out[set] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
					break
				}
			}
		}
		_ = j.close()
	}
	return out
}

// scene — спрощений макет структури, яку гра будує кодом, а не з готової моделі.
func (p *photographer) scene(name string) []placed {
	grid := map[[3]int][]quad{}
	parse := func(s string) []quad {
		id, rest, _ := strings.Cut(s, "[")
		props := map[string]string{}
		for _, c := range strings.Split(strings.TrimSuffix(rest, "]"), ",") {
			if k, v, ok := strings.Cut(c, "="); ok {
				props[k] = v
			}
		}
		if id == "air" {
			return nil
		}
		return p.quadsOf("minecraft:"+id, props)
	}
	fill := func(x0, y0, z0, x1, y1, z1 int, block string) {
		q := parse(block)
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				for z := z0; z <= z1; z++ {
					grid[[3]int{x, y, z}] = q
				}
			}
		}
	}
	// Двосхилий дах уздовж x: сходинки з обох боків.
	roof := func(x0, x1, y, z0, z1 int, stairs, ridge string) {
		for i := 0; z0+i <= z1-i; i++ {
			if z0+i == z1-i {
				fill(x0, y+i, z0+i, x1, y+i, z0+i, ridge)
				break
			}
			fill(x0, y+i, z0+i, x1, y+i, z0+i, stairs+"[facing=south,half=bottom,shape=straight]")
			fill(x0, y+i, z1-i, x1, y+i, z1-i, stairs+"[facing=north,half=bottom,shape=straight]")
		}
	}
	switch name {
	case "pyramid":
		for i := range 9 {
			fill(i, i, i, 20-i, i, 20-i, "sandstone")
		}
		for _, x := range []int{0, 16} {
			fill(x, 0, 16, x+4, 9, 20, "cut_sandstone")
			fill(x, 10, 16, x+4, 10, 20, "sandstone_slab[type=bottom]")
			fill(x+2, 4, 20, x+2, 6, 20, "orange_terracotta")
			fill(x+1, 5, 20, x+3, 5, 20, "orange_terracotta")
			fill(x+2, 5, 20, x+2, 5, 20, "blue_terracotta")
		}
		fill(8, 0, 20, 12, 5, 20, "cut_sandstone")
		fill(9, 0, 20, 11, 3, 20, "air")
	case "jungle":
		fill(0, 0, 0, 11, 3, 14, "mossy_cobblestone")
		fill(1, 4, 1, 10, 6, 13, "cobblestone")
		fill(2, 7, 2, 9, 8, 12, "mossy_cobblestone")
		fill(3, 9, 3, 8, 9, 11, "cobblestone")
		fill(5, 0, 14, 6, 2, 14, "air")
		for _, x := range []int{2, 9} {
			fill(x, 5, 13, x, 5, 13, "chiseled_stone_bricks")
			fill(x, 1, 14, x, 2, 14, "cobblestone")
		}
		fill(11, 1, 3, 11, 1, 11, "cobblestone")
	case "hut":
		for _, x := range []int{1, 5} {
			for _, z := range []int{1, 7} {
				fill(x, 0, z, x, 5, z, "oak_log[axis=y]")
			}
		}
		fill(0, 2, 0, 6, 2, 8, "spruce_planks")
		fill(1, 3, 2, 5, 5, 6, "spruce_planks")
		fill(5, 4, 4, 5, 4, 4, "air")
		fill(3, 3, 6, 3, 4, 6, "air")
		roof(0, 6, 6, 0, 8, "spruce_stairs", "spruce_planks")
	case "monument":
		fill(0, 0, 0, 24, 2, 24, "prismarine_bricks")
		fill(3, 3, 3, 21, 5, 21, "prismarine")
		fill(6, 6, 6, 18, 8, 18, "prismarine_bricks")
		fill(9, 9, 9, 15, 11, 15, "prismarine")
		fill(11, 12, 11, 13, 13, 13, "dark_prismarine")
		fill(10, 0, 24, 14, 1, 24, "dark_prismarine")
		for _, x := range []int{2, 6, 18, 22} {
			fill(x, 1, 24, x, 1, 24, "sea_lantern")
			fill(24, 1, x, 24, 1, x, "sea_lantern")
		}
		for _, x := range []int{6, 18} {
			fill(x, 4, 21, x, 4, 21, "sea_lantern")
			fill(21, 4, x, 21, 4, x, "sea_lantern")
		}
	case "stronghold":
		fill(0, 0, 0, 6, 0, 6, "stone_bricks")
		fill(0, 1, 0, 6, 4, 0, "stone_bricks")
		fill(0, 1, 0, 0, 4, 6, "mossy_stone_bricks")
		fill(2, 2, 0, 4, 3, 0, "cracked_stone_bricks")
		fill(1, 1, 1, 5, 1, 5, "air")
		for i := 2; i <= 4; i++ {
			fill(i, 1, 1, i, 1, 1, "end_portal_frame[eye=true,facing=south]")
			fill(i, 1, 5, i, 1, 5, "end_portal_frame[eye=true,facing=north]")
			fill(1, 1, i, 1, 1, i, "end_portal_frame[eye=true,facing=east]")
			fill(5, 1, i, 5, 1, i, "end_portal_frame[eye=true,facing=west]")
		}
		fill(2, 0, 2, 4, 0, 4, "black_concrete")
	case "mansion":
		fill(0, 0, 0, 16, 0, 10, "cobblestone")
		fill(0, 1, 0, 16, 9, 10, "dark_oak_planks")
		for _, x := range []int{0, 4, 8, 12, 16} {
			fill(x, 1, 10, x, 9, 10, "dark_oak_log[axis=y]")
		}
		for _, z := range []int{0, 5, 10} {
			fill(16, 1, z, 16, 9, z, "dark_oak_log[axis=y]")
		}
		fill(0, 5, 10, 16, 5, 10, "birch_planks")
		fill(16, 5, 0, 16, 5, 10, "birch_planks")
		for _, y := range []int{2, 7} {
			for _, x := range []int{2, 6, 10, 14} {
				fill(x, y, 10, x, y+1, 10, "light_gray_concrete")
			}
			for _, z := range []int{2, 7} {
				fill(16, y, z, 16, y+1, z+1, "light_gray_concrete")
			}
		}
		fill(7, 1, 10, 9, 3, 10, "air")
		roof(-1, 17, 10, -1, 11, "dark_oak_stairs", "dark_oak_planks")
	case "trial":
		fill(0, 0, 0, 8, 0, 8, "tuff_bricks")
		fill(0, 1, 0, 8, 5, 0, "tuff_bricks")
		fill(0, 1, 0, 0, 5, 8, "chiseled_tuff_bricks")
		fill(0, 3, 0, 8, 3, 0, "waxed_oxidized_cut_copper")
		fill(0, 3, 0, 0, 3, 8, "waxed_oxidized_cut_copper")
		fill(3, 0, 3, 5, 0, 5, "waxed_copper_block")
		fill(4, 1, 4, 4, 1, 4, "trial_spawner[ominous=false,trial_spawner_state=active]")
		fill(1, 1, 1, 1, 1, 1, "vault[facing=south,ominous=false,vault_state=active]")
		fill(7, 1, 1, 7, 4, 1, "chiseled_tuff")
		fill(1, 1, 7, 1, 4, 7, "chiseled_tuff")
	case "fortress":
		fill(0, 0, 0, 4, 8, 4, "nether_bricks")
		fill(16, 0, 0, 20, 8, 4, "nether_bricks")
		fill(0, 8, 0, 20, 9, 4, "nether_bricks")
		fill(5, 7, 0, 6, 7, 4, "nether_bricks")
		fill(14, 7, 0, 15, 7, 4, "nether_bricks")
		for x := range 21 {
			for _, z := range []int{0, 4} {
				fill(x, 10, z, x, 10, z, "nether_brick_fence[east=true,west=true]")
			}
		}
		fill(8, 9, 0, 12, 14, 4, "nether_bricks")
		fill(12, 10, 1, 12, 12, 3, "air")
		fill(9, 10, 4, 11, 12, 4, "air")
	case "mineshaft":
		fill(0, 0, 0, 6, 0, 8, "stone")
		for _, z := range []int{1, 7} {
			fill(1, 1, z, 1, 3, z, "oak_fence")
			fill(5, 1, z, 5, 3, z, "oak_fence")
			fill(1, 4, z, 5, 4, z, "oak_planks")
		}
		fill(3, 1, 0, 3, 1, 8, "rail[shape=north_south]")
		fill(0, 0, 3, 1, 0, 5, "coal_ore")
		fill(6, 0, 5, 6, 0, 6, "iron_ore")
	case "treasure":
		fill(0, 0, 0, 4, 1, 4, "sand")
		fill(2, 1, 2, 4, 1, 4, "air")
		fill(3, 1, 3, 3, 1, 3, "chest")
	}
	out := make([]placed, 0, len(grid))
	for at, q := range grid {
		if len(q) > 0 {
			out = append(out, placed{at[0], at[1], at[2], q})
		}
	}
	return out
}

// PhotoVersion змінюється разом із виглядом мініатюр: старий кеш перемальовується.
const PhotoVersion = 1
