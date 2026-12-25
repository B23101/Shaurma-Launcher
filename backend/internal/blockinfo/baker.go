package blockinfo

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Блоки мода Shaurma Baker. Він реєструє їх під час запуску з теки shaurma_baker/maps/<карта>, а не з jar:
// моделі й текстури лежать у resources.zip, форма — в окремих файлах геометрії.

const (
	bakerNS     = "shaurma_baker"
	bakerLoader = bakerNS + ":baked"
)

// BakerZips — архіви ресурсів запечених карт у теці гри: назва карти -> файл.
func BakerZips(gameDir string) map[string]string {
	out := map[string]string{}
	list, _ := filepath.Glob(filepath.Join(escapeGlob(gameDir), bakerNS, "maps", "*", "resources.zip"))
	for _, p := range list {
		out[filepath.Base(filepath.Dir(p))] = p
	}
	return out
}

// BakerMod — архів карти як джерело блоків.
func BakerMod(name, path string) Mod {
	return Mod{Path: path, ID: bakerNS, Name: "Shaurma Baker · " + name}
}

// BakerMapDir — тека карти в теці гри.
func BakerMapDir(gameDir, name string) string { return filepath.Join(gameDir, bakerNS, "maps", name) }

func escapeGlob(s string) string { return strings.NewReplacer("[", "[[]").Replace(s) }

// BakerWorld — назва запеченої карти, якій належить світ; "" — світ не запечений.
func BakerWorld(worldDir string) string {
	zr, err := zip.OpenReader(filepath.Join(worldDir, bakerNS, "map.sbm"))
	if err != nil {
		if _, err := os.Stat(filepath.Join(worldDir, bakerNS, "registry.sbr")); err == nil {
			return bakerSafeName(filepath.Base(worldDir)) // старий формат не пам'ятав назви
		}
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "name" {
			return bakerSafeName(string(readZip(f, 4096)))
		}
	}
	return bakerSafeName(filepath.Base(worldDir))
}

// bakerSafeName повторює правило мода: назва карти як тека Windows.
func bakerSafeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
	if s = strings.TrimRight(strings.TrimSpace(s), ". "); s == "" {
		return "world"
	}
	return s
}

type bakedModel struct {
	Loader   string            `json:"loader"`
	Geometry string            `json:"geometry"`
	Textures map[string]string `json:"textures"`
	Quads    []jsonQuad        `json:"quads"`
}

type jsonQuad struct {
	T   string    `json:"t"`
	TI  *int      `json:"ti"`
	V   []float32 `json:"v"`
	Col []int32   `json:"col"`
}

type bakedQuad struct {
	tex    string
	tinted bool
	v      [20]float32 // 4 × x y z u v
	mul    [3]uint32   // колір вершин, 0..255
}

// bakedTop малює запечений блок згори. ok=false — модель не запечена або її файлів немає.
// tinted — видиме здебільшого фарбується кольором біома.
func bakedTop(read reader, model string, size int) (img *image.NRGBA, tinted, ok bool) {
	return bakedTopWith(read, func(id string) *image.NRGBA { return loadTexture(read, id) }, model, size)
}

// bakedTopWith бере текстури з load: їх можна пам'ятати між блоками.
func bakedTopWith(read reader, load func(id string) *image.NRGBA, model string, size int) (img *image.NRGBA, tinted, ok bool) {
	img, mask := bakedPixels(read, load, model, size)
	if img == nil {
		return nil, false, false
	}
	seen, hued := 0, 0
	for i := range mask {
		if img.Pix[i*4+3] > 0 {
			seen++
			if mask[i] {
				hued++
			}
		}
	}
	return img, hued*2 > seen, seen > 0
}

// bakedPixels — запечений блок згори й пікселі, які гра фарбує кольором біома. nil — модель не запечена.
func bakedPixels(read reader, load func(id string) *image.NRGBA, model string, size int) (img *image.NRGBA, tint []bool) {
	ns, path := splitID(model)
	if ns != bakerNS {
		return nil, nil
	}
	var m bakedModel
	if json.Unmarshal(read(ns, "models/"+path+".json", 4<<20), &m) != nil || m.Loader != bakerLoader {
		return nil, nil
	}
	quads := fromJSON(m.Quads)
	if m.Geometry != "" {
		gns, g := splitID(m.Geometry)
		if data := read(gns, "baker_geometry/"+g+".sbg", 32<<20); data != nil {
			quads, _ = readSBG(data)
		} else if data := read(gns, "baker_geometry/"+g+".json", 32<<20); data != nil {
			var old struct {
				Quads []jsonQuad `json:"quads"`
			}
			_ = json.Unmarshal(data, &old)
			quads = fromJSON(old.Quads)
		}
	}
	if len(quads) == 0 {
		return nil, nil
	}
	img = image.NewNRGBA(image.Rect(0, 0, size, size))
	depth := make([]float32, size*size)
	tint = make([]bool, size*size)
	for i := range depth {
		depth[i] = float32(math.Inf(-1))
	}
	textures := map[string]*image.NRGBA{}
	for _, q := range quads {
		id := q.tex
		if t, set := m.Textures[strings.TrimPrefix(id, "#")]; set {
			id = t
		}
		tex, seen := textures[id]
		if !seen {
			tex = load(id)
			textures[id] = tex
		}
		if tex == nil {
			continue
		}
		at := func(i int) []float32 { return q.v[i*5 : i*5+5] }
		q.draw(img, tex, depth, tint, at(0), at(1), at(2))
		q.draw(img, tex, depth, tint, at(0), at(2), at(3))
	}
	return img, tint
}

