package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/share"
)

// Види копій.
const (
	KindBuild  = "build"
	KindServer = "server"
	KindWorld  = "world"
)

// Source — файл, який не треба тримати в хмарі: його можна скачати з CDN.
type Source struct {
	Modrinth string `json:"mr,omitempty"`
	Version  string `json:"mv,omitempty"`
	CF       int    `json:"cf,omitempty"`
	CFFile   int    `json:"cff,omitempty"`
	URL      string `json:"u"`
}

// Valid — посилання лише на CDN Modrinth або CurseForge.
func (s *Source) Valid() bool {
	if s == nil {
		return false
	}
	if share.ValidCDNURL(s.URL) {
		return true
	}
	for _, p := range []string{"https://edge.forgecdn.net/", "https://mediafilez.forgecdn.net/"} {
		if strings.HasPrefix(s.URL, p) {
			return true
		}
	}
	return false
}

// File — рядок знімка.
type File struct {
	Path string  `json:"p"`
	Size int64   `json:"s"`
	Hash string  `json:"h"`
	Src  *Source `json:"src,omitempty"`
	// Mod — ID мода з його jar: за ним упізнається той самий мод під іншою назвою файлу.
	Mod string `json:"mod,omitempty"`
}

// Selection — що гравець вибрав у вікні. Шляхи поза вибором не вважаються видаленими.
type Selection struct {
	Included []string `json:"included"`
	Excluded []string `json:"excluded"`
}

// Has — чи входить шлях у копію. Службові записи (@…) керуються окремо від дерева.
func (s Selection) Has(path string) bool {
	return export.PathInCopy(s.Included, s.Excluded, path)
}

