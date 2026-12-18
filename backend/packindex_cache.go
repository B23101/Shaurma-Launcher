package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"shaurma-launcher-backend/internal/crashguard"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/api"
)

const (
	packIndexViewTTL   = 15 * time.Second
	packIndexFirstWait = 4 * time.Second
)

type packIndexDisk struct {
	Key     string               `json:"key"`
	SavedAt time.Time            `json:"savedAt"`
	Entries []api.PackIndexEntry `json:"entries"`
}

var packIdx struct {
	mu       sync.Mutex
	disk     bool
	entries  []api.PackIndexEntry
	have     bool
	key      string
	at       time.Time
	inflight chan struct{}
	// gen — покоління кешу: запит, запущений до скидання (напр. до активації сертифіката), не перезапише новий стан.
	gen int
}

// packIndexKey — відбиток набору акаунтів (ID, відсортовані).
func (a *App) packIndexKey() string {
	var ids []string
	for _, acc := range a.cfg.GetAccounts() {
		ids = append(ids, acc.ID)
	}
	sort.Strings(ids)
	return strings.Join(ids, "|")
}

func (a *App) packIndexDiskPath() string {
	return filepath.Join(a.cfg.Dir(), "packs-index-cache.json")
}

func (a *App) writePackIndexDisk(key string, entries []api.PackIndexEntry) {
	data, err := json.Marshal(packIndexDisk{Key: key, SavedAt: time.Now(), Entries: entries})
	if err != nil {
		return
	}
	dst := a.packIndexDiskPath()
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
	}
}

// invalidatePackCache — замість прямого a.packs.InvalidatePackCache().
func (a *App) invalidatePackCache() {
	packIdx.mu.Lock()
	packIdx.at = time.Time{}
	packIdx.mu.Unlock()
	if a.packs != nil {
		a.packs.InvalidatePackCache()
	}
}

// resetPackIndexAfterAccessChange — доступ змінився (активовано чи відв'язано сертифікат): старий каталог
// і запит, що вже летить без нового доступу, недійсні. Одразу тягнемо свіжий; builds:changed прийде, коли він буде.
func (a *App) resetPackIndexAfterAccessChange() {
	if a.packs == nil {
		return
	}
	a.packs.InvalidatePackCache()
	packIdx.mu.Lock()
	packIdx.gen++
	packIdx.have, packIdx.entries, packIdx.at = false, nil, time.Time{}
	packIdx.inflight = nil
	packIdx.disk = true // дисковий кеш теж зроблений зі старим доступом
	a.startPackIndexRefreshLocked(a.packIndexKey())
	packIdx.mu.Unlock()
}

// packIndexForView — каталог для GetBuilds без блокування на мережі.
func (a *App) packIndexForView() []api.PackIndexEntry {
	if a.packs == nil {
		return nil
	}
	key := a.packIndexKey()

	packIdx.mu.Lock()
	if !packIdx.disk {
		packIdx.disk = true
		if data, err := os.ReadFile(a.packIndexDiskPath()); err == nil {
			var d packIndexDisk
			if json.Unmarshal(data, &d) == nil && d.Key == key && len(d.Entries) > 0 {
				packIdx.entries, packIdx.key, packIdx.have = d.Entries, d.Key, true
			}
		}
	}
	usable := packIdx.have && packIdx.key == key
	if usable {
		out := packIdx.entries
		stale := time.Since(packIdx.at) > packIndexViewTTL
		if stale && packIdx.inflight == nil {
			a.startPackIndexRefreshLocked(key)
		}
		packIdx.mu.Unlock()
		return out
	}
	if packIdx.inflight == nil {
		a.startPackIndexRefreshLocked(key)
	}
	done := packIdx.inflight
	packIdx.mu.Unlock()

	select {
	case <-done:
	case <-time.After(packIndexFirstWait):
	}
	packIdx.mu.Lock()
	defer packIdx.mu.Unlock()
	if packIdx.have && packIdx.key == key {
		return packIdx.entries
	}
	return nil
}

// startPackIndexRefreshLocked запускає фонове оновлення (викликати під packIdx.mu).
func (a *App) startPackIndexRefreshLocked(key string) {
	done := make(chan struct{})
	packIdx.inflight = done
	gen := packIdx.gen
	go func() {
		defer crashguard.Recover("startPackIndexRefreshLocked")
		list, err := a.packs.GetPackIndex()

		packIdx.mu.Lock()
		if gen != packIdx.gen {
			// Кеш скинули, поки цей запит летів: результат зі старим доступом відкидаємо.
			packIdx.mu.Unlock()
			close(done)
			return
		}
		changed := false
		if err == nil {
			changed = !packIdx.have || packIdx.key != key || !reflect.DeepEqual(packIdx.entries, list)
			packIdx.entries, packIdx.key, packIdx.have, packIdx.at = list, key, true, time.Now()
		}
		packIdx.inflight = nil
		packIdx.mu.Unlock()
		close(done)

		if err != nil {
			log.Printf("GetBuilds: GetPackIndex error: %v", err)
			a.emit("packs:index-error", err.Error())
			return
		}
		if changed {
			a.writePackIndexDisk(key, list)
			a.emit("builds:changed", "")
		}
	}()
}
