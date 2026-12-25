package cloud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/share"
)

const (
	packTarget = 32 << 20
	bigFile    = share.BigFileThreshold
)

// Item — локальний файл копії: або шлях на диску, або готові байти (службові записи, очищені від секретів).
type Item struct {
	Path string
	Abs  string
	Data []byte
	Size int64
	Hash string // порожній — порахувати
	Src  *Source
	Mod  string
}

// HashBytes — SHA-256 у hex.
func HashBytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// HashFile — SHA-256 і розмір файлу.
func HashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// Progress — байти нового вмісту.
type Progress func(done, total int64)

// Hash дораховує хеші й розміри, читаючи кілька файлів одночасно.
func Hash(ctx context.Context, items []Item) error {
	var (
		wg     sync.WaitGroup
		once   sync.Once
		failed error
		stop   atomic.Bool
		next   = make(chan *Item)
	)
	// Більше чотирьох читань одночасно лише заважають жорсткому диску.
	for range min(4, runtime.NumCPU()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range next {
				h, n, err := HashFile(it.Abs)
				if err != nil {
					once.Do(func() { failed = err })
					stop.Store(true)
					continue
				}
				it.Hash, it.Size = h, n
			}
		}()
	}
	for i := range items {
		it := &items[i]
		if ctx.Err() != nil || stop.Load() {
			break
		}
		if it.Data != nil {
			it.Hash, it.Size = HashBytes(it.Data), int64(len(it.Data))
		} else if it.Hash == "" {
			next <- it
		}
	}
	close(next)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return failed
}

// Missing — унікальні файли, яких у хмарі ще немає, та їхній обсяг.
func (r *Repo) Missing(ctx context.Context, items []Item) ([]Item, int64, error) {
	if err := r.loadIndex(ctx); err != nil {
		return nil, 0, err
	}
	var out []Item
	var total int64
	seen := map[string]bool{}
	for _, it := range items {
		if it.Src != nil || seen[it.Hash] || r.has(it.Hash) {
			continue
		}
		seen[it.Hash] = true
		out = append(out, it)
		total += it.Size
	}
	return out, total, nil
}

func content(it Item) ([]byte, error) {
	data := it.Data
	if data == nil {
		var err error
		if data, err = os.ReadFile(it.Abs); err != nil {
			return nil, err
		}
	}
	if HashBytes(data) != it.Hash {
		return nil, fmt.Errorf("файл %s змінився під час відправлення", it.Path)
	}
	return data, nil
}

func (r *Repo) upload(ctx context.Context, items []Item, total int64, progress Progress) error {
	var done int64
	step := func(n int64) {
		done += n
		if progress != nil {
			progress(done, total)
		}
	}
	step(0)
	var buf bytes.Buffer
	entries := map[string][2]int64{}
	var pending int64
	flush := func() error {
		if len(entries) == 0 {
			return nil
		}
		if err := r.writePack(ctx, buf.Bytes(), entries); err != nil {
			return err
		}
		step(pending)
		buf.Reset()
		entries, pending = map[string][2]int64{}, 0
		return nil
	}
	// Порядок за хешем: після обриву той самий набір дає ті самі пакети й продовжує ту саму заливку.
	byHash := map[string]Item{}
	for _, it := range items {
		byHash[it.Hash] = it
	}
	for _, hash := range sortedKeys(byHash) {
		it := byHash[hash]
		if it.Size > bigFile {
			if err := r.uploadBig(ctx, it); err != nil {
				return err
			}
			step(it.Size)
			continue
		}
		data, err := content(it)
		if err != nil {
			return err
		}
		packed := compress(data)
		if buf.Len() > 0 && buf.Len()+len(packed) > packTarget {
			if err := flush(); err != nil {
				return err
			}
		}
		entries[it.Hash] = [2]int64{int64(buf.Len()), int64(len(packed))}
		buf.Write(packed)
		pending += it.Size
	}
	return flush()
}

