package blockinfo

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/image/draw"
)

// Mod — jar з модом.
type Mod struct {
	Path string
	ID   string
	Name string
}

// Стан блока відносно встановлених модів.
const (
	Known   = "ok"
	Unsure  = "unsure"  // мод є, але такого блока в його файлах не видно (може створюватись під час запуску)
	Missing = "missing" // жоден мод і ваніла цього блока не мають
)

// Block — опис блока.
type Block struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Mod   string `json:"mod,omitempty"`
	ModID string `json:"modId,omitempty"`
	State string `json:"state"`
	Color string `json:"color,omitempty"`
}

//go:embed vanilla_blocks.json
var vanillaJSON []byte

type vanillaData struct {
	// Blocks — «rrggbb» і позначки: g — відтінок трави, f — листя, t — видно те, що під блоком.
	Blocks map[string]string    `json:"blocks"`
	Biomes map[string][3]string `json:"biomes"` // трава, листя, вода
}

var vanilla = sync.OnceValue(func() vanillaData {
	var d vanillaData
	_ = json.Unmarshal(vanillaJSON, &d)
	return d
})

func parseLook(s string) (Look, bool) {
	if len(s) < 6 {
		return Look{}, false
	}
	rgb, err := strconv.ParseUint(s[:6], 16, 32)
	l := Look{RGB: uint32(rgb), Thin: strings.Contains(s[6:], "t")}
	if strings.Contains(s[6:], "g") {
		l.Tint = TintGrass
	} else if strings.Contains(s[6:], "f") {
		l.Tint = TintFoliage
	}
	return l, err == nil
}

// BiomeTint — кольори трави, листя й води біома.
func BiomeTint(biome string) (grass, foliage, water uint32) {
	v, ok := vanilla().Biomes[strings.TrimPrefix(biome, "minecraft:")]
	if !ok {
		v = [3]string{"91bd59", "77ab2f", "3f76e4"}
	}
	p := func(s string) uint32 { n, _ := strconv.ParseUint(s, 16, 32); return uint32(n) }
	return p(v[0]), p(v[1]), p(v[2])
}

// Catalog — блоки однієї збірки або сервера.
type Catalog struct {
	vanillaJar string // клієнтський jar ("" — немає)
	langRoot   string // assets/ для перекладів ванілі
	exact      bool   // vanillaJar саме тієї версії, що й світ
	mods       []Mod
	index      []*jarIndex
	van        *jarIndex
	byNS       map[string]int // простір назв -> мод

	look     lookStore
	textures textureStore
	jars     jarStore
	tops     topStore
	biomes   biomeStore

	namesMu sync.Mutex                   // переклади читаються довго і не мають спиняти малювання
	names   map[string]map[string]string // мова -> ключ -> назва
}

// NewCatalog читає зміст усіх jar (паралельно).
func NewCatalog(vanillaJar string, exact bool, langRoot string, mods []Mod, progress ...func(done, total int)) *Catalog {
	c := &Catalog{vanillaJar: vanillaJar, exact: exact, langRoot: langRoot, mods: mods, index: make([]*jarIndex, len(mods)), van: &jarIndex{},
		byNS: map[string]int{}, look: lookStore{known: map[string]Look{}, busy: map[string]chan struct{}{}}, names: map[string]map[string]string{}}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	var done atomic.Int32
	for i := range mods {
		wg.Go(func() {
			sem <- struct{}{}
			c.index[i] = indexJar(mods[i].Path)
			<-sem
			n := int(done.Add(1))
			for _, p := range progress {
				p(n, len(mods))
			}
		})
	}
	if vanillaJar != "" {
		c.van = indexJar(vanillaJar)
	}
	wg.Wait()
	for i, ix := range c.index {
		for ns := range ix.namespaces {
			if ns == "minecraft" {
				continue
			}
			// Власник простору назв — мод із таким самим ID; інакше перший, хто його має.
			if old, ok := c.byNS[ns]; !ok || mods[i].ID == ns && mods[old].ID != ns {
				c.byNS[ns] = i
			}
		}
		if id := mods[i].ID; id != "" {
			if _, ok := c.byNS[id]; !ok {
				c.byNS[id] = i
			}
		}
	}
	return c
}

// WorldgenMods — моди, що змінюють ванільну генерацію, і моди з власними структурами.
func (c *Catalog) WorldgenMods() (changes, structures []string) {
	for i, ix := range c.index {
		if ix.worldgen {
			changes = append(changes, c.mods[i].Name)
		} else if ix.structures {
			structures = append(structures, c.mods[i].Name)
		}
	}
	sort.Strings(changes)
	sort.Strings(structures)
	return
}

func (c *Catalog) findBlock(id string) (mod int, nested string, ok bool) {
	ns, _ := splitID(id)
	if i, has := c.byNS[ns]; has {
		if n, has := c.index[i].blocks[id]; has {
			return i, n, true
		}
	}
	for i, ix := range c.index {
		if n, has := ix.blocks[id]; has {
			return i, n, true
		}
	}
	return 0, "", false
}

