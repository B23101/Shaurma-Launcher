package blockinfo

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	_ "image/png"
	"sort"
	"strings"
)

// Tint — від чого залежить відтінок блока.
const (
	TintNone byte = iota
	TintGrass
	TintFoliage
)

// Look — вигляд блока згори.
type Look struct {
	RGB  uint32
	Tint byte
	Thin bool // рослини, смолоскипи, паркани: на карті видно те, що під ними
}

type modelFace struct {
	Texture   string `json:"texture"`
	TintIndex *int   `json:"tintindex"`
}

type modelElement struct {
	From  [3]float64           `json:"from"`
	To    [3]float64           `json:"to"`
	Faces map[string]modelFace `json:"faces"`
}

type blockModel struct {
	Parent   string                     `json:"parent"`
	Textures map[string]json.RawMessage `json:"textures"`
	Elements []modelElement             `json:"elements"`
	// Завантажувачі Forge/NeoForge: модель складена з частин.
	Children map[string]json.RawMessage `json:"children"`
	Base     json.RawMessage            `json:"base"`
}

// partsOf — вкладені моделі складеної моделі, у сталому порядку.
func partsOf(m blockModel) []blockModel {
	keys := make([]string, 0, len(m.Children))
	for k := range m.Children {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	raws := []json.RawMessage{m.Base}
	for _, k := range keys {
		raws = append(raws, m.Children[k])
	}
	var out []blockModel
	for _, r := range raws {
		var p blockModel
		if json.Unmarshal(r, &p) == nil && (p.Parent != "" || p.Textures != nil || p.Elements != nil) {
			out = append(out, p)
		}
	}
	return out
}

func splitID(id string) (string, string) {
	if ns, path, ok := strings.Cut(id, ":"); ok {
		return ns, path
	}
	return "minecraft", id
}

// reader дістає файли assets за простором назв.
type reader func(ns, path string, limit int64) []byte

func firstModel(raw json.RawMessage) string {
	var one struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(raw, &one) == nil && one.Model != "" {
		return one.Model
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		return firstModel(many[0])
	}
	return ""
}

// variantScore — чим менше, тим звичніший вигляд: стовбур вертикально, трава без снігу, двері знизу.
func variantScore(k string) int {
	n := 0
	for _, bad := range []string{"snowy=true", "axis=x", "axis=z", "half=top", "half=upper", "type=top", "powered=true", "open=true", "waterlogged=true", "lit=true"} {
		if strings.Contains(k, bad) {
			n++
		}
	}
	return n
}

func modelOf(read reader, block string) string {
	ns, path := splitID(block)
	var st struct {
		Variants  map[string]json.RawMessage `json:"variants"`
		Multipart []struct {
			Apply json.RawMessage `json:"apply"`
		} `json:"multipart"`
	}
	if json.Unmarshal(read(ns, "blockstates/"+path+".json", 4<<20), &st) != nil {
		return ""
	}
	keys := make([]string, 0, len(st.Variants))
	for k := range st.Variants {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if a, b := variantScore(keys[i]), variantScore(keys[j]); a != b {
			return a < b
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		if m := firstModel(st.Variants[k]); m != "" {
			return m
		}
	}
	for _, p := range st.Multipart {
		if m := firstModel(p.Apply); m != "" {
			return m
		}
	}
	return ""
}

// topTexture — текстура верхньої грані, чи є відтінок і чи займає вона помітну частину блока.
func topTexture(read reader, model string) (texture string, tinted, thin bool) {
	textures := map[string]string{}
	var elements []modelElement
	for range 24 {
		ns, path := splitID(model)
		var m blockModel
		data := read(ns, "models/"+path+".json", 4<<20)
		if data == nil && !strings.Contains(path, "/") {
			data = read(ns, "models/block/"+path+".json", 4<<20) // запис blockstates до 1.13
		}
		if json.Unmarshal(data, &m) != nil {
			break
		}
		if parts := partsOf(m); len(parts) > 0 {
			p := parts[0]
			for k, v := range p.Textures {
				if m.Textures == nil {
					m.Textures = map[string]json.RawMessage{}
				}
				if _, set := m.Textures[k]; !set {
					m.Textures[k] = v
				}
			}
			if m.Elements == nil {
				m.Elements = p.Elements
			}
			if p.Parent != "" {
				m.Parent = p.Parent
			}
		}
		for k, raw := range m.Textures {
			if _, set := textures[k]; set {
				continue
			}
			var s string
			if json.Unmarshal(raw, &s) != nil {
				var o struct {
					Sprite string `json:"sprite"`
				}
				_ = json.Unmarshal(raw, &o)
				s = o.Sprite
			}
			if s != "" {
				textures[k] = s
			}
		}
		if elements == nil {
			elements = m.Elements
		}
		if m.Parent == "" {
			break
		}
		model = m.Parent
	}
	deref := func(ref string) string {
		for range 16 {
			next, ok := strings.CutPrefix(ref, "#")
			if !ok {
				return ref
			}
			ref = textures[next]
		}
		return ""
	}
	best := 0.0
	for _, e := range elements {
		f, ok := e.Faces["up"]
		if !ok {
			continue
		}
		area := (e.To[0] - e.From[0]) * (e.To[2] - e.From[2])
		if area > best {
			if t := deref(f.Texture); t != "" {
				texture, tinted, best = t, f.TintIndex != nil, area
			}
		}
	}
	if texture != "" && best >= 64 {
		return texture, tinted, false
	}
	thin = len(elements) > 0
	if texture != "" {
		return texture, tinted, thin
	}
	for _, k := range []string{"top", "up", "all", "end", "texture", "0", "particle", "side", "cross"} {
		if t := deref("#" + k); t != "" {
			return t, false, thin
		}
	}
	keys := make([]string, 0, len(textures))
	for k := range textures {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if t := deref("#" + k); t != "" {
			return t, false, thin
		}
	}
	return "", false, thin
}

func loadTexture(read reader, id string) *image.NRGBA {
	ns, path := splitID(id)
	data := read(ns, "textures/"+path+".png", 16<<20)
	if data == nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 65536 || cfg.Width*cfg.Height > 32<<20 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	// Анімовані текстури складені стовпчиком: береться перший кадр.
	w := img.Bounds().Dx()
	h := min(w, img.Bounds().Dy())
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// average — середній колір і частка непрозорих пікселів.
func average(img *image.NRGBA) (uint32, float64) {
	var r, g, b, a uint64
	n := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		al := uint64(img.Pix[i+3])
		r += uint64(img.Pix[i]) * al
		g += uint64(img.Pix[i+1]) * al
		b += uint64(img.Pix[i+2]) * al
		a += al
		n++
	}
	if a == 0 || n == 0 {
		return 0, 0
	}
	return uint32(r/a)<<16 | uint32(g/a)<<8 | uint32(b/a), float64(a) / float64(n) / 255
}

func gray(rgb uint32) bool {
	r, g, b := int(rgb>>16&255), int(rgb>>8&255), int(rgb&255)
	return max(r, g, b)-min(r, g, b) < 26
}

// fixedLooks — блоки, які гра малює не з моделі або фарбує сталим кольором.
var fixedLooks = map[string]Look{
	"minecraft:water": {RGB: 0x3F76E5}, "minecraft:lava": {RGB: 0xD96415}, "minecraft:lily_pad": {RGB: 0x1D7029},
	"minecraft:barrier": {Thin: true}, "minecraft:light": {Thin: true}, "minecraft:structure_void": {Thin: true},
	"minecraft:nether_portal": {RGB: 0x6A2BC4}, "minecraft:end_portal": {RGB: 0x0B1A1E}, "minecraft:end_gateway": {RGB: 0x0B1A1E},
	"minecraft:brown_mushroom_block": {RGB: 0x957051}, "minecraft:red_mushroom_block": {RGB: 0xC82E2D}, "minecraft:mushroom_stem": {RGB: 0xCBC4B9},
	"minecraft:beacon": {RGB: 0x75DDD7}, "minecraft:moving_piston": {Thin: true}, "minecraft:tripwire": {Thin: true}, "minecraft:redstone_wire": {Thin: true},
}

// guessTexture — коли модель не читається: текстура з назвою блока, а для сходів, плит тощо — з назвою матеріалу.
func guessTexture(read reader, block string) (string, *image.NRGBA) {
	ns, path := splitID(block)
	names := []string{path, path + "_top", path + "_side"}
	for _, suf := range []string{"_stairs", "_slab", "_wall", "_fence_gate", "_fence", "_button", "_pressure_plate"} {
		if base, ok := strings.CutSuffix(path, suf); ok {
			names = append(names, base, base+"s", base+"_planks", base+"_block")
			break
		}
	}
	for _, dir := range []string{"block/", "blocks/"} {
		for _, n := range names {
			if img := loadTexture(read, ns+":"+dir+n); img != nil {
				return ns + ":" + dir + n, img
			}
		}
	}
	return "", nil
}

func lookOf(read reader, block string) (Look, string, bool) {
	return lookWith(read, func(id string) *image.NRGBA { return loadTexture(read, id) }, block)
}

// lookWith — те саме, але текстури бере з load.
func lookWith(read reader, load func(id string) *image.NRGBA, block string) (Look, string, bool) {
	fixed, isFixed := fixedLooks[block]
	var tex string
	var tinted, thin bool
	if model := modelOf(read, block); model != "" {
		if img, hued, ok := bakedTopWith(read, load, model, 16); ok {
			rgb, cover := average(img)
			l := Look{RGB: rgb, Thin: cover < 0.3}
			if hued && gray(rgb) {
				l.Tint = TintGrass
				if strings.Contains(block, "leaves") {
					l.Tint = TintFoliage
				}
			}
			return l, "", true
		}
		tex, tinted, thin = topTexture(read, model)
	}
	if isFixed {
		return fixed, tex, true
	}
	var img *image.NRGBA
	if tex != "" {
		img = load(tex)
	}
	if img == nil && !strings.HasPrefix(block, "minecraft:") {
		tex, img = guessTexture(read, block)
	}
	if tex == "" || img == nil {
		return Look{}, tex, false
	}
	rgb, cover := average(img)
	l := Look{RGB: rgb, Thin: thin || cover < 0.3}
	leaves := strings.Contains(block, "leaves") || strings.HasSuffix(block, "vine")
	switch {
	case block == "minecraft:spruce_leaves":
		l.RGB = multiply(rgb, 0x619961)
	case block == "minecraft:birch_leaves":
		l.RGB = multiply(rgb, 0x80A755)
	case leaves && gray(rgb):
		l.Tint = TintFoliage
	case tinted && gray(rgb):
		l.Tint = TintGrass
	}
	return l, tex, true
}

func multiply(a, b uint32) uint32 {
	m := func(s uint) uint32 { return (a >> s & 255) * (b >> s & 255) / 255 << s }
	return m(16) | m(8) | m(0)
}
