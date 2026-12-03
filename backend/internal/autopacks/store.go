// Package autopacks зберігає стан двох автозбірок (останній реліз і останній снапшот).
package autopacks

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Kind — вид автозбірки.
type Kind string

const (
	Release  Kind = "release"
	Snapshot Kind = "snapshot"
)

// DefaultName — назва збірки для кожного виду.
func (k Kind) DefaultName() string {
	if k == Snapshot {
		return "auto-snapshot"
	}
	return "auto-vanilla"
}

// Valid каже, чи k — відомий вид.
func (k Kind) Valid() bool { return k == Release || k == Snapshot }

// Kinds — усі види в порядку показу.
var Kinds = []Kind{Release, Snapshot}

// Record — одна автозбірка в autopacks.json.
type Record struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Target  string `json:"target,omitempty"`
}

// File — вміст autopacks.json.
type File struct {
	CreatedOnce bool   `json:"createdOnce"`
	Release     Record `json:"release"`
	Snapshot    Record `json:"snapshot"`
}

// Record повертає запис цього виду.
func (f *File) Record(k Kind) *Record {
	if k == Snapshot {
		return &f.Snapshot
	}
	return &f.Release
}

const (
	checkTTL        = 6 * time.Hour
	checkRetryDelay = 2 * time.Minute
)

// Store читає autopacks.json при першому зверненні й захищає його м'ютексом.
type Store struct {
	path string

	mu   sync.Mutex
	data *File

	checkMu   sync.Mutex
	checkedAt time.Time
	triedAt   time.Time

	refreshMu  sync.Mutex
	refreshing map[string]bool
}

// NewStore створює сховище у файлі path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) loadLocked() *File {
	if s.data != nil {
		return s.data
	}
	d := &File{}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, d)
	}
	s.data = d
	return d
}

// Update викликає fn під замком і зберігає файл, якщо fn повернула nil.
func (s *Store) Update(fn func(f *File) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadLocked()
	if err := fn(d); err != nil {
		return err
	}
	_ = atomicfile.WriteJSONAtomic(s.path, d)
	return nil
}

// Read викликає fn під замком без збереження.
func (s *Store) Read(fn func(f *File)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.loadLocked())
}

// Get повертає копію запису цього виду.
func (s *Store) Get(k Kind) Record {
	var r Record
	s.Read(func(f *File) { r = *f.Record(k) })
	return r
}

// KindOf каже, якій автозбірці належить ID.
func (s *Store) KindOf(packID string) (Kind, bool) {
	if packID == "" {
		return "", false
	}
	var kind Kind
	s.Read(func(f *File) {
		for _, k := range Kinds {
			if f.Record(k).ID == packID {
				kind = k
				return
			}
		}
	})
	return kind, kind != ""
}

// Enabled каже, чи автозбірка цього виду існує й увімкнена.
func (s *Store) Enabled(k Kind) bool {
	r := s.Get(k)
	return r.ID != "" && r.Enabled
}

// DisabledIDs повертає ID автозбірок, які гравець вимкнув.
func (s *Store) DisabledIDs() map[string]bool {
	out := map[string]bool{}
	s.Read(func(f *File) {
		for _, k := range Kinds {
			if r := f.Record(k); r.ID != "" && !r.Enabled {
				out[r.ID] = true
			}
		}
	})
	return out
}

// Forget прибирає запис, чию збірку видалили.
func (s *Store) Forget(packID string) {
	_ = s.Update(func(f *File) error {
		for _, k := range Kinds {
			if f.Record(k).ID == packID {
				*f.Record(k) = Record{}
			}
		}
		return nil
	})
}

// CheckDue каже, чи пора перевіряти версії, і запам'ятовує спробу.
func (s *Store) CheckDue() bool {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	now := time.Now()
	if !s.checkedAt.IsZero() && now.Sub(s.checkedAt) < checkTTL {
		return false
	}
	if !s.triedAt.IsZero() && now.Sub(s.triedAt) < checkRetryDelay {
		return false
	}
	s.triedAt = now
	return true
}

// MarkChecked запам'ятовує вдалу перевірку версій.
func (s *Store) MarkChecked() {
	s.checkMu.Lock()
	s.checkedAt = time.Now()
	s.checkMu.Unlock()
}

// RetryDelay — пауза між спробами перевірки при старті.
const RetryDelay = checkRetryDelay

// BeginRefresh позначає, що файли збірки оновлюються; повертає false, якщо оновлення вже йде.
func (s *Store) BeginRefresh(packID string) bool {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshing[packID] {
		return false
	}
	if s.refreshing == nil {
		s.refreshing = map[string]bool{}
	}
	s.refreshing[packID] = true
	return true
}

// EndRefresh знімає позначку BeginRefresh.
func (s *Store) EndRefresh(packID string) {
	s.refreshMu.Lock()
	delete(s.refreshing, packID)
	s.refreshMu.Unlock()
}

// Refreshing каже, чи зараз оновлюються файли збірки.
func (s *Store) Refreshing(packID string) bool {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	return s.refreshing[packID]
}