// State — чи є кому завантажити цей блок.
func (c *Catalog) State(id string) (string, int) {
	ns, _ := splitID(id)
	if ns == "minecraft" {
		if c.exact && len(c.van.blocks) > 0 {
			if _, ok := c.van.blocks[id]; ok {
				return Known, -1
			}
			// Блоки без моделі (повітря) у blockstates є завжди; решту ваніла цієї версії не знає.
			if i, _, ok := c.findBlock(id); ok {
				return Known, i
			}
			return Missing, -1
		}
		if _, ok := vanilla().Blocks[id]; ok {
			return Known, -1
		}
		return Unsure, -1
	}
	if i, _, ok := c.findBlock(id); ok {
		return Known, i
	}
	if i, ok := c.byNS[ns]; ok {
		return Unsure, i
	}
	return Missing, -1
}

// Describe — опис блоків мовою lang.
func (c *Catalog) Describe(ids []string, lang string) map[string]Block {
	c.Prepare(ids)
	titles := c.titles(lang)
	out := make(map[string]Block, len(ids))
	for _, id := range ids {
		b := Block{ID: id}
		state, mod := c.State(id)
		b.State = state
		ns, path := splitID(id)
		if mod >= 0 {
			b.Mod, b.ModID = c.mods[mod].Name, c.mods[mod].ID
		} else if ns == "minecraft" {
			b.Mod, b.ModID = "Minecraft", "minecraft"
		} else {
			b.ModID = ns
		}
		k := "block." + ns + "." + strings.ReplaceAll(path, "/", ".")
		if b.Title = titles[k]; b.Title == "" {
			b.Title = pretty(path)
		}
		if l, ok := c.Look(id); ok {
			b.Color = "#" + hex6(l.RGB)
			if l.Tint != TintNone {
				g, f, _ := BiomeTint("plains")
				if l.Tint == TintFoliage {
					g = f
				}
				b.Color = "#" + hex6(multiply(l.RGB, g))
			}
		}
		out[id] = b
	}
	return out
}

func hex6(v uint32) string {
	s := strconv.FormatUint(uint64(v&0xFFFFFF), 16)
	return strings.Repeat("0", 6-len(s)) + s
}

