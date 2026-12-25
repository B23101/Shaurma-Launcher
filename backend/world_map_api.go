package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/localhttp"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/seedmap"
	"shaurma-launcher-backend/internal/worldedit"
)

// Карта світу: плитки малює бекенд і віддає локальним HTTP-сервером іконок, вікно лише складає готові картинки.

const worldMapRoute = "/world/"

// mapCacheVersion змінюється разом із виглядом карти: старі плитки перемальовуються.
const mapCacheVersion = "7"

func (a *App) mapCacheRoot() string { return filepath.Join(a.cfg.CacheDir(), "world-map") }

func (a *App) mapCacheDir(regionPath string) string {
	return filepath.Join(a.mapCacheRoot(), cloud.HashBytes([]byte(filepath.Clean(regionPath)))[:20])
}

var mapCachePruned sync.Once

// pruneMapCache прибирає плитки світів, які давно не відкривали.
func (a *App) pruneMapCache() {
	entries, _ := os.ReadDir(a.mapCacheRoot())
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 30*24*time.Hour {
			_ = safedel.RemoveAll(filepath.Join(a.mapCacheRoot(), e.Name()))
		}
	}
}

// WorldMapRegion — регіон на карті.
type WorldMapRegion struct {
	X    int    `json:"x"`
	Z    int    `json:"z"`
	Bits string `json:"bits"` // base64: які чанки є
	N    int    `json:"n"`
	Size int64  `json:"size"`
	V    string `json:"v"` // змінюється разом із файлом
}

// WorldMapView — усе для відкриття карти.
type WorldMapView struct {
	Base    string           `json:"base"`
	Info    worldedit.Info   `json:"info"`
	Dims    []worldedit.Dim  `json:"dims"`
	Dim     string           `json:"dim"`
	Regions []WorldMapRegion `json:"regions"`
	Players []WorldMapPlayer `json:"players"`
	Busy    bool             `json:"busy"` // світ відкритий у грі: лише перегляд
	Seed    WorldSeedState   `json:"seed"`
}

