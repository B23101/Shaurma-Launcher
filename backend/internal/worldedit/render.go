package worldedit

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math/bits"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/nbt"
)

// Поля чанка, без яких карта малюється: їх пропуск прискорює розбір у кілька разів.
var viewSkip = map[string]bool{"BlockLight": true, "SkyLight": true, "Heightmaps": true, "HeightMap": true, "block_entities": true,
	"TileEntities": true, "Entities": true, "entities": true, "PostProcessing": true, "block_ticks": true, "fluid_ticks": true, "TileTicks": true,
	"LiquidTicks": true, "ToBeTicked": true, "LiquidsToBeTicked": true, "CarvingMasks": true, "carving_mask": true, "UpgradeData": true,
	"blending_data": true, "Lights": true, "Children": true, "References": true, "ForgeCaps": true, "neoforge:attachments": true}

// workers — скільки чанків обробляти водночас: гра чи браузер поруч не мають гальмувати.
func workers() int { return max(1, runtime.NumCPU()*2/3) }

// cpuGate ділить процесор між усіма плитками й переглядами одразу.
var cpuGate = make(chan struct{}, workers())

// Structure — справжня структура, записана у світі.
type Structure struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Z  int    `json:"z"`
}

// Tile — намальований регіон.
type Tile struct {
	Image      *image.NRGBA // 512×512, блок = піксель; прозоре — не згенеровано
	Structures []Structure
	Broken     int
	Unknown    []string // блоки без кольору
	// Cache — намальовані чанки для наступного разу; Redrawn — скільки довелося малювати зараз.
	Cache   *ChunkCache
	Redrawn int
}

const noHeight = -1 << 15

type column struct {
	rgb    [256]uint32
	height [256]int16
	ok     bool
}

type cell struct {
	air, water bool
	look       blockinfo.Look
}

