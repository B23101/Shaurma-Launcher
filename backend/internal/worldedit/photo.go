package worldedit

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/klauspost/compress/zlib"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/nbt"
)

// Знімок ділянки світу: PNG, у якому кожен блок намальовано його текстурою. Картинка пишеться смугами по одному
// ряду чанків, тому її розмір не обмежений пам'яттю.

// Area — ділянка в блоках: від X0, Z0 до X1, Z1 не включно.
type Area struct{ X0, Z0, X1, Z1 int }

// Межі знімка: більші PNG більшість програм не відкриває.
const (
	MaxPhotoSide   = 32_000
	MaxPhotoPixels = 500_000_000
)

// PhotoScales — скільки пікселів займає блок.
var PhotoScales = []int{1, 2, 4, 8, 16, 32}

// CheckPhoto — чи можна зробити знімок такого розміру.
func CheckPhoto(a Area, scale int) error {
	w, h := (a.X1-a.X0)*scale, (a.Z1-a.Z0)*scale
	ok := false
	for _, s := range PhotoScales {
		ok = ok || s == scale
	}
	if !ok || w <= 0 || h <= 0 {
		return errors.New("некоректна ділянка")
	}
	if w > MaxPhotoSide || h > MaxPhotoSide || w*h > MaxPhotoPixels {
		return errors.New("картинка завелика: виберіть меншу ділянку або нижчу якість")
	}
	return nil
}

type photoCell struct {
	tops   [4]*blockinfo.Top // згори вниз
	tints  [4]uint32
	n      int
	height int
	water  uint32 // колір води над блоком, 0 — сухо
	depth  int
	above  int // скільки верхніх шарів лежить над водою: латаття, листя
}

type photoChunk [256]photoCell

// PhotoStyle — вигляд знімка.
type PhotoStyle struct {
	Scale int  // пікселів на блок
	Flat  bool // рівні кольори, як на карті, замість текстур
	MaxY  int  // зріз за висотою, NoCut — без нього
}

// Photo пише знімок у out. progress отримує готові й усі ряди чанків.
func (w World) Photo(ctx context.Context, d Dim, a Area, style PhotoStyle, cat *blockinfo.Catalog, out io.Writer, progress func(done, total int)) error {
	scale := style.Scale
	if err := CheckPhoto(a, scale); err != nil {
		return err
	}
	defer cat.ForgetTops()
	asked := ctx // скасування ззовні важливіше за помилку недописаного файлу
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	width := (a.X1 - a.X0) * scale
	strips := make(chan []byte, 2)
	free := make(chan []byte, 4)
	written := make(chan error, 1)
	go func() {
		err := writePNG(out, width, (a.Z1-a.Z0)*scale, strips, free)
		if err != nil {
			cancel()
			for range strips { // той, хто малює, не повинен чекати вічно
			}
		}
		written <- err
	}()
	err := w.photoStrips(ctx, d, a, style, cat, strips, free, progress)
	close(strips)
	werr := <-written
	if asked.Err() != nil {
		return asked.Err()
	}
	if werr != nil && (err == nil || errors.Is(err, context.Canceled)) {
		return werr
	}
	return err
}