// WorldMapPlayer — де стоїть гравець.
type WorldMapPlayer struct {
	Name string  `json:"name"`
	UUID string  `json:"uuid"`
	File string  `json:"file"`
	Dim  string  `json:"dim"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Z    float64 `json:"z"`
}

// WorldSeedState — чи можна показати карту за seed.
type WorldSeedState struct {
	Supported bool `json:"supported"`
	Newer     bool `json:"newer"`
	// Generator — "" для звичайного світу, інакше flat, amplified, custom…
	Generator string `json:"generator,omitempty"`
	Large     bool   `json:"large"`
	// Changes — моди, що змінюють ванільну генерацію; Structures — моди з власними структурами.
	Changes    []string `json:"changes"`
	Structures []string `json:"structures"`
}

func (a *App) worldMapBase() string {
	if a.GetModIconBase() == "" {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(modIconSrv.port) + worldMapRoute + modIconSrv.token
}

// OpenWorldMap — регіони виміру (dim "" — перший) та стан карти.
func (a *App) OpenWorldMap(kind, id, world, dim string) (WorldMapView, error) {
	mapCachePruned.Do(func() { go a.pruneMapCache() })
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return WorldMapView{}, err
	}
	v := WorldMapView{Base: a.worldMapBase(), Dims: w.Dims(), Regions: []WorldMapRegion{}, Players: []WorldMapPlayer{}, Busy: a.worldFree(kind, id, w) != nil}
	v.Info, _ = w.ReadInfo()
	if v.Dims == nil {
		v.Dims = []worldedit.Dim{}
	}
	v.Seed = a.seedState(kind, id, v.Info)
	if len(v.Dims) == 0 {
		return v, nil
	}
	d := v.Dims[0]
	if i := slices.IndexFunc(v.Dims, func(x worldedit.Dim) bool { return x.ID == dim }); i >= 0 {
		d = v.Dims[i]
	}
	v.Dim = d.ID
	for _, pos := range w.Regions(d) {
		h, err := anvil.ReadHeader(w.RegionPath(d, pos))
		if err != nil {
			continue
		}
		v.Regions = append(v.Regions, WorldMapRegion{X: pos.X, Z: pos.Z, Bits: base64.StdEncoding.EncodeToString(h.Present[:]), N: h.Count, Size: h.Size,
			V: strconv.FormatInt(h.Mod, 36) + strconv.FormatInt(h.Size, 36)})
	}
	v.Players = a.worldPlayers(kind, id, w)
	return v, nil
}

func (a *App) seedState(kind, id string, info worldedit.Info) WorldSeedState {
	s := WorldSeedState{Supported: info.Seed != "" && seedmap.Supported(info.DataVersion), Newer: seedmap.Newer(info.DataVersion), Changes: []string{}, Structures: []string{}}
	switch g := info.Generator; g {
	case "", "overworld", "default":
	case "large_biomes", "largeBiomes":
		s.Large = true
	default:
		s.Generator = g
	}
	cat, _ := a.blockCatalog(kind, id)
	ch, st := cat.WorldgenMods()
	s.Changes, s.Structures = append(s.Changes, ch...), append(s.Structures, st...)
	return s
}

// WorldChunkInfo — подробиці чанка під курсором.
func (a *App) WorldChunkInfo(kind, id, world, dim string, x, z int) (worldedit.ChunkInfo, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return worldedit.ChunkInfo{}, err
	}
	d, err := w.Dim(dim)
	if err != nil {
		return worldedit.ChunkInfo{}, err
	}
	return w.Chunk(d, anvil.Pos{X: x, Z: z})
}

type tileMeta struct {
	Sign       string                `json:"sign"`
	Structures []worldedit.Structure `json:"structures"`
	Broken     int                   `json:"broken"`
}

var regionGate = make(chan struct{}, 2)

var tileLocks sync.Map // тека кешу -> *sync.Mutex

func tileSign(path, catalog string) string {
	st := stampOf(path)
	return mapCacheVersion + "-" + strconv.FormatInt(st.Mod, 36) + "-" + strconv.FormatInt(st.Size, 36) + "-" + catalog
}

// Розміри плиток: 512, 128 і 32 пікселі на регіон.
var tileLevels = []int{0, 2, 4}

// ensureTile малює регіон, якщо кеш застарів, і повертає його теку.
func (a *App) ensureTile(ctx context.Context, kind, id, world, dim string, pos anvil.Pos) (string, tileMeta, error) {
	var meta tileMeta
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return "", meta, err
	}
	d, err := w.Dim(dim)
	if err != nil {
		return "", meta, err
	}
	path := w.RegionPath(d, pos)
	if stampOf(path).Mod == 0 {
		return "", meta, os.ErrNotExist
	}
	cat, catSign := a.blockCatalog(kind, id)
	dir := a.mapCacheDir(path)
	lock, _ := tileLocks.LoadOrStore(dir, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	sign := tileSign(path, catSign)
	if raw, err := os.ReadFile(filepath.Join(dir, "tile.json")); err == nil && json.Unmarshal(raw, &meta) == nil && meta.Sign == sign {
		return dir, meta, nil
	}
	// Регіони малюються по два: так перші з'являються за мить, а не всі разом наприкінці.
	select {
	case regionGate <- struct{}{}:
		defer func() { <-regionGate }()
	case <-ctx.Done():
		return "", meta, ctx.Err()
	}
	var drawn *worldedit.ChunkCache
	cacheFile := filepath.Join(dir, "chunks-"+mapCacheVersion+".bin")
	if raw, err := os.ReadFile(cacheFile); err == nil {
		drawn, _ = worldedit.DecodeChunkCache(raw)
	}
	t, err := w.Render(ctx, d, pos, cat, worldedit.NoCut, drawn)
	if err != nil {
		return "", meta, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", meta, err
	}
	go cat.SaveLooks()
	if raw, err := t.Cache.Encode(); err == nil {
		_ = atomicfile.WriteFile(cacheFile, raw, 0o644) // без кешу наступного разу просто малюється все
	}
	img := t.Image
	last := 0
	for _, l := range tileLevels {
		img = worldedit.Shrink(img, l-last)
		last = l
		data, err := worldedit.EncodePNG(img)
		if err != nil {
			return "", meta, err
		}
		if err := atomicfile.WriteFile(filepath.Join(dir, strconv.Itoa(l)+".png"), data, 0o644); err != nil {
			return "", meta, err
		}
	}
	meta = tileMeta{Sign: sign, Structures: t.Structures, Broken: t.Broken}
	if meta.Structures == nil {
		meta.Structures = []worldedit.Structure{}
	}
	return dir, meta, atomicfile.WriteJSONAtomic(filepath.Join(dir, "tile.json"), meta)
}

// WorldMapRegionMeta — структури й стан намальованого регіону.
type WorldMapRegionMeta struct {
	Structures []worldedit.Structure `json:"structures"`
	Broken     int                   `json:"broken"`
}

// GetWorldMapRegion — справжні структури регіону (з кешу плитки).
func (a *App) GetWorldMapRegion(kind, id, world, dim string, x, z int) (WorldMapRegionMeta, error) {
	_, m, err := a.ensureTile(context.Background(), kind, id, world, dim, anvil.Pos{X: x, Z: z})
	if err != nil {
		return WorldMapRegionMeta{Structures: []worldedit.Structure{}}, err
	}
	return WorldMapRegionMeta{m.Structures, m.Broken}, nil
}

func (a *App) serveWorldMap(w http.ResponseWriter, r *http.Request, token string, port int) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !localhttp.HostAllowed(r.Host, port) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	got, what, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, worldMapRoute), "/")
	if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	var data []byte
	var err error
	switch what {
	case "tile":
		pos := anvil.Pos{X: num("x"), Z: num("z")}
		if cut := q.Get("y"); cut != "" {
			data, err = a.cutTile(r.Context(), q.Get("kind"), q.Get("id"), q.Get("world"), q.Get("dim"), pos, num("y"), num("l"))
			break
		}
		if !slices.Contains(tileLevels, num("l")) {
			http.NotFound(w, r)
			return
		}
		var dir string
		if dir, _, err = a.ensureTile(r.Context(), q.Get("kind"), q.Get("id"), q.Get("world"), q.Get("dim"), pos); err == nil {
			data, err = os.ReadFile(filepath.Join(dir, strconv.Itoa(num("l"))+".png"))
		}
	case "seed":
		data, err = seedTile(r.Context(), q.Get("seed"), int64(num("ver")), q.Get("large") == "1", q.Get("dim"), num("x"), num("z"), num("step"))
	default:
		err = os.ErrNotExist
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

// cutTile — зріз на висоті y; не кешується, бо повзунок має сотні положень.
func (a *App) cutTile(ctx context.Context, kind, id, world, dim string, pos anvil.Pos, y, level int) ([]byte, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	d, err := w.Dim(dim)
	if err != nil {
		return nil, err
	}
	cat, _ := a.blockCatalog(kind, id)
	t, err := w.Render(ctx, d, pos, cat, y, nil)
	if err != nil {
		return nil, err
	}
	return worldedit.EncodePNG(worldedit.Shrink(t.Image, min(max(level, 0), 4)))
}

// ── Карта за seed ───────────────────────────────────────────

var seedMaps struct {
	mu sync.Mutex
	m  map[string]*seedmap.Map
}

func seedMapFor(seed string, ver int64, large bool) (*seedmap.Map, error) {
	n, err := strconv.ParseInt(seed, 10, 64)
	if err != nil {
		return nil, errors.New("некоректний seed")
	}
	if !seedmap.Supported(ver) {
		return nil, errors.New("карта за seed працює для версій 1.18 і новіших")
	}
	key := seed + "/" + strconv.FormatInt(ver, 10) + strconv.FormatBool(large)
	seedMaps.mu.Lock()
	defer seedMaps.mu.Unlock()
	if m := seedMaps.m[key]; m != nil {
		return m, nil
	}
	if seedMaps.m == nil || len(seedMaps.m) > 6 {
		seedMaps.m = map[string]*seedmap.Map{}
	}
	m := seedmap.New(n, ver, large)
	seedMaps.m[key] = m
	return m, nil
}

var seedGate = make(chan struct{}, 4)

const seedTileSize = 128

// seedTile — плитка біомів 128×128, step — блоків на піксель; x, z — номер плитки.
func seedTile(ctx context.Context, seed string, ver int64, large bool, dim string, x, z, step int) ([]byte, error) {
	if step < 1 || step > 1024 || x > 1<<20 || x < -1<<20 || z > 1<<20 || z < -1<<20 {
		return nil, errors.New("некоректна плитка")
	}
	m, err := seedMapFor(seed, ver, large)
	if err != nil {
		return nil, err
	}
	select {
	case seedGate <- struct{}{}:
		defer func() { <-seedGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	img := image.NewNRGBA(image.Rect(0, 0, seedTileSize, seedTileSize))
	for j := range seedTileSize {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for i := range seedTileSize {
			c := seedmap.Color(m.Biome(dim, (x*seedTileSize+i)*step+step/2, (z*seedTileSize+j)*step+step/2))
			img.SetNRGBA(i, j, color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255})
		}
	}
	return worldedit.EncodePNG(img)
}

// ParseSeed — seed так само, як його читає гра: число або хеш тексту.
func (a *App) ParseSeed(text string) string {
	text = strings.TrimSpace(text)
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	var h int32
	for _, u := range utf16.Encode([]rune(text)) {
		h = h*31 + int32(u)
	}
	return strconv.FormatInt(int64(h), 10)
}

// SeedVersion — версія для карти за seed.
type SeedVersion struct {
	Name string `json:"name"`
	Data int64  `json:"data"`
}

// SeedVersions — версії, між якими генерація відрізняється.
func (a *App) SeedVersions() []SeedVersion {
	return []SeedVersion{{"26.4", 5141}, {"26.3", 5023}, {"1.21.4–26.2", 4440}, {"1.21–1.21.3", 3955}, {"1.20–1.20.6", 3465}, {"1.19–1.19.4", 3337}, {"1.18–1.18.2", 2975}}
}

// SeedQuery — що показати на карті за seed.
type SeedQuery struct {
	Seed  string   `json:"seed"`
	Ver   int64    `json:"ver"`
	Large bool     `json:"large"`
	Dim   string   `json:"dim"`
	Sets  []string `json:"sets"`
	X0    int      `json:"x0"` // чанки
	Z0    int      `json:"z0"`
	X1    int      `json:"x1"`
	Z1    int      `json:"z1"`
}

// SeedSets — набори структур виміру.
func (a *App) SeedSets(seed string, ver int64, dim string) ([]string, error) {
	m, err := seedMapFor(seed, ver, false)
	if err != nil {
		return nil, err
	}
	return append([]string{}, m.Sets(dim)...), nil
}

// SeedStructures — структури в прямокутнику, набір -> місця. Для густих наборів прямокутник має бути невеликим.
func (a *App) SeedStructures(q SeedQuery) (map[string][]seedmap.Place, error) {
	m, err := seedMapFor(q.Seed, q.Ver, q.Large)
	if err != nil {
		return nil, err
	}
	out := map[string][]seedmap.Place{}
	area := int64(q.X1-q.X0) * int64(q.Z1-q.Z0)
	if q.X1 <= q.X0 || q.Z1 <= q.Z0 || area > 1<<26 {
		return out, nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, set := range q.Sets {
		limit := int64(1) << 23
		if seedmap.Dense[set] {
			limit = 1 << 18
		}
		if set != "strongholds" && area > limit {
			continue
		}
		wg.Go(func() {
			seedGate <- struct{}{}
			defer func() { <-seedGate }()
			p := m.Structures(q.Dim, set, q.X0, q.Z0, q.X1, q.Z1)
			mu.Lock()
			out[set] = p
			mu.Unlock()
		})
	}
	wg.Wait()
	return out, nil
}

// SeedNearest — найближчі структури набору до точки (блоки).
func (a *App) SeedNearest(q SeedQuery, x, z int) ([]seedmap.Place, error) {
	m, err := seedMapFor(q.Seed, q.Ver, q.Large)
	if err != nil {
		return nil, err
	}
	out := []seedmap.Place{}
	if len(q.Sets) == 0 {
		return out, nil
	}
	dist := func(p seedmap.Place) int64 {
		dx, dz := int64(p.X-x), int64(p.Z-z)
		return dx*dx + dz*dz
	}
	start := time.Now()
	for r := 64; r <= 4096; r *= 2 {
		out = append(out[:0], m.Structures(q.Dim, q.Sets[0], x>>4-r, z>>4-r, x>>4+r, z>>4+r)...)
		if len(out) >= 5 || time.Since(start) > 8*time.Second {
			break
		}
	}
	slices.SortFunc(out, func(p, o seedmap.Place) int {
		if a, b := dist(p), dist(o); a < b {
			return -1
		} else if a > b {
			return 1
		}
		return 0
	})
	return out[:min(len(out), 5)], nil
}

// SeedBiomeAt — біом у точці.
func (a *App) SeedBiomeAt(q SeedQuery, x, z int) (string, error) {
	m, err := seedMapFor(q.Seed, q.Ver, q.Large)
	if err != nil {
		return "", err
	}
	return m.Biome(q.Dim, x, z), nil
}
