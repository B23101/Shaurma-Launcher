package cloud

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const (
	fetchWorkers = 6
	fetchGap     = 256 << 10 // ближчі шматки пакета читаються одним запитом
	fetchChunk   = 16 << 20
)

// Want — файл версії та місце, куди його покласти.
type Want struct {
	File File
	Dest string
}

type packSpan struct {
	pack     string
	from, to int64
	parts    []packPart
}

type packPart struct {
	want Want
	ref  packRef
}

// FetchAll завантажує файли кількома потоками. Дрібні файли з одного пакета читаються спільним запитом, а не
// кожен окремо. Повертає файли, які автор прибрав із каталогу: решту це не зупиняє.
func (r *Repo) FetchAll(ctx context.Context, list []Want, progress func(int64)) (lost []File, err error) {
	if err := r.loadIndex(ctx); err != nil {
		return nil, err
	}
	var spans []packSpan
	var single []Want
	byDest := map[string]bool{}
	var parts []packPart
	r.mu.Lock()
	for _, w := range list {
		if byDest[w.Dest] {
			continue
		}
		byDest[w.Dest] = true
		if ref, ok := r.packs[w.File.Hash]; ok && w.File.Src == nil && w.File.Size > 0 {
			parts = append(parts, packPart{w, ref})
		} else {
			single = append(single, w)
		}
	}
	r.mu.Unlock()
	slices.SortStableFunc(parts, func(a, b packPart) int {
		return cmp.Or(cmp.Compare(a.ref.File, b.ref.File), cmp.Compare(a.ref.Off, b.ref.Off))
	})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	done := func(n int64) {
		mu.Lock()
		defer mu.Unlock()
		if progress != nil {
			progress(n)
		}
	}
	for _, p := range parts {
		// Уже скачане до обриву вдруге не запитується.
		if h, n, err := HashFile(p.want.Dest); err == nil && h == p.want.File.Hash && n == p.want.File.Size {
			done(n)
			continue
		}
		end := p.ref.Off + p.ref.Len
		if n := len(spans); n > 0 {
			if s := &spans[n-1]; s.pack == p.ref.File && p.ref.Off <= s.to+fetchGap && end-s.from <= fetchChunk {
				s.to, s.parts = max(s.to, end), append(s.parts, p)
				continue
			}
		}
		spans = append(spans, packSpan{pack: p.ref.File, from: p.ref.Off, to: end, parts: []packPart{p}})
	}

	jobs := make(chan func() error)
	var wg sync.WaitGroup
	for range fetchWorkers {
		wg.Go(func() {
			for job := range jobs {
				if ctx.Err() != nil {
					continue
				}
				if jerr := job(); jerr != nil {
					mu.Lock()
					if err == nil {
						err = jerr
					}
					mu.Unlock()
					cancel()
				}
			}
		})
	}
	for _, s := range spans {
		jobs <- func() error { return r.fetchSpan(ctx, s, done) }
	}
	for _, w := range single {
		jobs <- func() error {
			err := r.Fetch(ctx, w.File, w.Dest)
			if errors.Is(err, ErrUnpublished) {
				mu.Lock()
				lost = append(lost, w.File)
				mu.Unlock()
				err = nil
			}
			if err == nil {
				done(w.File.Size)
			}
			return err
		}
	}
	close(jobs)
	wg.Wait()
	if err == nil {
		err = context.Cause(ctx)
	}
	return lost, err
}

func (r *Repo) fetchSpan(ctx context.Context, s packSpan, done func(int64)) error {
	rc, err := r.d.Download(ctx, s.pack, s.from, s.to-s.from)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(rc, s.to-s.from))
	_ = rc.Close()
	if err != nil {
		return err
	}
	for _, p := range s.parts {
		from := p.ref.Off - s.from
		if from < 0 || p.ref.Len < 0 || from+p.ref.Len > int64(len(raw)) {
			return fmt.Errorf("пакет пошкоджено: %s", p.want.File.Path)
		}
		data, err := decompress(raw[from:from+p.ref.Len], 2*packTarget)
		if err != nil {
			return fmt.Errorf("пакет пошкоджено: %w", err)
		}
		if int64(len(data)) != p.want.File.Size || HashBytes(data) != p.want.File.Hash {
			return fmt.Errorf("файл %s прийшов пошкодженим", p.want.File.Path)
		}
		if err := os.MkdirAll(filepath.Dir(p.want.Dest), 0o755); err != nil {
			return err
		}
		part := p.want.Dest + ".part"
		if err := os.WriteFile(part, data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(part, p.want.Dest); err != nil {
			return err
		}
		done(p.want.File.Size)
	}
	return nil
}

// Content — вміст файлу версії в пам'яті; для порівняння та злиття текстів.
func (r *Repo) Content(ctx context.Context, f File, dir string) ([]byte, error) {
	dest := filepath.Join(dir, f.Hash)
	if err := r.Fetch(ctx, f, dest); err != nil {
		return nil, err
	}
	defer os.Remove(dest)
	return os.ReadFile(dest)
}

// Has — чи лежить вміст із таким хешем у хмарі.
func (r *Repo) Has(ctx context.Context, hash string) bool {
	return hash != "" && r.loadIndex(ctx) == nil && r.has(hash)
}