func (w World) photoStrips(ctx context.Context, d Dim, a Area, style PhotoStyle, cat *blockinfo.Catalog, strips chan<- []byte, free <-chan []byte, progress func(done, total int)) error {
	scale := style.Scale
	var legacy *legacyTable
	var once sync.Once
	table := func() *legacyTable { once.Do(func() { legacy = w.legacyTable() }); return legacy }
	nether := d.ID == "minecraft:the_nether"
	cx0, cx1, cz0, cz1 := a.X0>>4, (a.X1-1)>>4, a.Z0>>4, (a.Z1-1)>>4
	regions := map[anvil.Pos]*anvil.Region{}
	open := func(p anvil.Pos) (*anvil.Region, error) {
		if r, ok := regions[p]; ok {
			return r, nil
		}
		r, err := anvil.Open(w.path(d, "region"), p)
		if errors.Is(err, os.ErrNotExist) {
			r, err = nil, nil
		}
		if err == nil {
			regions[p] = r
		}
		return r, err
	}
	north := make([]int, a.X1-a.X0) // висота сусіднього блока з півночі
	for i := range north {
		north[i] = noHeight
	}
	// Рельєф першого ряду теж рахується від сусіда, якого на знімку не видно.
	first := cz0
	if a.Z0&15 == 0 {
		first--
	}
	for cz := first; cz <= cz1; cz++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for p := range regions {
			if p.Z < cz>>5 {
				delete(regions, p)
			}
		}
		row := make([]*photoChunk, cx1-cx0+1)
		var wg sync.WaitGroup
		for cx := cx0; cx <= cx1; cx++ {
			reg, err := open(anvil.RegionOf(cx, cz))
			if err != nil {
				wg.Wait()
				return err
			}
			if reg == nil {
				continue
			}
			c := reg.Chunks[anvil.Index(cx, cz)]
			if c == nil {
				continue
			}
			cpuGate <- struct{}{}
			wg.Go(func() {
				defer func() { <-cpuGate }()
				raw, err := c.Raw()
				if err != nil {
					return
				}
				root, err := nbt.DecodeView(raw, viewSkip)
				if err != nil {
					return
				}
				ch := openChunk(root)
				ch.raw = raw
				row[cx-cx0] = ch.photo(cat, table, style, nether)
			})
		}
		wg.Wait()
		z0, z1 := max(cz<<4, a.Z0-1), min(cz<<4+16, a.Z1)
		var strip []byte
		if top := max(z0, a.Z0); top < z1 {
			size := (z1 - top) * scale * len(north) * scale * 4
			select {
			case strip = <-free:
			default:
			}
			if cap(strip) < size {
				strip = make([]byte, size)
			}
			strip = strip[:size]
			clear(strip)
		}
		for z := z0; z < z1; z++ {
			line := 0
			if z >= a.Z0 {
				line = (z - max(z0, a.Z0)) * scale
			}
			var done sync.WaitGroup
			next := make([]int, len(north))
			for part := range row {
				done.Go(func() {
					for x := max((cx0+part)<<4, a.X0); x < min((cx0+part)<<4+16, a.X1); x++ {
						i := x - a.X0
						next[i] = noHeight
						if row[part] == nil {
							continue
						}
						c := &row[part][(z&15)<<4|x&15]
						next[i] = c.height
						if z >= a.Z0 {
							c.draw(strip, len(north)*scale*4, i*scale, line, scale, slope(c.height, north[i]))
						}
					}
				})
			}
			done.Wait()
			north = next
		}
		if strip != nil {
			select {
			case strips <- strip:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if progress != nil && cz >= cz0 {
			progress(cz-cz0+1, cz1-cz0+1)
		}
	}
	return nil
}

// slope — освітлення рельєфу: як на карті.
func slope(h, north int) float64 {
	if h == noHeight || north == noHeight {
		return 1
	}
	switch d := h - north; {
	case d > 0:
		return min(1.08+float64(d)*0.03, 1.22)
	case d < 0:
		return max(0.88+float64(d)*0.03, 0.62)
	}
	return 1
}

// state — властивості блока палітри у вигляді «a=b,c=d».
func (s *slab) state(n uint16) string {
	if int(n) >= len(s.items) {
		return ""
	}
	c, _ := s.items[n].(*nbt.Compound)
	p := c.Compound("Properties")
	if p == nil {
		p = c.Compound("properties")
	}
	if p == nil {
		return ""
	}
	list := make([]string, 0, len(p.Entries))
	for _, e := range p.Entries {
		if e.Name != "waterlogged" { // вигляду самого блока не змінює
			list = append(list, e.Name+"="+p.Str(e.Name))
		}
	}
	slices.Sort(list)
	return strings.Join(list, ",")
}

// photo збирає видиме згори: кілька шарів, якщо верхній блок прозорий або тонкий.
func (c chunk) photo(cat *blockinfo.Catalog, table func() *legacyTable, style PhotoStyle, nether bool) *photoChunk {
	maxY := style.MaxY
	slabs, _, _ := c.slabs(cat, table, maxY)
	if len(slabs) == 0 && !c.full() {
		return nil
	}
	biome := c.biomes()
	out := &photoChunk{}
	tops := make([][]*blockinfo.Top, len(slabs))
	for i, s := range slabs {
		tops[i] = make([]*blockinfo.Top, len(s.cells))
	}
	roof := nether && maxY == NoCut
	for z := range 16 {
		for x := range 16 {
			cellOut := &out[z<<4|x]
			cellOut.height = noHeight
			covered, waterTop := roof, noHeight
		scan:
			for si, s := range slabs {
				for y := 15; y >= 0; y-- {
					abs := s.y*16 + y
					if abs > maxY {
						continue
					}
					n := s.idx[y<<8|z<<4|x]
					cl := &s.cells[n]
					if covered {
						covered = !(cl.air && abs < 122)
						continue
					}
					if isAir(s.names[n]) {
						continue
					}
					if cl.water {
						if waterTop == noHeight {
							waterTop, cellOut.above = abs, cellOut.n
						}
						continue
					}
					if waterTop != noHeight && cl.air {
						continue // рослини під водою губляться в її кольорі
					}
					top := tops[si][n]
					if top == nil {
						switch {
						case style.Flat:
							top = &blockinfo.Top{Look: cl.look, Solid: !cl.air, Hidden: cl.air}
						default:
							top = cat.Top(s.names[n], s.state(n), style.Scale)
						}
						if top.Image == nil && !top.Solid && !top.Hidden && !cl.air { // невідомий блок — своїм кольором
							top = &blockinfo.Top{Look: cl.look, Solid: true}
						}
						tops[si][n] = top
					}
					if top.Hidden || top.Image == nil && !top.Solid {
						continue
					}
					tint := uint32(0xFFFFFF)
					if top.Hued != nil || top.Look.Tint != blockinfo.TintNone {
						g, f, _ := cat.BiomeTint(biome(x, abs, z))
						if tint = g; top.Look.Tint == blockinfo.TintFoliage || strings.Contains(s.names[n], "leaves") {
							tint = f
						}
					}
					cellOut.tops[cellOut.n], cellOut.tints[cellOut.n] = top, tint
					cellOut.n++
					if cellOut.height == noHeight && (!cl.air || top.Solid) {
						cellOut.height = abs
					}
					if waterTop != noHeight {
						cellOut.depth = waterTop - abs
					}
					if top.Solid || cellOut.n == len(cellOut.tops) || waterTop != noHeight {
						break scan
					}
				}
			}
			if waterTop != noHeight {
				_, _, water := cat.BiomeTint(biome(x, waterTop, z))
				cellOut.water, cellOut.height = water|1<<24, waterTop
				if cellOut.n == cellOut.above {
					cellOut.depth = 64
				}
			}
		}
	}
	return out
}

func (c *photoCell) draw(strip []byte, stride, px, py, scale int, light float64) {
	for y := range scale {
		for x := range scale {
			// Порожнеча (Край) — майже чорна, як на карті.
			r, g, b := 16.0, 14.0, 22.0
			if c.water != 0 && c.n == c.above {
				r, g, b = c.flood(r, g, b)
			}
			for i := c.n - 1; i >= 0; i-- {
				if c.water != 0 && i == c.above-1 && c.n > c.above {
					r, g, b = c.flood(r, g, b)
				}
				t, tint := c.tops[i], c.tints[i]
				if t.Image == nil {
					r, g, b = channels(t.Look.RGB, tint)
					continue
				}
				if i == c.n-1 && (c.water == 0 || c.n > c.above) { // крізь найнижчий шар просвічує його ж колір, а не порожнеча
					r, g, b = channels(t.Look.RGB, tint)
				}
				o := y*t.Image.Stride + x*4
				p, white := t.Image.Pix[o:], uint32(0xFFFFFF)
				a1, a2 := float64(p[3])/255, 0.0
				cr, cg, cb := channels(uint32(p[0])<<16|uint32(p[1])<<8|uint32(p[2]), white)
				var hr, hg, hb float64
				if t.Hued != nil {
					h := t.Hued.Pix[o:]
					a2 = float64(h[3]) / 255
					hr, hg, hb = channels(uint32(h[0])<<16|uint32(h[1])<<8|uint32(h[2]), tint)
				}
				rest := max(0, 1-a1-a2)
				r, g, b = r*rest+cr*a1+hr*a2, g*rest+cg*a1+hg*a2, b*rest+cb*a1+hb*a2
			}
			if c.water != 0 && c.above == 0 && c.n > 0 {
				r, g, b = c.flood(r, g, b)
			}
			o := strip[(py+y)*stride+(px+x)*4:]
			o[0], o[1], o[2], o[3] = uint8(min(r*light, 255)), uint8(min(g*light, 255)), uint8(min(b*light, 255)), 255
		}
	}
}

// flood накладає колір води: що глибше, то менше видно дно.
func (c *photoCell) flood(r, g, b float64) (float64, float64, float64) {
	k := min(0.55+float64(c.depth)*0.035, 0.93)
	wr, wg, wb := channels(c.water&0xFFFFFF, 0xD0D0E0)
	return r + (wr-r)*k, g + (wg-g)*k, b + (wb-b)*k
}

func channels(rgb, tint uint32) (r, g, b float64) {
	m := func(s uint) float64 { return float64((rgb >> s & 255) * (tint >> s & 255) / 255) }
	return m(16), m(8), m(0)
}

// writePNG складає PNG зі смуг RGBA; використані смуги повертає в free.
func writePNG(out io.Writer, w, h int, strips <-chan []byte, free chan<- []byte) error {
	buf := bufio.NewWriterSize(out, 1<<20)
	if _, err := buf.WriteString("\x89PNG\r\n\x1a\n"); err != nil {
		return err
	}
	head := binary.BigEndian.AppendUint32(nil, uint32(w))
	head = append(binary.BigEndian.AppendUint32(head, uint32(h)), 8, 6, 0, 0, 0)
	if err := pngChunk(buf, "IHDR", head); err != nil {
		return err
	}
	z, err := zlib.NewWriterLevel(&idat{w: buf}, 4)
	if err != nil {
		return err
	}
	stride, rows := w*4, 0
	prev, line := make([]byte, stride), make([]byte, stride+1)
	line[0] = 2 // «Up»: різниця з рядком вище — на картах стискається найкраще
	for s := range strips {
		for ; len(s) >= stride; s = s[stride:] {
			for i, v := range s[:stride] {
				line[i+1] = v - prev[i]
			}
			copy(prev, s[:stride])
			if _, err := z.Write(line); err != nil {
				return err
			}
			rows++
		}
		select {
		case free <- s[:0:0]:
		default:
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	if rows != h {
		return errors.New("знімок не завершено")
	}
	if err := pngChunk(buf, "IEND", nil); err != nil {
		return err
	}
	return buf.Flush()
}

type idat struct{ w io.Writer }

func (i *idat) Write(p []byte) (int, error) { return len(p), pngChunk(i.w, "IDAT", p) }

func pngChunk(w io.Writer, kind string, data []byte) error {
	head := append(binary.BigEndian.AppendUint32(nil, uint32(len(data))), kind...)
	sum := crc32.Update(crc32.ChecksumIEEE(head[4:]), crc32.IEEETable, data)
	for _, b := range [][]byte{head, data, binary.BigEndian.AppendUint32(nil, sum)} {
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return nil
}
