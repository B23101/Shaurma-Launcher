package cloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	rootName      = "Shaurma Launcher"
	formatVersion = 1
)

type packRef struct {
	File string `json:"f"` // ID пакета на Диску
	Off  int64  `json:"o"`
	Len  int64  `json:"l"`
}

// Repo — відкрите сховище в акаунті гравця.
type Repo struct {
	d        Drive
	cacheDir string

	mu      sync.Mutex
	folders map[string]string // шлях від кореня -> ID
	packs   map[string]packRef
	big     map[string]string // hash -> ID
	loaded  bool

	snaps     map[string]*Snapshot // копія/знімок -> прочитаний знімок
	snapFiles int
}

// Open знаходить або створює сховище. cacheDir — локальний кеш індексу пакетів.
func Open(ctx context.Context, d Drive, cacheDir string) (*Repo, error) {
	r := &Repo{d: d, cacheDir: cacheDir, folders: map[string]string{}}
	root, err := r.child(ctx, "root", rootName, true)
	if err != nil {
		return nil, err
	}
	r.folders[""] = root
	var meta struct {
		V  int    `json:"v"`
		ID string `json:"id"`
	}
	ok, err := r.readJSON(ctx, "", "repo.json", &meta)
	if err != nil {
		return nil, err
	}
	if !ok {
		meta.V, meta.ID = formatVersion, randomID()
		if err := r.writeJSON(ctx, "", "repo.json", meta); err != nil {
			return nil, err
		}
	}
	if meta.V > formatVersion {
		return nil, ErrNewerFormat
	}
	return r, nil
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// NewCloudID — ідентифікатор збірки у хмарі.
func NewCloudID() string { return "b-" + randomID() }

// newest — найсвіжіший файл з такою назвою (Диск дозволяє однакові імена).
func newest(list []Object, name string) (Object, bool) {
	var best Object
	found := false
	for _, o := range list {
		if o.Name == name && (!found || o.Modified.After(best.Modified) || (o.Modified.Equal(best.Modified) && o.ID < best.ID)) {
			best, found = o, true
		}
	}
	return best, found
}

func (r *Repo) child(ctx context.Context, parent, name string, create bool) (string, error) {
	list, err := r.d.List(ctx, parent)
	if err != nil {
		return "", err
	}
	// Найстаріша тека з назвою: два пристрої, що створили її одночасно, зійдуться на одній.
	var id string
	var best Object
	for _, o := range list {
		if o.Name == name && (id == "" || o.Modified.Before(best.Modified)) {
			id, best = o.ID, o
		}
	}
	if id != "" || !create {
		return id, nil
	}
	return r.d.Mkdir(ctx, parent, name)
}

// folder — ID теки за шляхом від кореня; "" якщо її немає і create=false.
func (r *Repo) folder(ctx context.Context, path string, create bool) (string, error) {
	r.mu.Lock()
	id, ok := r.folders[path]
	r.mu.Unlock()
	if ok {
		return id, nil
	}
	parentPath, name := "", path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		parentPath, name = path[:i], path[i+1:]
	}
	parent, err := r.folder(ctx, parentPath, create)
	if err != nil || parent == "" {
		return "", err
	}
	id, err = r.child(ctx, parent, name, create)
	if err != nil || id == "" {
		return "", err
	}
	r.mu.Lock()
	r.folders[path] = id
	r.mu.Unlock()
	return id, nil
}

// refresh забуває кешоване: інший пристрій міг видалити копію (її теки тепер у кошику) чи перепакувати об'єкти.
// Незмінні індекси пакетів лишаються в локальному кеші, тож повторне читання коштує два списки.
func (r *Repo) refresh(dir string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for path := range r.folders {
		if path == dir || strings.HasPrefix(path, dir+"/") {
			delete(r.folders, path)
		}
	}
	r.loaded = false
}

func (r *Repo) list(ctx context.Context, path string) ([]Object, error) {
	id, err := r.folder(ctx, path, false)
	if err != nil || id == "" {
		return nil, err
	}
	return r.d.List(ctx, id)
}

func (r *Repo) readAll(ctx context.Context, id string, limit int64) ([]byte, error) {
	rc, err := r.d.Download(ctx, id, 0, -1)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func (r *Repo) readJSON(ctx context.Context, dir, name string, v any) (bool, error) {
	list, err := r.list(ctx, dir)
	if err != nil {
		return false, err
	}
	o, ok := newest(list, name)
	if !ok {
		return false, nil
	}
	data, err := r.readAll(ctx, o.ID, 8<<20)
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(data, v)
}

// put створює або замінює файл dir/name.
func (r *Repo) put(ctx context.Context, dir, name string, data []byte) error {
	folder, err := r.folder(ctx, dir, true)
	if err != nil {
		return err
	}
	list, err := r.d.List(ctx, folder)
	if err != nil {
		return err
	}
	o, _ := newest(list, name)
	_, err = r.d.Upload(ctx, folder, name, o.ID, bytes.NewReader(data), int64(len(data)))
	return err
}

func (r *Repo) writeJSON(ctx context.Context, dir, name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return r.put(ctx, dir, name, data)
}

// Quota — місце на Диску.
func (r *Repo) Quota(ctx context.Context) (Quota, error) { return r.d.Quota(ctx) }

type indexCache map[string]map[string][2]int64 // ID idx-файлу -> hash -> {off,len}

// loadIndex будує hash -> місце на Диску. Пакети незмінні, тож їхні індекси кешуються локально.
func (r *Repo) loadIndex(ctx context.Context) error {
	r.mu.Lock()
	loaded := r.loaded
	r.mu.Unlock()
	if loaded {
		return nil
	}
	list, err := r.list(ctx, "objects/packs")
	if err != nil {
		return err
	}
	big, err := r.list(ctx, "objects/big")
	if err != nil {
		return err
	}
	cachePath := filepath.Join(r.cacheDir, "cloud-index.json")
	cache, fresh := indexCache{}, indexCache{}
	if data, err := os.ReadFile(cachePath); err == nil {
		_ = json.Unmarshal(data, &cache)
	}
	byName := map[string]string{}
	for _, o := range list {
		byName[o.Name] = o.ID
	}
	packs := map[string]packRef{}
	for _, o := range list {
		base, isIdx := strings.CutSuffix(o.Name, ".idx")
		pack := byName[base+".pack"]
		if !isIdx || pack == "" {
			continue
		}
		entries, ok := cache[o.ID]
		if !ok {
			data, err := r.readAll(ctx, o.ID, 64<<20)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(data, &entries); err != nil {
				continue // пошкоджений індекс: об'єкти просто заллються ще раз
			}
		}
		fresh[o.ID] = entries
		for h, e := range entries {
			packs[h] = packRef{File: pack, Off: e[0], Len: e[1]}
		}
	}
	bigs := map[string]string{}
	for _, o := range big {
		if h, ok := strings.CutSuffix(o.Name, ".blob"); ok {
			bigs[h] = o.ID
		}
	}
	if err := os.MkdirAll(r.cacheDir, 0o700); err == nil {
		_ = atomicfile.WriteJSONAtomic(cachePath, fresh)
	}
	r.mu.Lock()
	r.packs, r.big, r.loaded = packs, bigs, true
	r.mu.Unlock()
	return nil
}

func (r *Repo) has(hash string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, a := r.packs[hash]
	_, b := r.big[hash]
	return a || b
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