func pretty(path string) string {
	s := strings.ReplaceAll(path[strings.LastIndexByte(path, '/')+1:], "_", " ")
	if s == "" {
		return path
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Biomes — ID біомів гри та модів.
func (c *Catalog) Biomes() []string {
	var out []string
	for id := range vanilla().Biomes {
		out = append(out, "minecraft:"+id)
	}
	if c.exact && len(c.van.biomes) > 0 {
		out = append([]string{}, c.van.biomes...)
	}
	for _, ix := range c.index {
		out = append(out, ix.biomes...)
	}
	return out
}

// session тримає jar відкритими на час одного проходу.
type session struct {
	c     *Catalog
	first *openJar
	jars  map[[2]string]*openJar
}

func (c *Catalog) session() *session { return &session{c: c, jars: map[[2]string]*openJar{}} }

func (s *session) open(k [2]string) *openJar {
	if j, ok := s.jars[k]; ok {
		return j
	}
	// Одночасно відкритих jar небагато: великі збірки мають сотні модів.
	if len(s.jars) > 12 {
		for old, j := range s.jars {
			if j != nil && j != s.first && old[0] != s.c.vanillaJar {
				_ = j.close()
				delete(s.jars, old)
				break
			}
		}
	}
	j := s.c.jars.open(k[0], k[1])
	s.jars[k] = j
	return j
}

func (s *session) close() {
	for _, j := range s.jars {
		if j != nil {
			_ = j.close()
		}
	}
}

func (s *session) read(ns, path string, limit int64) []byte {
	return s.file(ns, "assets/"+ns+"/"+path, limit)
}

func (s *session) file(ns, name string, limit int64) []byte {
	if s.first != nil {
		if f := s.first.files[name]; f != nil {
			return readZip(f, limit)
		}
	}
	if ns == "minecraft" {
		if s.c.vanillaJar == "" {
			return nil
		}
		if j := s.open([2]string{s.c.vanillaJar, ""}); j != nil {
			return readZip(j.files[name], limit)
		}
		return nil
	}
	// Спершу власник простору назв, далі будь-який jar, що доповнює його (аддони, вкладені jar).
	owner, has := s.c.byNS[ns]
	order := []int{}
	if has {
		order = append(order, owner)
	}
	for i := range s.c.index {
		if !has || i != owner {
			order = append(order, i)
		}
	}
	for _, i := range order {
		for _, nested := range s.c.index[i].holders[ns] {
			if j := s.open([2]string{s.c.mods[i].Path, nested}); j != nil {
				if f := j.files[name]; f != nil {
					return readZip(f, limit)
				}
			}
		}
	}
	return nil
}

const iconSize = 32

// Icons — текстури блоків (PNG 32×32) одним проходом; яких немає, тих немає і в карті.
func (c *Catalog) Icons(ids []string) map[string][]byte {
	out := map[string][]byte{}
	s := c.session()
	defer s.close()
	for _, id := range ids {
		s.first = nil
		if i, nested, ok := c.findBlock(id); ok {
			s.first = s.open([2]string{c.mods[i].Path, nested})
		}
		l, tex, ok := lookOf(s.read, id)
		var img *image.NRGBA
		if tex != "" {
			img = loadTexture(s.read, tex)
		} else if ok {
			img, _, _ = bakedTop(s.read, modelOf(s.read, id), iconSize)
		}
		if img == nil {
			continue
		}
		if l.Tint != TintNone {
			g, f, _ := BiomeTint("plains")
			if l.Tint == TintFoliage {
				g = f
			}
			for p := 0; p+3 < len(img.Pix); p += 4 {
				img.Pix[p] = uint8(uint32(img.Pix[p]) * (g >> 16 & 255) / 255)
				img.Pix[p+1] = uint8(uint32(img.Pix[p+1]) * (g >> 8 & 255) / 255)
				img.Pix[p+2] = uint8(uint32(img.Pix[p+2]) * (g & 255) / 255)
			}
		}
		dst := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
		draw.NearestNeighbor.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, dst) == nil {
			out[id] = buf.Bytes()
		}
	}
	return out
}

// titles — назви блоків мовою lang; яких немає перекладено, ті англійською.
func (c *Catalog) titles(lang string) map[string]string {
	code := map[string]string{"uk": "uk_ua"}[lang]
	if code == "" {
		code = "en_us"
	}
	c.namesMu.Lock()
	defer c.namesMu.Unlock()
	if m := c.names[code]; m != nil {
		return m
	}
	m := map[string]string{}
	merge := func(data []byte) {
		var d map[string]any
		if json.Unmarshal(data, &d) != nil {
			return
		}
		for k, v := range d {
			if s, ok := v.(string); ok && shownTitle(k) {
				m[k] = s
			}
		}
	}
	langs := []string{"en_us"}
	if code != "en_us" {
		langs = append(langs, code)
	}
	jars := append([]string{}, c.vanillaJar)
	for _, mod := range c.mods {
		jars = append(jars, mod.Path)
	}
	for _, l := range langs {
		for _, path := range jars {
			if path == "" {
				continue
			}
			zr, err := zip.OpenReader(path)
			if err != nil {
				continue
			}
			for _, f := range zr.File {
				if strings.HasPrefix(f.Name, "assets/") && strings.HasSuffix(f.Name, "/lang/"+l+".json") {
					merge(readZip(f, 16<<20))
				}
			}
			_ = zr.Close()
		}
		if l != "en_us" {
			for _, data := range c.vanillaLangs(l) {
				merge(data)
			}
		}
	}
	c.names[code] = m
	return m
}

// Texts — назви з мовних файлів гри й модів за початком ключа ("gamerule.", "biome.").
func (c *Catalog) Texts(lang string, prefixes ...string) map[string]string {
	out := map[string]string{}
	for k, v := range c.titles(lang) {
		for _, p := range prefixes {
			if strings.HasPrefix(k, p) {
				out[k] = v
			}
		}
	}
	return out
}

// vanillaLangs — переклади ванілі зі сховища ассетів гри, старіші першими: ключі правил між версіями змінювались.
func (c *Catalog) vanillaLangs(code string) [][]byte {
	if c.langRoot == "" {
		return nil
	}
	list, _ := filepath.Glob(filepath.Join(c.langRoot, "indexes", "*.json"))
	mod := map[string]int64{}
	for _, p := range list {
		if st, err := os.Stat(p); err == nil {
			mod[p] = st.ModTime().UnixNano()
		}
	}
	sort.Slice(list, func(i, j int) bool { return mod[list[i]] < mod[list[j]] })
	var out [][]byte
	seen := map[string]bool{}
	for _, p := range list {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var ix struct {
			Objects map[string]struct {
				Hash string `json:"hash"`
			} `json:"objects"`
		}
		if json.Unmarshal(data, &ix) != nil {
			continue
		}
		h := ix.Objects["minecraft/lang/"+code+".json"].Hash
		if len(h) != 40 || seen[h] {
			continue
		}
		seen[h] = true
		if data, err := os.ReadFile(filepath.Join(c.langRoot, "objects", h[:2], h)); err == nil {
			out = append(out, data)
		}
	}
	return out
}

// Blocks — ID усіх блоків, які можна поставити замість інших.
func (c *Catalog) Blocks() []string {
	seen := map[string]bool{}
	if len(c.van.blocks) > 0 {
		for id := range c.van.blocks {
			seen[id] = true
		}
	} else {
		for id := range vanilla().Blocks {
			seen[id] = true
		}
	}
	for _, ix := range c.index {
		for id := range ix.blocks {
			seen[id] = true
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