// Render малює регіон. maxY — зріз: усе вище не показується (NoCut — без зрізу). cache — намальоване минулого разу
// без зрізу (nil — немає).
func (w World) Render(ctx context.Context, d Dim, pos anvil.Pos, cat *blockinfo.Catalog, maxY int, cache *ChunkCache) (*Tile, error) {
	reg, err := anvil.Open(w.path(d, "region"), pos)
	if err != nil {
		return nil, err
	}
	var legacy *legacyTable
	var once sync.Once
	table := func() *legacyTable { once.Do(func() { legacy = w.legacyTable() }); return legacy }
	if cache != nil {
		cat.Prepare(cache.names())
	}
	nether := d.ID == "minecraft:the_nether"
	t := &Tile{Broken: len(reg.Broken), Cache: &ChunkCache{chunks: map[int]*drawnChunk{}}}
	var cols [1024]*column
	var mu sync.Mutex
	unknown := map[string]bool{}
	eachChunk(ctx, reg, func(i int, c *anvil.Chunk) {
		sum := chunkSum(c)
		if cache != nil {
			if d := cache.chunks[i]; d.fresh(sum, cat) {
				mu.Lock()
				cols[i], t.Cache.chunks[i] = d.col, d
				t.Structures = append(t.Structures, d.structures...)
				mu.Unlock()
				return
			}
		}
		raw, err := c.Raw()
		if err != nil {
			mu.Lock()
			t.Broken++
			mu.Unlock()
			return
		}
		root, err := nbt.DecodeView(raw, viewSkip)
		if err != nil {
			mu.Lock()
			t.Broken++
			mu.Unlock()
			return
		}
		ch := openChunk(root)
		ch.raw = raw
		found := ch.structures()
		col, used, missing := ch.surface(cat, table, maxY, nether)
		drawn := &drawnChunk{sum: sum, col: col, structures: found, looks: make(map[string]uint64, len(used))}
		for _, name := range used {
			drawn.looks[name] = lookCode(cat, name)
		}
		mu.Lock()
		cols[i] = col
		t.Redrawn++
		t.Cache.chunks[i] = drawn
		t.Structures = append(t.Structures, found...)
		for _, m := range missing {
			unknown[m] = true
		}
		mu.Unlock()
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for id := range unknown {
		t.Unknown = append(t.Unknown, id)
	}
	slices.Sort(t.Unknown)
	t.Image = shade(&cols)
	return t, nil
}

// NoCut — без зрізу за висотою.
const NoCut = 1 << 14

func eachChunk(ctx context.Context, reg *anvil.Region, fn func(i int, c *anvil.Chunk)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range workers() {
		wg.Go(func() {
			for i := range next {
				cpuGate <- struct{}{}
				func() {
					defer func() { <-cpuGate }()
					fn(i, reg.Chunks[i])
				}()
			}
		})
	}
	for i, c := range reg.Chunks {
		if c == nil {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
}

func (c chunk) structures() []Structure {
	st := c.level.Compound(key(c.level, "structures", "Structures"))
	starts := st.Compound(key(st, "starts", "Starts"))
	if starts == nil {
		return nil
	}
	var out []Structure
	for _, e := range starts.Entries {
		s, ok := e.Value.(*nbt.Compound)
		if !ok {
			continue
		}
		id := s.Str("id")
		if id == "" { // з 26.4 назва лише в ключі
			id = nbt.String(e.Name).UTF8()
		}
		x, okX := s.Int("ChunkX")
		z, okZ := s.Int("ChunkZ")
		if id == "" || id == "INVALID" || !okX || !okZ {
			continue
		}
		if !strings.Contains(id, ":") {
			id = "minecraft:" + strings.ToLower(id)
		}
		out = append(out, Structure{ID: id, X: int(x)*16 + 8, Z: int(z)*16 + 8})
	}
	return out
}

// biomes — назва біома в точці (x, z) чанка на висоті y.
func (c chunk) biomes() func(x, y, z int) string {
	switch v := c.level.Get("Biomes").(type) {
	case []int32:
		return func(x, y, z int) string {
			i := z<<4 | x
			if len(v) >= 1024 {
				i = min(max(y>>2, 0), len(v)/16-1)<<4 | z>>2<<2 | x>>2
			}
			if i < len(v) {
				return legacyBiomes[v[i]]
			}
			return ""
		}
	case []byte:
		return func(x, _, z int) string {
			if i := z<<4 | x; i < len(v) {
				return legacyBiomes[int32(v[i])]
			}
			return ""
		}
	}
	type sec struct {
		names []string
		data  []int64
		width int
	}
	secs := map[int]sec{}
	for _, s := range c.sections() {
		b := s.Compound("biomes")
		if b == nil {
			b = s.Compound("noise_biomes")
		}
		l := b.List("palette")
		if l == nil {
			continue
		}
		y, _ := s.Int("Y")
		e := sec{width: bits.Len(uint(max(len(l.Items), 1) - 1))}
		e.data, _ = b.Get("data").([]int64)
		for _, it := range l.Items {
			n, _ := stateName(it)
			e.names = append(e.names, n)
		}
		secs[int(y)] = e
	}
	return func(x, y, z int) string {
		e, ok := secs[y>>4]
		if !ok || len(e.names) == 0 {
			return ""
		}
		if len(e.data) == 0 || e.width == 0 {
			return e.names[0]
		}
		i := (y&15)>>2<<4 | z>>2<<2 | x>>2
		per := 64 / e.width
		if i/per >= len(e.data) {
			return e.names[0]
		}
		n := int(uint64(e.data[i/per]) >> (i % per * e.width) & (1<<e.width - 1))
		if n >= len(e.names) {
			return e.names[0]
		}
		return e.names[n]
	}
}

type slab struct {
	y     int
	cells []cell // за індексом палітри (або за таблицею нижче)
	names []string
	items []any // записи палітри з властивостями блоків; дописані замість каркасів — без них
	idx   [4096]uint16
}

func cellOf(cat *blockinfo.Catalog, name string) (cell, bool) {
	if isAir(name) {
		return cell{air: true}, true
	}
	l, ok := cat.Look(name)
	if !ok {
		// Невідомий блок видно яскравим, а не порожнім місцем.
		// Мод блока встановлений, але текстури не видно — спокійний сірий; яскравим лишається зниклий блок.
		if state, _ := cat.State(name); state != blockinfo.Missing {
			return cell{look: blockinfo.Look{RGB: 0x8A8A8A}}, false
		}
		return cell{look: blockinfo.Look{RGB: 0xD946EF}}, false
	}
	if l.Thin {
		water := name == "minecraft:seagrass" || name == "minecraft:tall_seagrass" || name == "minecraft:kelp" || name == "minecraft:kelp_plant"
		return cell{air: !water, water: water, look: l}, true
	}
	return cell{water: name == "minecraft:water" || name == "minecraft:flowing_water" || name == "minecraft:bubble_column", look: l}, true
}

func (c chunk) slabs(cat *blockinfo.Catalog, table func() *legacyTable, maxY int) (_ []*slab, used, unknown []string) {
	var out []*slab
	var names, missing []string
	var todo []camoSlab
	for _, sec := range c.sections() {
		y, _ := sec.Int("Y")
		if int(y)*16 > maxY {
			continue
		}
		s := &slab{y: int(y)}
		if p := c.paletteOf(sec); p != nil {
			list := make([]string, len(p.list.Items))
			solid := false
			for i, it := range p.list.Items {
				list[i], _ = stateName(it)
				solid = solid || !isAir(list[i])
			}
			if !solid || !unpack(p.data, len(list), c.ver, &s.idx) {
				continue
			}
			s.items = p.list.Items
			todo = append(todo, camoSlab{s, list})
			continue
		}
		if !sec.Has("Blocks") {
			continue
		}
		var id [4096]uint16
		var meta [4096]uint8
		if !legacySection(sec, &id, &meta) {
			continue
		}
		at := map[uint32]uint16{}
		var list []string
		for i := range id {
			k := uint32(id[i])<<8 | uint32(meta[i])
			n, ok := at[k]
			if !ok {
				n = uint16(len(list))
				at[k] = n
				list = append(list, table().name(id[i], meta[i]))
			}
			s.idx[i] = n
		}
		todo = append(todo, camoSlab{s, list})
	}
	c.dress(todo)
	for _, p := range todo {
		names = append(names, p.names...)
	}
	cat.Prepare(names)
	for _, p := range todo {
		p.s.cells, p.s.names = make([]cell, len(p.names)), p.names
		for i, n := range p.names {
			cl, ok := cellOf(cat, n)
			if !ok {
				missing = append(missing, n)
			}
			p.s.cells[i] = cl
		}
		out = append(out, p.s)
	}
	slices.SortFunc(out, func(a, b *slab) int { return b.y - a.y })
	return out, names, missing
}

// surface шукає верхній видимий блок кожного стовпчика.
func (c chunk) surface(cat *blockinfo.Catalog, table func() *legacyTable, maxY int, nether bool) (_ *column, used, unknown []string) {
	slabs, names, missing := c.slabs(cat, table, maxY)
	if len(slabs) == 0 && !c.full() {
		// Заготовка чанка: гра ще не створила в ній рельєфу.
		return nil, nil, nil
	}
	biome := c.biomes()
	col := &column{ok: true}
	type tint struct{ grass, foliage, water uint32 }
	tints := map[string]tint{}
	tintAt := func(x, y, z int) tint {
		b := biome(x, y, z)
		t, ok := tints[b]
		if !ok {
			t.grass, t.foliage, t.water = cat.BiomeTint(b)
			tints[b] = t
		}
		return t
	}
	// У Незері згори суцільна стеля: спершу треба дійти до порожнечі під нею.
	roof := nether && maxY == NoCut
	for z := range 16 {
		for x := range 16 {
			i := z<<4 | x
			col.height[i] = noHeight
			waterTop, covered := noHeight, roof
		scan:
			for _, s := range slabs {
				for y := 15; y >= 0; y-- {
					abs := s.y<<4 | y
					if s.y < 0 {
						abs = s.y*16 + y
					}
					if abs > maxY {
						continue
					}
					cl := &s.cells[s.idx[y<<8|z<<4|x]]
					if covered {
						if cl.air && abs < 122 {
							covered = false
						}
						continue
					}
					if cl.air {
						continue
					}
					if cl.water {
						if waterTop == noHeight {
							waterTop = abs
						}
						continue
					}
					rgb := cl.look.RGB
					if cl.look.Tint != blockinfo.TintNone {
						t := tintAt(x, abs, z)
						k := t.grass
						if cl.look.Tint == blockinfo.TintFoliage {
							k = t.foliage
						}
						rgb = mul(rgb, k)
					}
					h := abs
					if waterTop != noHeight {
						depth := waterTop - abs
						rgb = mix(rgb, mul(tintAt(x, waterTop, z).water, 0xD0D0E0), min(0.55+float64(depth)*0.035, 0.93))
						h = waterTop
					}
					col.rgb[i], col.height[i] = rgb, int16(h)
					break scan
				}
			}
			if col.height[i] == noHeight && waterTop != noHeight {
				col.rgb[i], col.height[i] = tintAt(x, waterTop, z).water, int16(waterTop)
			}
		}
	}
	return col, names, missing
}

func mul(a, b uint32) uint32 {
	m := func(s uint) uint32 { return (a >> s & 255) * (b >> s & 255) / 255 << s }
	return m(16) | m(8) | m(0)
}

func mix(a, b uint32, k float64) uint32 {
	m := func(s uint) uint32 { return uint32(float64(a>>s&255)*(1-k)+float64(b>>s&255)*k) << s }
	return m(16) | m(8) | m(0)
}

// shade додає рельєф: схил на північ світліший, на південь темніший.
func shade(cols *[1024]*column) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	at := func(x, z int) (uint32, int, bool) {
		c := cols[z>>4<<5|x>>4]
		if c == nil {
			return 0, 0, false
		}
		i := (z&15)<<4 | x&15
		return c.rgb[i], int(c.height[i]), true
	}
	for z := range 512 {
		for x := range 512 {
			rgb, h, ok := at(x, z)
			if !ok {
				continue
			}
			p := img.Pix[z*img.Stride+x*4:]
			if h == noHeight {
				// Згенеровано, але порожньо (Край, порожній світ).
				p[0], p[1], p[2], p[3] = 16, 14, 22, 255
				continue
			}
			diff := 0
			if z > 0 {
				if _, n, ok := at(x, z-1); ok && n != noHeight {
					diff = h - n
				}
			} else if _, s, ok := at(x, 1); ok && s != noHeight {
				diff = s - h
			}
			k := 1.0
			switch {
			case diff > 0:
				k = min(1.08+float64(diff)*0.03, 1.22)
			case diff < 0:
				k = max(0.88+float64(diff)*0.03, 0.62)
			}
			for n, s := range [3]uint{16, 8, 0} {
				p[n] = uint8(min(float64(rgb>>s&255)*k, 255))
			}
			p[3] = 255
		}
	}
	return img
}

// Shrink зменшує плитку в 2^n разів усередненням.
func Shrink(img *image.NRGBA, times int) *image.NRGBA {
	for ; times > 0; times-- {
		w := img.Rect.Dx() / 2
		out := image.NewNRGBA(image.Rect(0, 0, w, w))
		for y := range w {
			for x := range w {
				var r, g, b, a uint32
				for _, o := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					p := img.Pix[(y*2+o[1])*img.Stride+(x*2+o[0])*4:]
					al := uint32(p[3])
					r, g, b, a = r+uint32(p[0])*al, g+uint32(p[1])*al, b+uint32(p[2])*al, a+al
				}
				if a > 0 {
					q := out.Pix[y*out.Stride+x*4:]
					q[0], q[1], q[2], q[3] = uint8(r/a), uint8(g/a), uint8(b/a), uint8(a/4)
				}
			}
		}
		img = out
	}
	return img
}

// EncodePNG — швидке кодування плитки.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	return buf.Bytes(), err
}

// RegionPath — повний шлях до файлу регіону.
func (w World) RegionPath(d Dim, pos anvil.Pos) string {
	return filepath.Join(w.path(d, "region"), anvil.FileName(pos))
}