// writePack заливає пакет, а тоді індекс: пакет без індексу невидимий.
func (r *Repo) writePack(ctx context.Context, data []byte, entries map[string][2]int64) error {
	folder, err := r.folder(ctx, "objects/packs", true)
	if err != nil {
		return err
	}
	name := "p-" + HashBytes(data)[:32]
	o, err := r.d.Upload(ctx, folder, name+".pack", "", bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	idx, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if _, err := r.d.Upload(ctx, folder, name+".idx", "", bytes.NewReader(idx), int64(len(idx))); err != nil {
		return err
	}
	r.mu.Lock()
	for h, e := range entries {
		r.packs[h] = packRef{File: o.ID, Off: e[0], Len: e[1]}
	}
	r.mu.Unlock()
	return nil
}

func (r *Repo) uploadBig(ctx context.Context, it Item) error {
	folder, err := r.folder(ctx, "objects/big", true)
	if err != nil {
		return err
	}
	var src io.ReaderAt
	if it.Data != nil {
		src = bytes.NewReader(it.Data)
	} else {
		h, n, err := HashFile(it.Abs)
		if err != nil {
			return err
		}
		if h != it.Hash || n != it.Size {
			return fmt.Errorf("файл %s змінився під час відправлення", it.Path)
		}
		f, err := os.Open(it.Abs)
		if err != nil {
			return err
		}
		defer f.Close()
		src = f
	}
	o, err := r.d.Upload(ctx, folder, it.Hash+".blob", "", src, it.Size)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.big[it.Hash] = o.ID
	r.mu.Unlock()
	return nil
}

// PushRequest — нова копія.
type PushRequest struct {
	CloudID, Kind, Name, Parent string
	Merged                      []string // інші гілки, вміст яких уже є в цій версії
	Device, DeviceName, Build   string
	Meta                        map[string]string
	Selection                   Selection
	Items                       []Item // з порахованими хешами
	Carry                       []File // вже лежать у хмарі й переходять без змін
}

// Push заливає нові об'єкти, потім знімок і лише наприкінці голову пристрою: обірване відправлення
// нічого не ламає.
func (r *Repo) Push(ctx context.Context, q PushRequest, progress Progress) (*Snapshot, error) {
	if err := checkID(q.CloudID); err != nil {
		return nil, err
	}
	missing, total, err := r.Missing(ctx, q.Items)
	if err != nil {
		return nil, err
	}
	if quota, err := r.d.Quota(ctx); err == nil && quota.Free() >= 0 && total > quota.Free() {
		return nil, ErrQuota
	}
	if err := r.upload(ctx, missing, total, progress); err != nil {
		return nil, err
	}
	latest, err := r.Latest(ctx, q.CloudID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s := &Snapshot{V: formatVersion, ID: newSnapshotID(now), Parent: q.Parent, Merged: q.Merged, Line: r.lineOf(ctx, q.CloudID, append([]string{q.Parent}, q.Merged...)),
		Device: q.Device, DeviceName: q.DeviceName, Build: q.Build,
		Generation: 1, At: now, Kind: q.Kind, Name: q.Name, Meta: q.Meta, Selection: q.Selection}
	if latest != nil {
		s.Generation = latest.Generation + 1
	}
	s.Files = append(s.Files, q.Carry...)
	for _, it := range q.Items {
		s.Files = append(s.Files, File{Path: it.Path, Size: it.Size, Hash: it.Hash, Src: it.Src, Mod: it.Mod})
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	dir := buildDir(q.CloudID)
	if err := r.put(ctx, dir+"/snapshots", s.ID+".json.zst", compress(data)); err != nil {
		return nil, err
	}
	head := Head{Snapshot: s.ID, Device: q.Device, DeviceName: q.DeviceName, Build: q.Build, Generation: s.Generation, At: s.At, Line: s.Line}
	if err := r.writeJSON(ctx, dir+"/heads", q.Device+".json", head); err != nil {
		return nil, err
	}
	info := BuildInfo{ID: q.CloudID, Kind: q.Kind, Name: q.Name, Meta: q.Meta, Head: s.ID, At: s.At, DeviceName: q.DeviceName, Size: s.Size(), Stored: s.Stored()}
	return s, r.writeJSON(ctx, dir, "meta.json", info)
}

// CDNClient качає файли з Modrinth і CurseForge; підмінюється в тестах.
var CDNClient = &http.Client{Timeout: 10 * time.Minute}

// Fetch кладе вміст файлу знімка в dest і перевіряє SHA-256, хоч би що сказав сервер.
func (r *Repo) Fetch(ctx context.Context, f File, dest string) error {
	if h, n, err := HashFile(dest); err == nil && h == f.Hash && n == f.Size {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := dest + ".part"
	var err error
	if f.Src != nil {
		err = fetchCDN(ctx, f, part)
	} else {
		err = r.fetchObject(ctx, f, part)
	}
	if err != nil {
		return err
	}
	h, n, err := HashFile(part)
	if err != nil {
		return err
	}
	if h != f.Hash || n != f.Size {
		_ = os.Remove(part)
		return fmt.Errorf("файл %s прийшов пошкодженим", f.Path)
	}
	return os.Rename(part, dest)
}

func fetchCDN(ctx context.Context, f File, part string) error {
	if !f.Src.Valid() {
		return fmt.Errorf("посилання не на CDN: %q", f.Path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.Src.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher")
	resp, err := CDNClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone, http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return fmt.Errorf("%s: %w", f.Path, ErrUnpublished)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("мод %s недоступний на CDN (HTTP %d)", f.Path, resp.StatusCode)
	}
	return writeFrom(part, io.LimitReader(resp.Body, f.Size+1), os.O_TRUNC)
}

func writeFrom(path string, src io.Reader, flag int) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|flag, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func (r *Repo) fetchObject(ctx context.Context, f File, part string) error {
	if err := r.loadIndex(ctx); err != nil {
		return err
	}
	r.mu.Lock()
	ref, inPack := r.packs[f.Hash]
	big := r.big[f.Hash]
	r.mu.Unlock()
	switch {
	case f.Size == 0:
		return writeFrom(part, bytes.NewReader(nil), os.O_TRUNC)
	case inPack:
		rc, err := r.d.Download(ctx, ref.File, ref.Off, ref.Len)
		if err != nil {
			return err
		}
		defer rc.Close()
		raw, err := io.ReadAll(io.LimitReader(rc, ref.Len))
		if err != nil {
			return err
		}
		data, err := decompress(raw, 2*packTarget)
		if err != nil {
			return fmt.Errorf("пакет пошкоджено: %w", err)
		}
		return writeFrom(part, bytes.NewReader(data), os.O_TRUNC)
	case big != "":
		// Докачка: продовжуємо з уже отриманого.
		var have int64
		if st, err := os.Stat(part); err == nil && st.Size() < f.Size {
			have = st.Size()
		}
		flag := os.O_TRUNC
		if have > 0 {
			flag = os.O_APPEND
		}
		rc, err := r.d.Download(ctx, big, have, -1)
		if err != nil {
			return err
		}
		defer rc.Close()
		return writeFrom(part, io.LimitReader(rc, f.Size-have+1), flag)
	}
	return errors.Join(ErrNotFound, fmt.Errorf("вмісту %s немає у хмарі", f.Path))
}
