// Package mascot зберігає талісмани сторінки збірок: персонажів зі скінами, картинки й 3D-моделі, а також правила,
// коли й де їх показувати.
package mascot

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	KindCharacter = "character"
	KindImage     = "image"
	KindModel     = "model"

	maxImage = 40 << 20
	maxModel = 120 << 20
	maxSkin  = 1 << 20
	maxItems = 200
)

// Seasons — пори року, до яких можна прив'язати талісман.
var Seasons = []string{"winter", "spring", "summer", "autumn"}

// Item — один талісман бібліотеки.
type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// File — картинка, модель або скін; Cape — плащ персонажа. Лежать поруч з індексом.
	File    string   `json:"file"`
	Cape    string   `json:"cape,omitempty"`
	Slim    bool     `json:"slim,omitempty"`
	Seasons []string `json:"seasons,omitempty"`
	// Anim — рух персонажа або назва анімації моделі; порожньо — типова.
	Anim string `json:"anim,omitempty"`
	// Pose — зміщення суглобів поверх руху, у радіанах; Yaw — куди дивиться.
	Pose  map[string]float64 `json:"pose,omitempty"`
	Yaw   float64            `json:"yaw"`
	Speed float64            `json:"speed"`
	// Still — лише один кадр, без руху.
	Still     bool  `json:"still,omitempty"`
	CreatedAt int64 `json:"createdAt"`
}

// Settings — який талісман показувати й де.
type Settings struct {
	On bool `json:"on"`
	// Mode: one — завжди вибраний; season — за порою року; day — щодня інший; open — інший щоразу, як відкрито сторінку.
	Mode    string `json:"mode"`
	Current string `json:"current"`
	Side    string `json:"side"` // left | center | right
	// Size — висота у відсотках робочої зони; Opacity — у відсотках.
	Size    int  `json:"size"`
	Opacity int  `json:"opacity"`
	OffsetX int  `json:"offsetX"`
	OffsetY int  `json:"offsetY"`
	Flip    bool `json:"flip"`
	// Roam — живий персонаж ходить з гравцем по всіх сторінках; RoamSize — його висота там, у пікселях.
	Roam     bool `json:"roam"`
	RoamSize int  `json:"roamSize"`
	// Talk — як часто персонаж говорить: off | rare | normal | often.
	Talk string `json:"talk"`
	// AI — вільну розмову веде ШІ-сервіс; без дозволу персонаж відповідає лише готовими фразами.
	AI bool `json:"ai"`
}

// State — усе, що потрібно інтерфейсу.
type State struct {
	Settings Settings `json:"settings"`
	Items    []Item   `json:"items"`
}

func defaults() Settings {
	return Settings{Mode: "one", Side: "right", Size: 55, Opacity: 100, RoamSize: 130, Talk: "normal"}
}

// Store — бібліотека в одній теці.
type Store struct {
	Dir string
	mu  sync.Mutex
}

func (s *Store) index() string { return filepath.Join(s.Dir, "mascots.json") }

func (s *Store) load() (State, error) {
	st := State{Settings: defaults(), Items: []Item{}}
	data, err := os.ReadFile(s.index())
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		// Файли талісманів лишаються: пошкоджений перелік відкладається, а не затирається.
		_ = os.Rename(s.index(), s.index()+".broken")
		return State{Settings: defaults(), Items: []Item{}}, nil
	}
	if st.Items == nil {
		st.Items = []Item{}
	}
	st.Settings = clean(st.Settings)
	return st, nil
}

func (s *Store) save(st State) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(s.index(), data, 0o644)
}

func clean(c Settings) Settings {
	d := defaults()
	if !slices.Contains([]string{"one", "season", "day", "open"}, c.Mode) {
		c.Mode = d.Mode
	}
	if !slices.Contains([]string{"left", "center", "right"}, c.Side) {
		c.Side = d.Side
	}
	if !slices.Contains([]string{"off", "rare", "normal", "often"}, c.Talk) {
		c.Talk = d.Talk
	}
	if c.RoamSize == 0 {
		c.RoamSize = d.RoamSize
	}
	c.RoamSize = min(max(c.RoamSize, 80), 260)
	if c.Size == 0 {
		c.Size = d.Size
	}
	if c.Opacity == 0 {
		c.Opacity = d.Opacity
	}
	c.Size, c.Opacity = min(max(c.Size, 15), 100), min(max(c.Opacity, 10), 100)
	c.OffsetX, c.OffsetY = min(max(c.OffsetX, -400), 400), min(max(c.OffsetY, -400), 400)
	return c
}