// draw кладе трикутник у вигляд згори; видно те, що вище.
func (q bakedQuad) draw(img, tex *image.NRGBA, depth []float32, tint []bool, a, b, c []float32) {
	size := img.Rect.Dx()
	n := float32(size)
	area := (b[0]-a[0])*(c[2]-a[2]) - (c[0]-a[0])*(b[2]-a[2])
	if area > -1e-6 && area < 1e-6 { // вертикальна площина згори не видна
		return
	}
	span := func(k int) (int, int) {
		lo, hi := min(a[k], b[k], c[k]), max(a[k], b[k], c[k])
		if !(lo < 1 && hi > 0) {
			return 1, 0
		}
		return max(0, int(lo*n)), min(size-1, int(hi*n))
	}
	x0, x1 := span(0)
	z0, z1 := span(2)
	tw, th := float32(tex.Rect.Dx()), float32(tex.Rect.Dy())
	for z := z0; z <= z1; z++ {
		for x := x0; x <= x1; x++ {
			px, pz := (float32(x)+.5)/n, (float32(z)+.5)/n
			wb := ((px-a[0])*(c[2]-a[2]) - (c[0]-a[0])*(pz-a[2])) / area
			wc := ((b[0]-a[0])*(pz-a[2]) - (px-a[0])*(b[2]-a[2])) / area
			wa := 1 - wb - wc
			if wa < -1e-4 || wb < -1e-4 || wc < -1e-4 {
				continue
			}
			i := z*size + x
			y := wa*a[1] + wb*b[1] + wc*c[1]
			if y <= depth[i] {
				continue
			}
			u, v := wa*a[3]+wb*b[3]+wc*c[3], wa*a[4]+wb*b[4]+wc*c[4]
			p := tex.NRGBAAt(min(max(int(u*tw), 0), int(tw)-1), min(max(int(v*th), 0), int(th)-1))
			if p.A < 26 {
				continue
			}
			depth[i], tint[i] = y, q.tinted
			img.SetNRGBA(x, z, color.NRGBA{R: uint8(uint32(p.R) * q.mul[0] / 255), G: uint8(uint32(p.G) * q.mul[1] / 255), B: uint8(uint32(p.B) * q.mul[2] / 255), A: 255})
		}
	}
}

func colorsOf(argb []int32) [3]uint32 {
	if len(argb) != 4 {
		return [3]uint32{255, 255, 255}
	}
	var sum [3]uint32
	for _, c := range argb {
		sum[0] += uint32(c) >> 16 & 255
		sum[1] += uint32(c) >> 8 & 255
		sum[2] += uint32(c) & 255
	}
	return [3]uint32{sum[0] / 4, sum[1] / 4, sum[2] / 4}
}

func fromJSON(list []jsonQuad) []bakedQuad {
	var out []bakedQuad
	for _, j := range list {
		if len(j.V) != 20 {
			continue
		}
		q := bakedQuad{tex: j.T, tinted: j.TI != nil && *j.TI >= 0, mul: colorsOf(j.Col)}
		copy(q.v[:], j.V)
		out = append(out, q)
	}
	return out
}

var errSBG = errors.New("пошкоджений файл геометрії")

// readSBG — двійкова геометрія мода (GeometryBinary, версія 1).
func readSBG(data []byte) ([]bakedQuad, error) {
	r := bytes.NewReader(data)
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil || string(head[:3]) != "SBG" || head[3] != 1 {
		return nil, errSBG
	}
	count := func(limit uint64) (int, error) {
		n, err := binary.ReadUvarint(r)
		if err != nil || n > limit {
			return 0, errSBG
		}
		return int(n), nil
	}
	n, err := count(65536)
	if err != nil {
		return nil, err
	}
	names := make([]string, n)
	for i := range names {
		var l [2]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return nil, errSBG
		}
		b := make([]byte, binary.BigEndian.Uint16(l[:]))
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, errSBG
		}
		names[i] = string(b)
	}
	total, err := count(uint64(len(data) / 80))
	if err != nil {
		return nil, err
	}
	out := make([]bakedQuad, 0, total)
	for range total {
		t, err := count(uint64(max(n-1, 0)))
		if err != nil || n == 0 {
			return nil, errSBG
		}
		if _, err := r.ReadByte(); err != nil {
			return nil, errSBG
		}
		flags, err := r.ReadByte()
		if err != nil {
			return nil, errSBG
		}
		q := bakedQuad{tex: names[t], tinted: flags&16 != 0, mul: colorsOf(nil)}
		if q.tinted {
			if _, err := count(1 << 31); err != nil {
				return nil, err
			}
		}
		if binary.Read(r, binary.BigEndian, &q.v) != nil {
			return nil, errSBG
		}
		if flags&4 != 0 {
			var col [4]int32
			if binary.Read(r, binary.BigEndian, &col) != nil {
				return nil, errSBG
			}
			q.mul = colorsOf(col[:])
		}
		if flags&8 != 0 {
			if _, err := r.Seek(16, io.SeekCurrent); err != nil {
				return nil, errSBG
			}
		}
		out = append(out, q)
	}
	return out, nil
}