// Snapshot — один стан збірки, сервера чи світу.
type Snapshot struct {
	V      int    `json:"v"`
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	// Merged — версії інших гілок, злиті в цю.
	Merged []string `json:"merged,omitempty"`
	// Line — усі попередні версії, з яких виросла ця, нові першими.
	Line []string `json:"line,omitempty"`
	// Device — гілка: збірка на певному ПК. Build — як ця збірка там зветься.
	Device     string            `json:"device"`
	DeviceName string            `json:"deviceName,omitempty"`
	Build      string            `json:"build,omitempty"`
	Generation int               `json:"generation"`
	At         time.Time         `json:"at"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Meta       map[string]string `json:"meta,omitempty"`
	Selection  Selection         `json:"selection"`
	Files      []File            `json:"files"`
}

// Index — шлях -> файл.
func (s *Snapshot) Index() map[string]File {
	m := map[string]File{}
	if s != nil {
		for _, f := range s.Files {
			m[f.Path] = f
		}
	}
	return m
}

// Size — повний обсяг копії.
func (s *Snapshot) Size() int64 {
	var n int64
	for _, f := range s.Files {
		n += f.Size
	}
	return n
}

// Stored — скільки з копії лежить на Диску: моди з Modrinth туди не заливаються.
func (s *Snapshot) Stored() int64 {
	var n int64
	for _, f := range s.Files {
		if f.Src == nil {
			n += f.Size
		}
	}
	return n
}

// Usage — усе, що лаунчер займає на Диску (разом із давнішими версіями), і самі копії.
func (r *Repo) Usage(ctx context.Context) (int64, []BuildInfo, error) {
	r.refresh("objects")
	r.refresh("builds")
	builds, err := r.Builds(ctx)
	if err != nil {
		return 0, nil, err
	}
	dirs := []string{"objects/packs", "objects/big"}
	for _, b := range builds {
		dirs = append(dirs, buildDir(b.ID)+"/snapshots")
	}
	// Кожна тека — окремий запит до Диска, тож вони йдуть паралельно.
	sizes := make([]int64, len(dirs))
	errs := make([]error, len(dirs))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			list, err := r.list(ctx, dir)
			errs[i] = err
			for _, o := range list {
				sizes[i] += o.Size
			}
		})
	}
	wg.Wait()
	var total int64
	for i := range dirs {
		if errs[i] != nil {
			return 0, nil, errs[i]
		}
		total += sizes[i]
	}
	return total, builds, nil
}

// DeleteSnapshot прибирає одну версію; коли версій не лишилось — і саму копію.
// Повертає час найновішої з решти (нульовий, якщо нічого не лишилось).
func (r *Repo) DeleteSnapshot(ctx context.Context, cloudID, id string) (time.Time, error) {
	return r.removeSnapshot(ctx, cloudID, id, r.d.Trash)
}

func (r *Repo) removeSnapshot(ctx context.Context, cloudID, id string, remove func(context.Context, string) error) (time.Time, error) {
	var newest time.Time
	if err := checkID(cloudID); err != nil {
		return newest, err
	}
	r.refresh(buildDir(cloudID))
	list, err := r.list(ctx, buildDir(cloudID)+"/snapshots")
	if err != nil {
		return newest, err
	}
	found, left := "", 0
	for _, o := range list {
		name, ok := strings.CutSuffix(o.Name, ".json.zst")
		if !ok {
			continue
		}
		if name == id {
			found = o.ID
			continue
		}
		left++
		if at, ok := snapshotTime(name); ok && at.After(newest) {
			newest = at
		}
	}
	if found == "" {
		return newest, ErrNotFound
	}
	r.forgetSnapshots()
	if left == 0 {
		return newest, r.Delete(ctx, cloudID)
	}
	return newest, remove(ctx, found)
}

// Trim лишає keepCount найновіших версій, не старших за keepDays днів; 0 — без обмеження.
// Найновіша лишається завжди. Повертає ID прибраних.
// purge — видалити прибрані версії та їхні вже нікому не потрібні дані назавжди, а не в кошик.
func (r *Repo) Trim(ctx context.Context, cloudID string, keepCount, keepDays int, purge bool) ([]string, error) {
	if keepCount <= 0 && keepDays <= 0 {
		return nil, nil
	}
	if err := checkID(cloudID); err != nil {
		return nil, err
	}
	r.refresh(buildDir(cloudID))
	history, err := r.History(ctx, cloudID)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	var removed []string
	remove := r.d.Trash
	dead := map[string]bool{}
	if purge {
		remove = r.d.Delete
	}
	for i, h := range history {
		if i == 0 || !(keepCount > 0 && i >= keepCount || keepDays > 0 && h.At.Before(cutoff)) {
			continue
		}
		if purge {
			snap, err := r.Snapshot(ctx, cloudID, h.ID)
			if err != nil {
				return removed, err
			}
			for _, f := range snap.Files {
				dead[f.Hash] = true
			}
		}
		if _, err := r.removeSnapshot(ctx, cloudID, h.ID, remove); err != nil {
			return removed, err
		}
		removed = append(removed, h.ID)
	}
	if len(dead) == 0 {
		return removed, nil
	}
	return removed, r.purgeObjects(ctx, dead, time.Now())
}

// Validate — знімок з мережі вважається ворожим.
func (s *Snapshot) Validate() error {
	if s.V > formatVersion {
		return ErrNewerFormat
	}
	if len(s.Files) > share.MaxFiles {
		return fmt.Errorf("забагато файлів у копії")
	}
	var total int64
	seen := map[string]bool{}
	for _, f := range s.Files {
		if !strings.HasPrefix(f.Path, "@") {
			if err := share.ValidateRelPath(f.Path); err != nil {
				return err
			}
		}
		key := strings.ToLower(f.Path)
		if seen[key] {
			return fmt.Errorf("повтор шляху в копії: %q", f.Path)
		}
		seen[key] = true
		if f.Size < 0 || len(f.Hash) != 64 || strings.Trim(f.Hash, "0123456789abcdef") != "" {
			return fmt.Errorf("некоректний запис у копії: %q", f.Path)
		}
		if f.Src != nil && !f.Src.Valid() {
			return fmt.Errorf("посилання не на CDN: %q", f.Path)
		}
		if total += f.Size; total > share.MaxTotalBytes {
			return fmt.Errorf("копія завелика")
		}
	}
	return nil
}

func compress(data []byte) []byte {
	w, _ := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	defer w.Close()
	return w.EncodeAll(data, nil)
}

func decompress(data []byte, limit uint64) ([]byte, error) {
	r, err := zstd.NewReader(nil, zstd.WithDecoderMaxMemory(limit), zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.DecodeAll(data, nil)
}

// BuildInfo — meta.json: картка в «У хмарі».
type BuildInfo struct {
	ID         string            `json:"id"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Meta       map[string]string `json:"meta,omitempty"`
	Head       string            `json:"head"`
	At         time.Time         `json:"at"`
	DeviceName string            `json:"deviceName,omitempty"`
	Size       int64             `json:"size"`
	Stored     int64             `json:"stored,omitempty"`
}

// Head — останній знімок, який відправив пристрій.
type Head struct {
	Snapshot   string    `json:"snapshot"`
	Device     string    `json:"device"`
	DeviceName string    `json:"deviceName"`
	Build      string    `json:"build,omitempty"`
	Generation int       `json:"generation"`
	At         time.Time `json:"at"`
	Line       []string  `json:"line,omitempty"`
}

func buildDir(cloudID string) string { return "builds/" + cloudID }

func checkID(id string) error {
	if id == "" || len(id) > 80 || strings.ContainsAny(id, `/\.'"`) {
		return fmt.Errorf("некоректний ідентифікатор копії")
	}
	return nil
}

// Heads — остання версія кожної гілки, нові першими.
func (r *Repo) Heads(ctx context.Context, cloudID string) ([]Head, error) {
	if err := checkID(cloudID); err != nil {
		return nil, err
	}
	r.refresh(buildDir(cloudID))
	list, err := r.list(ctx, buildDir(cloudID)+"/heads")
	if err != nil {
		return nil, err
	}
	var out []Head
	for _, o := range list {
		data, err := r.readAll(ctx, o.ID, 1<<20)
		if err != nil {
			return nil, err
		}
		var h Head
		if json.Unmarshal(data, &h) != nil || h.Snapshot == "" {
			continue
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Generation != out[j].Generation {
			return out[i].Generation > out[j].Generation
		}
		return out[i].At.After(out[j].At)
	})
	return out, nil
}

