package blockinfo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"
)

// Вигляд блоків: у пам'яті каталогу та на диску. Для запечених карт кожен блок — окрема модель, і порахувати
// їх тисячі варто лише раз.

// Версію треба змінити, коли lookOf починає давати інші кольори.
const looksVersion = 1

type lookStore struct {
	mu    sync.Mutex
	known map[string]Look
	// busy — блоки, які зараз рахує інший потік.
	busy map[string]chan struct{}
	// disk — jar, із якого взято блок -> його блоки на диску; dirty — з незаписаними.
	disk  map[string]map[string]Look
	dirty map[string]bool
}

func (c *Catalog) looksFile(jar string) string {
	k, ok := keyOf(jar)
	if !ok || IndexDir == "" {
		return ""
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "looks%d|%s|%s|%d|%d", looksVersion, c.vanillaJar, k.path, k.size, k.mod))
	return filepath.Join(IndexDir, fmt.Sprintf("looks-%x.json", sum[:12]))
}

// stored — вигляд блоків цього jar із диска. Викликається під s.mu.
func (c *Catalog) stored(jar string) map[string]Look {
	s := &c.look
	if m := s.disk[jar]; m != nil {
		return m
	}
	m := map[string]Look{}
	if path := c.looksFile(jar); path != "" {
		if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &m) != nil {
			m = map[string]Look{}
		}
	}
	if s.disk == nil {
		s.disk = map[string]map[string]Look{}
	}
	s.disk[jar] = m
	return m
}

// SaveLooks записує пораховане на диск. Помилка запису означає лише повторний підрахунок.
func (c *Catalog) SaveLooks() {
	s := &c.look
	files := map[string][]byte{}
	s.mu.Lock()
	for jar := range s.dirty {
		if path := c.looksFile(jar); path != "" {
			if data, err := json.Marshal(s.disk[jar]); err == nil {
				files[path] = data
			}
		}
	}
	s.dirty = nil
	s.mu.Unlock()
	if len(files) == 0 || os.MkdirAll(IndexDir, 0o755) != nil {
		return
	}
	for path, data := range files {
		tmp, err := os.CreateTemp(IndexDir, "*.tmp")
		if err != nil {
			return
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
			_ = os.Remove(tmp.Name())
		}
	}
}

// Look — вигляд блока; ok=false, якщо він невідомий. Перед малюванням викликається Prepare.
func (c *Catalog) Look(id string) (Look, bool) {
	c.look.mu.Lock()
	defer c.look.mu.Unlock()
	l, ok := c.look.known[id]
	return l, ok && l != unknownLook
}

var unknownLook = Look{RGB: 1 << 24}

// Prepare визначає вигляд блоків, яких ще немає в пам'яті. Кілька потоків рахують різні блоки одночасно, а на
// той самий блок чекають, не рахуючи його вдруге.
func (c *Catalog) Prepare(ids []string) {
	s := &c.look
	type job struct {
		id  string
		jar [2]string
	}
	var mine []job
	var wait []chan struct{}
	s.mu.Lock()
	for _, id := range ids {
		if _, ok := s.known[id]; ok {
			continue
		}
		if ch := s.busy[id]; ch != nil {
			wait = append(wait, ch)
			continue
		}
		if l, ok := parseLook(vanilla().Blocks[id]); ok {
			s.known[id] = l
			continue
		}
		jar, ok := c.sourceOf(id)
		if !ok {
			s.known[id] = unknownLook
			continue
		}
		if l, ok := c.stored(jar[0])[id]; ok {
			s.known[id] = l
			continue
		}
		s.busy[id] = make(chan struct{})
		mine = append(mine, job{id, jar})
	}
	s.mu.Unlock()

	if len(mine) > 0 {
		open := c.session()
		for i, j := range mine {
			func() {
				l := unknownLook
				// Збій на одному пошкодженому блоці не лишає інші потоки чекати.
				defer func() {
					s.mu.Lock()
					defer s.mu.Unlock()
					s.known[j.id] = l
					if l != unknownLook {
						c.stored(j.jar[0])[j.id] = l
						if s.dirty == nil {
							s.dirty = map[string]bool{}
						}
						s.dirty[j.jar[0]] = true
					}
					close(s.busy[j.id])
					delete(s.busy, j.id)
				}()
				if i == 0 || mine[i-1].jar != j.jar {
					open.first = open.open(j.jar)
				}
				if found, _, ok := lookWith(open.read, open.texture, j.id); ok {
					l = found
				}
			}()
		}
		open.close()
	}
	for _, ch := range wait {
		<-ch
	}
}

// sourceOf — jar, у якому описано блок.
func (c *Catalog) sourceOf(id string) ([2]string, bool) {
	if i, nested, ok := c.findBlock(id); ok {
		return [2]string{c.mods[i].Path, nested}, true
	}
	// Блок без blockstates у jar (мод створює його під час запуску): шукається текстура з тією ж назвою.
	if ns, _ := splitID(id); ns != "minecraft" {
		if i, ok := c.byNS[ns]; ok {
			return [2]string{c.mods[i].Path, c.index[i].namespaces[ns]}, true
		}
	}
	return [2]string{}, false
}

// textureStore — розпаковані текстури: одна й та сама потрібна багатьом запеченим блокам.
type textureStore struct {
	mu     sync.Mutex
	images map[string]*image.NRGBA
	bytes  int
}

const maxTextures = 64 << 20

func (s *session) texture(id string) *image.NRGBA {
	t := &s.c.textures
	t.mu.Lock()
	img, ok := t.images[id]
	t.mu.Unlock()
	if ok {
		return img
	}
	img = loadTexture(s.read, id)
	t.mu.Lock()
	defer t.mu.Unlock()
	size := 0
	if img != nil {
		size = len(img.Pix)
	}
	if t.images == nil || t.bytes+size > maxTextures {
		t.images, t.bytes = map[string]*image.NRGBA{}, 0
	}
	t.images[id], t.bytes = img, t.bytes+size
	return img
}
