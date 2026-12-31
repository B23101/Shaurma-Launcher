package blockinfo

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"slices"
	"sort"
	"strings"

	"golang.org/x/image/draw"
)

// Item — назва предмета й мод, який його додає.
type Item struct {
	Title string `json:"title"`
	Mod   string `json:"mod,omitempty"`
	// Missing — мода немає у збірці: гра прибере такий предмет.
	Missing bool `json:"missing,omitempty"`
}

// Items описує предмети мовою lang.
func (c *Catalog) Items(ids []string, lang string) map[string]Item {
	titles := c.titles(lang)
	out := make(map[string]Item, len(ids))
	for _, id := range ids {
		ns, path := splitID(id)
		key := ns + "." + strings.ReplaceAll(path, "/", ".")
		it := Item{Title: titles["item."+key]}
		if it.Title == "" {
			it.Title = titles["block."+key]
		}
		if it.Title == "" {
			it.Title = pretty(path)
		}
		if i, ok := c.byNS[ns]; ok {
			it.Mod = c.mods[i].Name
		} else if ns == "minecraft" {
			it.Mod = "Minecraft"
		} else {
			it.Missing = true
		}
		out[id] = it
	}
	return out
}

// Кольори шарів, які гра підбирає сама: шкіряна броня без фарби й зілля без ефекту.
func layerTint(path string, layer int) uint32 {
	switch {
	case layer == 0 && strings.HasPrefix(path, "leather_") && path != "leather_horse_armor":
		return 0xA06540
	case layer == 0 && (strings.HasSuffix(path, "potion") || path == "tipped_arrow"):
		return 0x385DC6
	}
	return 0xFFFFFF
}

// ItemIcons — вигляд предметів в інвентарі (PNG): плоскі текстури або об'ємний блок. Чого намалювати не вдалось, немає в карті.
func (c *Catalog) ItemIcons(ids []string) map[string][]byte {
	out := map[string][]byte{}
	s := c.session()
	defer s.close()
	p := &photographer{textures: map[string]*image.NRGBA{}, states: map[string][]quad{}, read: s.read, load: s.texture}
	var plain []string
	for _, id := range ids {
		s.first = nil
		if jar, ok := c.sourceOf(id); ok {
			s.first = s.open(jar)
		}
		if data := p.item(id); data != nil {
			out[id] = data
		} else {
			plain = append(plain, id)
		}
	}
	for id, data := range c.Icons(plain) {
		out[id] = data
	}
	return out
}

func (p *photographer) item(id string) []byte {
	ns, path := splitID(id)
	model := ""
	// З 1.21.4 предмет описано окремо від моделі, з умовами; береться звичайний вигляд.
	var any1 any
	if json.Unmarshal(p.read(ns, "items/"+path+".json", 1<<20), &any1) == nil {
		model = itemModel(any1, 0)
	}
	if model == "" {
		model = ns + ":item/" + path
	}
	kind, layers := p.itemKind(model)
	switch kind {
	case "flat":
		if img := p.layers(path, layers); img != nil {
			return encodeIcon(img)
		}
	case "solid":
		if q := p.model(id, modelRef{Model: model}); len(q) > 0 {
			return shoot([]placed{{quads: q}})
		}
	}
	if img := p.texture(ns + ":item/" + path); img != nil {
		return encodeIcon(scaled(img, max(16, min(img.Rect.Dx(), 64))))
	}
	return nil
}

// itemModel шукає модель в описі предмета: у виборі за умовою звичайний вигляд — запасний.
func itemModel(v any, depth int) string {
	if depth > 12 {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []any:
		for _, e := range x {
			if m := itemModel(e, depth+1); m != "" {
				return m
			}
		}
	case map[string]any:
		if b, ok := x["base"].(string); ok {
			return b
		}
		for _, k := range []string{"fallback", "on_false", "model", "models", "entries", "cases"} {
			if m := itemModel(x[k], depth+1); m != "" {
				return m
			}
		}
	}
	return ""
}

// itemKind — чи модель плоска (і з яких шарів), чи об'ємна.
func (p *photographer) itemKind(model string) (kind string, layers []string) {
	textures := map[string]string{}
	raw := json.RawMessage(nil)
	for range 24 {
		if raw == nil {
			ns, path := splitID(strings.TrimPrefix(model, "#"))
			if raw = p.read(ns, "models/"+path+".json", 4<<20); raw == nil {
				break
			}
		}
		var m struct {
			Parent       string                     `json:"parent"`
			Textures     map[string]json.RawMessage `json:"textures"`
			Elements     []json.RawMessage          `json:"elements"`
			Perspectives map[string]json.RawMessage `json:"perspectives"`
			Base         json.RawMessage            `json:"base"`
		}
		if json.Unmarshal(raw, &m) != nil {
			break
		}
		for k, v := range m.Textures {
			var t string
			if json.Unmarshal(v, &t) != nil {
				var o struct {
					Sprite string `json:"sprite"`
				}
				_ = json.Unmarshal(v, &o)
				t = o.Sprite
			}
			if _, set := textures[k]; !set {
				textures[k] = t
			}
		}
		if len(m.Elements) > 0 {
			return "solid", nil
		}
		// Завантажувач із різним виглядом у руці та в інвентарі.
		if gui := m.Perspectives["gui"]; gui != nil {
			raw = gui
			continue
		}
		if m.Base != nil && m.Parent == "" {
			raw = m.Base
			continue
		}
		if strings.HasSuffix(m.Parent, "builtin/entity") {
			return "solid", nil
		}
		if m.Parent == "" || strings.HasSuffix(m.Parent, "builtin/generated") {
			break
		}
		model, raw = m.Parent, nil
	}
	var names []string
	for k := range textures {
		if strings.HasPrefix(k, "layer") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		t := textures[k]
		for range 8 {
			next, ref := strings.CutPrefix(t, "#")
			if !ref {
				break
			}
			t = textures[next]
		}
		layers = append(layers, t)
	}
	if len(layers) > 0 {
		return "flat", layers
	}
	return "", nil
}

func (p *photographer) layers(path string, ids []string) *image.NRGBA {
	var imgs []*image.NRGBA
	size := 16
	for _, id := range ids {
		img := p.texture(id)
		if img != nil {
			size = max(size, min(img.Rect.Dx(), 64))
		}
		imgs = append(imgs, img)
	}
	var out *image.NRGBA
	for i, img := range imgs {
		if img == nil {
			continue
		}
		layer := scaled(img, size)
		if tint := layerTint(path, i); tint != 0xFFFFFF {
			for o := 0; o+3 < len(layer.Pix); o += 4 {
				for k, sh := range [3]uint{16, 8, 0} {
					layer.Pix[o+k] = uint8(uint32(layer.Pix[o+k]) * (tint >> sh & 255) / 255)
				}
			}
		}
		if out == nil {
			out = layer
			continue
		}
		draw.Draw(out, out.Bounds(), layer, image.Point{}, draw.Over)
	}
	return out
}

func encodeIcon(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	if (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}

// titlePrefixes — розділи мовних файлів, які показує лаунчер.
var titlePrefixes = []string{"block.", "item.", "enchantment.", "gamerule.", "biome."}

func shownTitle(key string) bool {
	return slices.ContainsFunc(titlePrefixes, func(p string) bool { return strings.HasPrefix(key, p) })
}