// Latest — найсвіжіша версія серед усіх гілок; nil — копій немає.
func (r *Repo) Latest(ctx context.Context, cloudID string) (*Head, error) {
	heads, err := r.Heads(ctx, cloudID)
	if err != nil || len(heads) == 0 {
		return nil, err
	}
	return &heads[0], nil
}

// cachedFiles — скільки рядків файлів тримають у пам'яті прочитані знімки.
const cachedFiles = 200_000

// Snapshot читає знімок. Знімки незмінні, тому прочитані лишаються в пам'яті; змінювати їх не можна.
func (r *Repo) Snapshot(ctx context.Context, cloudID, id string) (*Snapshot, error) {
	if err := checkID(cloudID); err != nil {
		return nil, err
	}
	key := cloudID + "/" + id
	r.mu.Lock()
	known := r.snaps[key]
	r.mu.Unlock()
	if known != nil {
		return known, nil
	}
	s, err := r.readSnapshot(ctx, cloudID, id)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.snaps == nil || r.snapFiles+len(s.Files) > cachedFiles {
		r.snaps, r.snapFiles = map[string]*Snapshot{}, 0
	}
	r.snaps[key], r.snapFiles = s, r.snapFiles+len(s.Files)
	return s, nil
}

func (r *Repo) forgetSnapshots() {
	r.mu.Lock()
	r.snaps, r.snapFiles = nil, 0
	r.mu.Unlock()
}

func (r *Repo) readSnapshot(ctx context.Context, cloudID, id string) (*Snapshot, error) {
	list, err := r.list(ctx, buildDir(cloudID)+"/snapshots")
	if err != nil {
		return nil, err
	}
	o, ok := newest(list, id+".json.zst")
	if !ok {
		return nil, ErrNotFound
	}
	raw, err := r.readAll(ctx, o.ID, 64<<20)
	if err != nil {
		return nil, err
	}
	data, err := decompress(raw, 256<<20)
	if err != nil {
		return nil, fmt.Errorf("копія пошкоджена: %w", err)
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("копія пошкоджена: %w", err)
	}
	return &s, s.Validate()
}

// HistoryEntry — рядок історії копій.
type HistoryEntry struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

func snapshotTime(id string) (time.Time, bool) {
	parts := strings.Split(id, "-")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	ms, err := strconv.ParseInt(parts[1], 36, 64)
	return time.UnixMilli(ms), err == nil
}

func newSnapshotID(at time.Time) string {
	return "s-" + strconv.FormatInt(at.UnixMilli(), 36) + "-" + randomID()[:6]
}

// History — знімки, нові першими.
func (r *Repo) History(ctx context.Context, cloudID string) ([]HistoryEntry, error) {
	if err := checkID(cloudID); err != nil {
		return nil, err
	}
	list, err := r.list(ctx, buildDir(cloudID)+"/snapshots")
	if err != nil {
		return nil, err
	}
	var out []HistoryEntry
	for _, o := range list {
		if id, ok := strings.CutSuffix(o.Name, ".json.zst"); ok {
			if at, ok := snapshotTime(id); ok {
				out = append(out, HistoryEntry{ID: id, At: at})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// Builds — усе, що є в хмарі акаунта.
func (r *Repo) Builds(ctx context.Context) ([]BuildInfo, error) {
	list, err := r.list(ctx, "builds")
	if err != nil {
		return nil, err
	}
	// Кожна картка — окремий запит до Диска: по черзі десяток копій читався б кілька секунд.
	found := make([]BuildInfo, len(list))
	errs := make([]error, len(list))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, o := range list {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			var info BuildInfo
			ok, err := r.readJSON(ctx, "builds/"+o.Name, "meta.json", &info)
			if err != nil {
				errs[i] = err
			} else if ok && info.ID == o.Name && info.Head != "" {
				found[i] = info
			}
		})
	}
	wg.Wait()
	var out []BuildInfo
	for i := range found {
		if errs[i] != nil {
			return nil, errs[i]
		}
		if found[i].ID != "" {
			out = append(out, found[i])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// Delete прибирає збірку з хмари (у кошик Диска). Об'єкти забере прибирання.
func (r *Repo) Delete(ctx context.Context, cloudID string) error {
	if err := checkID(cloudID); err != nil {
		return err
	}
	id, err := r.folder(ctx, buildDir(cloudID), false)
	if err != nil || id == "" {
		return err
	}
	if err := r.d.Trash(ctx, id); err != nil {
		return err
	}
	r.forgetSnapshots()
	r.mu.Lock()
	for path := range r.folders {
		if strings.HasPrefix(path, buildDir(cloudID)) {
			delete(r.folders, path)
		}
	}
	r.mu.Unlock()
	return nil
}
