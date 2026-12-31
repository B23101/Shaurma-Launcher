package cloud

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// grace — свіжі об'єкти не чіпаються: інший пристрій може саме заливати копію.
const grace = 48 * time.Hour

// Retained — які знімки лишати: 10 останніх, по одному на день за 14 днів і на тиждень за 8 тижнів.
func Retained(history []HistoryEntry, now time.Time) map[string]bool {
	sorted := append([]HistoryEntry(nil), history...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].At.After(sorted[j].At) })
	keep := map[string]bool{}
	seen := map[string]bool{}
	for i, h := range sorted {
		if i < 10 {
			keep[h.ID] = true
		}
		age := now.Sub(h.At)
		if day := "d" + h.At.Format("2006-01-02"); age <= 14*24*time.Hour && !seen[day] {
			seen[day], keep[h.ID] = true, true
		}
		y, w := h.At.ISOWeek()
		if week := fmt.Sprintf("w%d-%d", y, w); age <= 8*7*24*time.Hour && !seen[week] {
			seen[week], keep[h.ID] = true, true
		}
	}
	return keep
}

// GC прибирає старі знімки й непотрібні об'єкти. Напівпорожні пакети перепаковуються.
func (r *Repo) GC(ctx context.Context, now time.Time) error {
	builds, err := r.list(ctx, "builds")
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, b := range builds {
		history, err := r.History(ctx, b.Name)
		if err != nil {
			return err
		}
		keep := Retained(history, now)
		// Остання версія кожної гілки та спільний предок двох гілок лишаються завжди: від них рахуються зміни.
		heads, err := r.Heads(ctx, b.Name)
		if err != nil {
			return err
		}
		for i, h := range heads {
			keep[h.Snapshot] = true
			for _, other := range heads[:i] {
				if _, ancestor := Relate(h.Snapshot, h.Line, other.Snapshot, other.Line); ancestor != "" {
					keep[ancestor] = true
				}
			}
		}
		snaps, err := r.list(ctx, buildDir(b.Name)+"/snapshots")
		if err != nil {
			return err
		}
		for _, o := range snaps {
			id, _ := strings.CutSuffix(o.Name, ".json.zst")
			if !keep[id] {
				if err := r.d.Trash(ctx, o.ID); err != nil {
					return err
				}
				continue
			}
			// Нечитаний знімок зупиняє прибирання: інакше можна видалити потрібне.
			s, err := r.Snapshot(ctx, b.Name, id)
			if err != nil {
				return err
			}
			for _, f := range s.Files {
				used[f.Hash] = true
			}
		}
	}
	r.mu.Lock()
	r.loaded = false
	r.mu.Unlock()
	if err := r.loadIndex(ctx); err != nil {
		return err
	}
	old := func(o Object) bool { return now.Sub(o.Modified) > grace }
	bigs, err := r.list(ctx, "objects/big")
	if err != nil {
		return err
	}
	for _, o := range bigs {
		if h, _ := strings.CutSuffix(o.Name, ".blob"); !used[h] && old(o) {
			if err := r.d.Trash(ctx, o.ID); err != nil {
				return err
			}
		}
	}
	packs, err := r.list(ctx, "objects/packs")
	if err != nil {
		return err
	}
	byName := map[string]Object{}
	for _, o := range packs {
		byName[o.Name] = o
	}
	for _, o := range packs {
		base, isPack := strings.CutSuffix(o.Name, ".pack")
		idx, hasIdx := byName[base+".idx"]
		if !isPack || !hasIdx || !old(o) {
			continue
		}
		r.mu.Lock()
		var live []string
		var liveBytes int64
		for h, ref := range r.packs {
			if ref.File == o.ID && used[h] {
				live = append(live, h)
				liveBytes += ref.Len
			}
		}
		r.mu.Unlock()
		if len(live) > 0 && liveBytes*2 >= o.Size {
			continue
		}
		if len(live) > 0 {
			if err := r.repack(ctx, live); err != nil {
				return err
			}
		}
		if err := r.d.Trash(ctx, idx.ID); err != nil {
			return err
		}
		if err := r.d.Trash(ctx, o.ID); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.loaded = false
	r.mu.Unlock()
	r.forgetSnapshots()
	return nil
}

// purgeObjects назавжди видаляє ті об'єкти з dead, на які не посилається жоден знімок у хмарі.
// Свіжі об'єкти й пакети, де є ще потрібні файли, лишаються щотижневому прибиранню.
func (r *Repo) purgeObjects(ctx context.Context, dead map[string]bool, now time.Time) error {
	builds, err := r.list(ctx, "builds")
	if err != nil {
		return err
	}
	for _, b := range builds {
		history, err := r.History(ctx, b.Name)
		if err != nil {
			return err
		}
		for _, h := range history {
			// Нечитаний знімок зупиняє видалення: інакше можна стерти потрібне.
			s, err := r.Snapshot(ctx, b.Name, h.ID)
			if err != nil {
				return err
			}
			for _, f := range s.Files {
				delete(dead, f.Hash)
			}
		}
	}
	r.mu.Lock()
	r.loaded = false
	r.mu.Unlock()
	if err := r.loadIndex(ctx); err != nil {
		return err
	}
	defer func() {
		r.mu.Lock()
		r.loaded = false
		r.mu.Unlock()
	}()
	old := func(o Object) bool { return now.Sub(o.Modified) > grace }
	bigs, err := r.list(ctx, "objects/big")
	if err != nil {
		return err
	}
	for _, o := range bigs {
		if h, _ := strings.CutSuffix(o.Name, ".blob"); dead[h] && old(o) {
			if err := r.d.Delete(ctx, o.ID); err != nil {
				return err
			}
		}
	}
	packs, err := r.list(ctx, "objects/packs")
	if err != nil {
		return err
	}
	byName := map[string]Object{}
	for _, o := range packs {
		byName[o.Name] = o
	}
	for _, o := range packs {
		base, isPack := strings.CutSuffix(o.Name, ".pack")
		idx, hasIdx := byName[base+".idx"]
		if !isPack || !hasIdx || !old(o) {
			continue
		}
		gone, kept := 0, 0
		r.mu.Lock()
		for h, ref := range r.packs {
			if ref.File != o.ID {
				continue
			}
			if dead[h] {
				gone++
			} else {
				kept++
			}
		}
		r.mu.Unlock()
		if gone == 0 || kept > 0 {
			continue
		}
		if err := r.d.Delete(ctx, idx.ID); err != nil {
			return err
		}
		if err := r.d.Delete(ctx, o.ID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) repack(ctx context.Context, hashes []string) error {
	sort.Strings(hashes)
	var buf bytes.Buffer
	entries := map[string][2]int64{}
	for _, h := range hashes {
		r.mu.Lock()
		ref := r.packs[h]
		r.mu.Unlock()
		rc, err := r.d.Download(ctx, ref.File, ref.Off, ref.Len)
		if err != nil {
			return err
		}
		start := int64(buf.Len())
		_, err = io.Copy(&buf, io.LimitReader(rc, ref.Len))
		_ = rc.Close()
		if err != nil {
			return err
		}
		entries[h] = [2]int64{start, int64(buf.Len()) - start}
	}
	return r.writePack(ctx, buf.Bytes(), entries)
}