func (s *Store) Get() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Store) update(fn func(st *State) error) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return st, err
	}
	if err := fn(&st); err != nil {
		return st, err
	}
	return st, s.save(st)
}

func (s *Store) SaveSettings(c Settings) (State, error) {
	return s.update(func(st *State) error { st.Settings = clean(c); return nil })
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func cleanItem(it Item) Item {
	it.Name = strings.TrimSpace(it.Name)
	if r := []rune(it.Name); len(r) > 60 {
		it.Name = string(r[:60])
	}
	it.Seasons = slices.DeleteFunc(slices.Clone(it.Seasons), func(x string) bool { return !slices.Contains(Seasons, x) })
	if len([]rune(it.Anim)) > 120 {
		it.Anim = ""
	}
	pose := map[string]float64{}
	for k, v := range it.Pose {
		if len(k) <= 4 && len(pose) < 32 && !math.IsNaN(v) && math.Abs(v) <= math.Pi && v != 0 {
			pose[k] = v
		}
	}
	it.Pose = pose
	if !(it.Yaw >= -math.Pi && it.Yaw <= math.Pi) {
		it.Yaw = 0
	}
	if !(it.Speed >= 0.2 && it.Speed <= 3) {
		it.Speed = 1
	}
	return it
}

// SaveCharacter створює або оновлює персонажа. skin і cape — PNG; nil для наявного персонажа лишає файл як є.
func (s *Store) SaveCharacter(it Item, skin, cape []byte, dropCape bool) (State, error) {
	if skin != nil {
		if err := checkSkin(skin); err != nil {
			return State{}, err
		}
	}
	if len(cape) > maxSkin {
		return State{}, errors.New("плащ завеликий")
	}
	return s.update(func(st *State) error {
		i := slices.IndexFunc(st.Items, func(x Item) bool { return x.ID == it.ID })
		it = cleanItem(it)
		it.Kind = KindCharacter
		var old []string
		if i < 0 {
			if skin == nil {
				return errors.New("виберіть скін")
			}
			if len(st.Items) >= maxItems {
				return errors.New("бібліотека заповнена")
			}
			it.ID, it.CreatedAt, it.File, it.Cape = newID(), time.Now().UnixMilli(), "", ""
		} else {
			if st.Items[i].Kind != KindCharacter {
				return errors.New("це не персонаж")
			}
			it.CreatedAt, it.File, it.Cape = st.Items[i].CreatedAt, st.Items[i].File, st.Items[i].Cape
		}
		// Нова назва файлу щоразу: інакше браузер показав би попередній скін із кешу.
		put := func(field *string, kind string, data []byte) error {
			name := it.ID + "-" + kind + "-" + newID()[:6] + ".png"
			if err := s.write(name, data); err != nil {
				return err
			}
			if *field != "" {
				old = append(old, *field)
			}
			*field = name
			return nil
		}
		if skin != nil {
			if err := put(&it.File, "skin", skin); err != nil {
				return err
			}
		}
		if dropCape && it.Cape != "" {
			old, it.Cape = append(old, it.Cape), ""
		}
		if len(cape) > 0 {
			if err := put(&it.Cape, "cape", cape); err != nil {
				return err
			}
		}
		if i < 0 {
			st.Items = append(st.Items, it)
			pickFirst(st, it.ID)
		} else {
			st.Items[i] = it
		}
		s.forget(old)
		return nil
	})
}

// pickFirst: перший талісман одразу видно, вмикати його окремо не треба.
func pickFirst(st *State, id string) {
	if len(st.Items) == 1 {
		st.Settings.On, st.Settings.Current = true, id
	}
}

func checkSkin(data []byte) error {
	if len(data) > maxSkin {
		return errors.New("скін завеликий")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" || cfg.Width < 64 || cfg.Width > 1024 || cfg.Height != cfg.Width && cfg.Height*2 != cfg.Width {
		return errors.New("скін має бути PNG 64×64 або 64×32")
	}
	return nil
}

func (s *Store) write(name string, data []byte) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(s.Dir, name), data, 0o644)
}

func (s *Store) forget(names []string) {
	for _, n := range names {
		if n != "" && n == filepath.Base(n) {
			_ = os.Remove(filepath.Join(s.Dir, n))
		}
	}
}

