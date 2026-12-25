package worldedit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/nbt"
)

// Write — один файл правки: From "" — видалити.
type Write struct {
	Path string // відносно світу, через /
	From string // готовий файл у сцені
}

// Stage збирає нові версії файлів у тимчасовій теці. Сам світ не змінюється.
type Stage struct {
	Dir    string
	Writes []Write
	// Chunks — скільки чанків зачеплено; Blocks — скільки блоків замінено.
	Chunks int
	Blocks int64
	mu     sync.Mutex
}

func (s *Stage) put(rel string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := Write{Path: filepath.ToSlash(rel)}
	if data != nil {
		w.From = filepath.Join(s.Dir, fmt.Sprintf("%06d", len(s.Writes)))
		if err := os.WriteFile(w.From, data, 0o600); err != nil {
			return err
		}
	}
	s.Writes = append(s.Writes, w)
	return nil
}

// Теки з даними чанків: блоки, істоти (1.17+), точки інтересу селян.
var chunkKinds = []string{"region", "entities", "poi"}

func (w World) save(s *Stage, d Dim, kind string, regs ...*anvil.Region) error {
	merged := map[string][]byte{}
	for _, r := range regs {
		files, err := r.Files()
		if err != nil {
			return err
		}
		for name, data := range files {
			// Один регіон може звільняти зовнішній файл, який інший займає: запис важливіший за видалення.
			if old, ok := merged[name]; !ok || old == nil {
				merged[name] = data
			}
		}
	}
	names := make([]string, 0, len(merged))
	for n := range merged {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		rel := path.Join(filepath.ToSlash(d.Dir), kind, name)
		if merged[name] == nil {
			if _, err := os.Lstat(filepath.Join(w.Dir, filepath.FromSlash(rel))); errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		if err := s.put(rel, merged[name]); err != nil {
			return err
		}
	}
	return nil
}

func byRegion(chunks []anvil.Pos) map[anvil.Pos][]int {
	out := map[anvil.Pos][]int{}
	for _, c := range chunks {
		r, i := anvil.RegionOf(c.X, c.Z), anvil.Index(c.X, c.Z)
		if !slices.Contains(out[r], i) {
			out[r] = append(out[r], i)
		}
	}
	return out
}

// DeleteChunks прибирає чанки зі світу: гра згенерує їх заново.
func (w World) DeleteChunks(s *Stage, d Dim, chunks []anvil.Pos) error {
	for pos, list := range byRegion(chunks) {
		for _, kind := range chunkKinds {
			reg, err := anvil.Open(w.path(d, kind), pos)
			if err != nil {
				return err
			}
			hit := 0
			for _, i := range list {
				if reg.Chunks[i] != nil || slices.Contains(reg.Broken, i) {
					hit++
				}
				reg.Drop(i)
			}
			if hit == 0 {
				continue
			}
			if kind == "region" {
				s.Chunks += hit
			}
			if err := w.save(s, d, kind, reg); err != nil {
				return err
			}
		}
	}
	return nil
}

// DeleteRegion прибирає регіон цілком, навіть якщо його файл пошкоджено.
func (w World) DeleteRegion(s *Stage, d Dim, pos anvil.Pos) error {
	for _, kind := range chunkKinds {
		dir := w.path(d, kind)
		if h, err := anvil.ReadHeader(filepath.Join(dir, anvil.FileName(pos))); err == nil {
			if kind == "region" {
				s.Chunks += h.Count
			}
			if err := s.put(path.Join(filepath.ToSlash(d.Dir), kind, anvil.FileName(pos)), nil); err != nil {
				return err
			}
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			var x, z int
			if n, _ := fmt.Sscanf(e.Name(), "c.%d.%d.mcc", &x, &z); n == 2 && strings.HasSuffix(e.Name(), ".mcc") && anvil.RegionOf(x, z) == pos {
				if err := s.put(path.Join(filepath.ToSlash(d.Dir), kind, e.Name()), nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// RegionChunks — координати всіх чанків регіону.
func RegionChunks(pos anvil.Pos) []anvil.Pos {
	out := make([]anvil.Pos, 1024)
	for i := range out {
		out[i] = anvil.ChunkAt(pos, i)
	}
	return out
}

func decodeChunk(c *anvil.Chunk) (chunk, error) {
	raw, err := c.Raw()
	if err != nil {
		return chunk{}, err
	}
	root, err := nbt.Decode(raw)
	if err != nil {
		return chunk{}, err
	}
	return openChunk(root), nil
}

func packChunk(root *nbt.Root) (*anvil.Chunk, error) {
	raw, err := nbt.Encode(root)
	if err != nil {
		return nil, err
	}
	return anvil.Pack(raw, uint32(time.Now().Unix()))
}

// editable — чи можна переписувати вміст чанка цієї версії.
func (c chunk) editable() error {
	if c.ver > verTested {
		return fmt.Errorf("світ збережено новішою версією гри, ніж знає лаунчер. Оновіть лаунчер, щоб змінювати його")
	}
	return nil
}

// ClearChunks замінює чанки повітрям: вони лишаються згенерованими, тож гра їх не відтворить.
func (w World) ClearChunks(s *Stage, d Dim, chunks []anvil.Pos) error {
	for pos, list := range byRegion(chunks) {
		reg, err := anvil.Open(w.path(d, "region"), pos)
		if err != nil {
			return err
		}
		n := 0
		for _, i := range list {
			if reg.Chunks[i] == nil {
				continue
			}
			c, err := decodeChunk(reg.Chunks[i])
			if err != nil {
				return err
			}
			if err := c.clear(); err != nil {
				return err
			}
			if reg.Chunks[i], err = packChunk(c.root); err != nil {
				return err
			}
			n++
		}
		if n == 0 {
			continue
		}
		s.Chunks += n
		if err := w.save(s, d, "region", reg); err != nil {
			return err
		}
		for _, kind := range chunkKinds[1:] {
			reg, err := anvil.Open(w.path(d, kind), pos)
			if err != nil {
				return err
			}
			hit := false
			for _, i := range list {
				if reg.Chunks[i] != nil || slices.Contains(reg.Broken, i) {
					hit = true
					reg.Drop(i)
				}
			}
			if hit {
				if err := w.save(s, d, kind, reg); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (c chunk) clear() error {
	if err := c.editable(); err != nil {
		return err
	}
	old := false
	for _, sec := range c.sections() {
		if bs := sec.Compound("block_states"); bs != nil {
			l := bs.List("palette")
			if l == nil || len(l.Items) == 0 {
				return ErrFormat
			}
			air, ok := plainState(l.Items[0], "minecraft:air")
			if !ok {
				return ErrFormat
			}
			bs.Set("palette", &nbt.List{Elem: l.Elem, Items: []any{air}})
			bs.Delete("data")
		} else if sec.Has("Palette") || sec.Has("Blocks") {
			old = true
		}
	}
	if old {
		// До 1.18 секція без блоків просто не зберігається.
		c.level.Set("Sections", &nbt.List{Elem: nbt.TagCompound})
	}
	for _, name := range []string{"block_entities", "TileEntities", "Entities", "entities", "block_ticks", "fluid_ticks", "TileTicks", "LiquidTicks"} {
		if l := c.level.List(name); l != nil {
			c.level.Set(name, &nbt.List{Elem: l.Elem})
		}
	}
	c.level.Delete("PostProcessing", "ToBeTicked", "LiquidsToBeTicked", "UpgradeData")
	if k := key(c.level, "structures", "Structures"); k != "" {
		st := c.level.Compound(k)
		for _, n := range []string{"starts", "Starts", "References"} {
			if st.Has(n) {
				st.Set(n, &nbt.Compound{})
			}
		}
	}
	c.relight()
	return nil
}

// relight змушує гру перерахувати світло й висоти: старі значення описують блоки, яких уже немає.
func (c chunk) relight() {
	if c.ver < verFlattening {
		if _, ok := c.level.Get("HeightMap").([]int32); ok {
			c.level.Set("HeightMap", make([]int32, 256))
		}
		c.level.Set("LightPopulated", int8(0))
		return
	}
	c.level.Delete("Heightmaps")
	if c.level.Has("isLightOn") {
		c.level.Set("isLightOn", int8(0))
	}
	for _, sec := range c.sections() {
		sec.Delete("BlockLight", "SkyLight")
	}
}

// Move — перенесення чанка From на місце To.
type Move struct{ From, To anvil.Pos }

// SwapRegions міняє два регіони місцями. Порожнє місце — теж місце: тоді регіон просто переїде.
func (w World) SwapRegions(ctx context.Context, s *Stage, d Dim, a, b anvil.Pos) error {
	if a == b {
		return errors.New("це той самий регіон")
	}
	if err := checkRange(b); err != nil {
		return err
	}
	for _, kind := range chunkKinds {
		ra, err := anvil.Open(w.path(d, kind), a)
		if err != nil {
			return err
		}
		rb, err := anvil.Open(w.path(d, kind), b)
		if err != nil {
			return err
		}
		if ra.Empty() && rb.Empty() {
			continue
		}
		if len(ra.Broken)+len(rb.Broken) > 0 {
			return errors.New("у регіоні є пошкоджені чанки: спершу видаліть їх")
		}
		toB, toA := ra.Moved(b), rb.Moved(a)
		toB.AdoptExternal(rb)
		toA.AdoptExternal(ra)
		dx, dz := (b.X-a.X)*512, (b.Z-a.Z)*512
		if err := shiftRegion(ctx, s, toB, kind, dx, dz); err != nil {
			return err
		}
		if err := shiftRegion(ctx, s, toA, kind, -dx, -dz); err != nil {
			return err
		}
		if err := w.save(s, d, kind, toA, toB); err != nil {
			return err
		}
	}
	return nil
}

func checkRange(r anvil.Pos) error {
	const limit = 29_999_984 / 512
	if r.X < -limit || r.X >= limit || r.Z < -limit || r.Z >= limit {
		return errors.New("це місце за межами світу")
	}
	return nil
}

func shiftRegion(ctx context.Context, s *Stage, r *anvil.Region, kind string, dx, dz int) error {
	var mu sync.Mutex
	var first error
	out := r.Chunks
	eachChunk(ctx, r, func(i int, c *anvil.Chunk) {
		keep := func(p anvil.Pos) bool {
			return anvil.RegionOf(p.X, p.Z) == anvil.RegionOf(r.Pos.X*32-dx/16, r.Pos.Z*32-dz/16)
		}
		n, err := shiftChunk(c, kind, dx, dz, keep)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if first == nil {
				first = err
			}
			return
		}
		out[i] = n
		if kind == "region" {
			s.Chunks++
		}
	})
	if first != nil {
		return first
	}
	r.Chunks = out
	return ctx.Err()
}

func shiftChunk(c *anvil.Chunk, kind string, dx, dz int, keep func(anvil.Pos) bool) (*anvil.Chunk, error) {
	raw, err := c.Raw()
	if err != nil {
		return nil, err
	}
	root, err := nbt.Decode(raw)
	if err != nil {
		return nil, err
	}
	if err := relocate(root, kind, dx, dz, keep); err != nil {
		return nil, err
	}
	n, err := packChunk(root)
	if err == nil {
		n.Time = c.Time
	}
	return n, err
}

// SwapChunks міняє два чанки місцями.
func (w World) SwapChunks(s *Stage, d Dim, a, b anvil.Pos) error {
	if a == b {
		return errors.New("це той самий чанк")
	}
	if err := checkRange(anvil.RegionOf(b.X, b.Z)); err != nil {
		return err
	}
	pa, pb := anvil.RegionOf(a.X, a.Z), anvil.RegionOf(b.X, b.Z)
	ia, ib := anvil.Index(a.X, a.Z), anvil.Index(b.X, b.Z)
	for _, kind := range chunkKinds {
		ra, err := anvil.Open(w.path(d, kind), pa)
		if err != nil {
			return err
		}
		rb := ra
		if pb != pa {
			if rb, err = anvil.Open(w.path(d, kind), pb); err != nil {
				return err
			}
		}
		ca, cb := ra.Chunks[ia], rb.Chunks[ib]
		if slices.Contains(ra.Broken, ia) || slices.Contains(rb.Broken, ib) {
			return errors.New("один із цих чанків пошкоджено: спершу видаліть його")
		}
		if ca == nil && cb == nil {
			continue
		}
		dx, dz := (b.X-a.X)*16, (b.Z-a.Z)*16
		// Drop позначає старі зовнішні файли, а нові дані займають місце одразу після цього.
		ra.Drop(ia)
		rb.Drop(ib)
		if ca != nil {
			if rb.Chunks[ib], err = shiftChunk(ca, kind, dx, dz, func(p anvil.Pos) bool { return p == a }); err != nil {
				return err
			}
			if kind == "region" {
				s.Chunks++
			}
		}
		if cb != nil {
			if ra.Chunks[ia], err = shiftChunk(cb, kind, -dx, -dz, func(p anvil.Pos) bool { return p == b }); err != nil {
				return err
			}
			if kind == "region" {
				s.Chunks++
			}
		}
		regs := []*anvil.Region{ra}
		if rb != ra {
			regs = append(regs, rb)
		}
		if err := w.save(s, d, kind, regs...); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceBlocks замінює блоки from на to у вказаних регіонах (chunks != nil — лише в цих чанках).
func (w World) ReplaceBlocks(ctx context.Context, s *Stage, d Dim, regions []anvil.Pos, chunks []anvil.Pos, from map[string]bool, to string, progress func(done, total int)) error {
	only := map[anvil.Pos][]int{}
	if chunks != nil {
		only = byRegion(chunks)
		regions = regions[:0:0]
		for r := range only {
			regions = append(regions, r)
		}
	}
	for n, pos := range regions {
		if err := ctx.Err(); err != nil {
			return err
		}
		reg, err := anvil.Open(w.path(d, "region"), pos)
		if err != nil {
			return err
		}
		var mu sync.Mutex
		var first error
		out := reg.Chunks
		changed := 0
		eachChunk(ctx, reg, func(i int, c *anvil.Chunk) {
			if chunks != nil && !slices.Contains(only[pos], i) {
				return
			}
			fresh, blocks, err := replaceInChunk(c, from, to)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if first == nil {
					at := anvil.ChunkAt(pos, i)
					first = fmt.Errorf("чанк %d, %d: %w", at.X, at.Z, err)
				}
				return
			}
			if fresh != nil {
				out[i] = fresh
				changed++
				s.Blocks += blocks
			}
		})
		if first != nil {
			return first
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if changed > 0 {
			reg.Chunks = out
			s.Chunks += changed
			if err := w.save(s, d, "region", reg); err != nil {
				return err
			}
		}
		if progress != nil {
			progress(n+1, len(regions))
		}
	}
	return nil
}

func replaceInChunk(src *anvil.Chunk, from map[string]bool, to string) (*anvil.Chunk, int64, error) {
	c, err := decodeChunk(src)
	if err != nil {
		return nil, 0, err
	}
	if c.ver < verFlattening {
		return nil, 0, errors.New("заміна блоків працює у світах 1.13 і новіших")
	}
	var total int64
	cx, _ := c.level.Int("xPos")
	cz, _ := c.level.Int("zPos")
	gone := map[[3]int64]bool{}
	var idx [4096]uint16
	for _, sec := range c.sections() {
		p := c.paletteOf(sec)
		if p == nil {
			continue
		}
		hit := make([]bool, len(p.list.Items))
		found := false
		for i, it := range p.list.Items {
			name, ok := stateName(it)
			if !ok {
				return nil, 0, ErrFormat
			}
			hit[i] = from[name]
			found = found || hit[i]
		}
		if !found {
			continue
		}
		if err := c.editable(); err != nil {
			return nil, 0, err
		}
		if !unpack(p.data, len(hit), c.ver, &idx) {
			return nil, 0, ErrFormat
		}
		y, _ := sec.Int("Y")
		var n int64
		for i, v := range idx {
			if hit[v] {
				n++
				gone[[3]int64{cx*16 + int64(i&15), y*16 + int64(i>>8), cz*16 + int64(i>>4&15)}] = true
			}
		}
		// Змінюється лише запис палітри: індекси блоків лишаються недоторканими.
		for i := range hit {
			if hit[i] {
				st, ok := plainState(p.list.Items[i], to)
				if !ok {
					return nil, 0, ErrFormat
				}
				p.list.Items[i] = st
			}
		}
		total += n
	}
	if total == 0 {
		return nil, 0, nil
	}
	if k := key(c.level, "block_entities", "TileEntities"); k != "" {
		l := c.level.List(k)
		keep := &nbt.List{Elem: l.Elem}
		for _, it := range l.Items {
			be, _ := it.(*nbt.Compound)
			x, _ := be.Int("x")
			y, _ := be.Int("y")
			z, _ := be.Int("z")
			if be == nil || !gone[[3]int64{x, y, z}] {
				keep.Items = append(keep.Items, it)
			}
		}
		c.level.Set(k, keep)
	}
	c.relight()
	fresh, err := packChunk(c.root)
	if err == nil {
		fresh.Time = src.Time
	}
	return fresh, total, err
}