// AddFile додає картинку (PNG, JPG, GIF, WebP) або модель (GLB, glTF).
func (s *Store) AddFile(path string) (State, error) {
	ext := strings.ToLower(filepath.Ext(path))
	kind, limit := KindImage, int64(maxImage)
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	case ".glb", ".gltf":
		kind, limit = KindModel, maxModel
	default:
		return State{}, errors.New("підтримуються PNG, JPG, GIF, WebP, GLB і glTF")
	}
	info, err := os.Stat(path)
	if err != nil {
		return State{}, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > limit {
		return State{}, fmt.Errorf("файл порожній або більший за %d МБ", limit>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	switch {
	case kind == KindImage:
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 8192 || cfg.Height > 8192 {
			return State{}, errors.New("картинка не читається або більша за 8192 пікселі")
		}
	case ext == ".glb":
		if len(data) < 20 || string(data[:4]) != "glTF" || data[4] != 2 {
			return State{}, errors.New("це не модель GLB 2.0")
		}
	default:
		if data, err = packGLTF(data, filepath.Dir(path)); err != nil {
			return State{}, err
		}
	}
	return s.update(func(st *State) error {
		if len(st.Items) >= maxItems {
			return errors.New("бібліотека заповнена")
		}
		id := newID()
		it := cleanItem(Item{ID: id, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Kind: kind, File: id + ext, CreatedAt: time.Now().UnixMilli()})
		if err := s.write(it.File, data); err != nil {
			return err
		}
		st.Items = append(st.Items, it)
		pickFirst(st, id)
		return nil
	})
}

// packGLTF вкладає в glTF файли, що лежать поруч: у бібліотеці модель має бути одним файлом.
func packGLTF(data []byte, dir string) ([]byte, error) {
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil || doc["asset"] == nil {
		return nil, errors.New("це не модель glTF")
	}
	total := len(data)
	for _, key := range []string{"buffers", "images"} {
		list, _ := doc[key].([]any)
		for _, x := range list {
			m, _ := x.(map[string]any)
			uri, _ := m["uri"].(string)
			if uri == "" || strings.HasPrefix(uri, "data:") {
				continue
			}
			name, err := url.PathUnescape(uri)
			if err != nil || !filepath.IsLocal(filepath.FromSlash(name)) {
				return nil, fmt.Errorf("модель посилається на файл поза своєю текою: %s", uri)
			}
			file := filepath.Join(dir, filepath.FromSlash(name))
			info, err := os.Stat(file)
			if err != nil {
				return nil, fmt.Errorf("поруч із моделлю немає файлу %s", name)
			}
			if total += int(info.Size()); total > maxModel {
				return nil, errors.New("модель завелика")
			}
			part, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
			if key == "buffers" || kind == "" {
				kind = "application/octet-stream"
			}
			m["uri"] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(part)
		}
	}
	return json.Marshal(doc)
}

// Edit міняє назву, пори року, рух і напрям, не чіпаючи файлів.
func (s *Store) Edit(it Item) (State, error) {
	return s.update(func(st *State) error {
		i := slices.IndexFunc(st.Items, func(x Item) bool { return x.ID == it.ID })
		if i < 0 {
			return errors.New("талісман не знайдено")
		}
		old := st.Items[i]
		it.Kind, it.File, it.Cape, it.CreatedAt = old.Kind, old.File, old.Cape, old.CreatedAt
		st.Items[i] = cleanItem(it)
		return nil
	})
}

func (s *Store) Delete(id string) (State, error) {
	return s.update(func(st *State) error {
		i := slices.IndexFunc(st.Items, func(x Item) bool { return x.ID == id })
		if i < 0 {
			return nil
		}
		it := st.Items[i]
		st.Items = slices.Delete(st.Items, i, i+1)
		if st.Settings.Current == id {
			st.Settings.Current = ""
			if len(st.Items) > 0 {
				st.Settings.Current = st.Items[0].ID
			}
		}
		s.forget([]string{it.File, it.Cape})
		return nil
	})
}

// Path — шлях до файлу талісмана; "" — такого в бібліотеці немає.
func (s *Store) Path(name string) string {
	st, err := s.Get()
	if err != nil || name == "" || name != filepath.Base(name) {
		return ""
	}
	for _, it := range st.Items {
		if it.File == name || it.Cape == name {
			return filepath.Join(s.Dir, name)
		}
	}
	return ""
}
