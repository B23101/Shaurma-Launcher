package sync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Stage — стадія встановлення/оновлення збірки.
type Stage string

const (
	StageNone            Stage = ""
	StageManifestFetched Stage = "manifest_fetched"
	StageDownloading     Stage = "downloading"
	StageExtracting      Stage = "extracting"
	StageFinalizing      Stage = "finalizing"
	StageComplete        Stage = "complete"
)

// FileRecord — локальний запис про один файл збірки.
type FileRecord struct {
	Path      string            `json:"path"`
	LocalPath string            `json:"localPath,omitempty"`
	SHA       string            `json:"sha"`
	UpdatedAt string            `json:"updatedAt"`
	Entries   map[string]uint32 `json:"entries,omitempty"`
}

// InstallState — персистентний стан однієї встановленої/встановлюваної збірки.
type InstallState struct {
	PackID              string                `json:"packId"`
	Stage               Stage                 `json:"stage"`
	ManifestUpdatedAt   string                `json:"manifestUpdatedAt"`
	ManifestContentHash string                `json:"manifestContentHash"`
	Files               map[string]FileRecord `json:"files"`
	InstalledOnMissing  map[string]bool       `json:"installedOnMissing"`
	UpdatedAt           time.Time             `json:"updatedAt"`
}

// install-state/<packID>.json у dataDir (temp+rename для атомарності).
type StateStore struct {
	mu      sync.Mutex
	dir     string
	dataDir string
}

func NewStateStore(dataDir string) *StateStore {
	dir := filepath.Join(dataDir, "install-state")
	os.MkdirAll(dir, 0755)
	return &StateStore{dir: dir, dataDir: dataDir}
}

// DataDir повертає корінь папки даних лаунчера (той самий dataDir, що передали в NewStateStore).
func (s *StateStore) DataDir() string { return s.dataDir }

func (s *StateStore) path(packID string) string {
	return filepath.Join(s.dir, packID+".json")
}

// Load читає стан збірки зі сховища.
func (s *StateStore) Load(packID string) *InstallState {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(packID))
	if err != nil {
		return &InstallState{
			PackID:             packID,
			Stage:              StageNone,
			Files:              map[string]FileRecord{},
			InstalledOnMissing: map[string]bool{},
		}
	}
	return parseInstallState(packID, data)
}

func parseInstallState(packID string, data []byte) *InstallState {
	var st InstallState
	if json.Unmarshal(data, &st) != nil {
		return &InstallState{
			PackID:             packID,
			Stage:              StageNone,
			Files:              map[string]FileRecord{},
			InstalledOnMissing: map[string]bool{},
		}
	}
	if st.Files == nil {
		st.Files = map[string]FileRecord{}
	}
	if st.InstalledOnMissing == nil {
		st.InstalledOnMissing = map[string]bool{}
	}
	return &st
}

// Delete видаляє збережений стан збірки (ануінстал).
func (s *StateStore) Delete(packID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(s.path(packID))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Save записує стан у сховище (SQLite — UPSERT рядка; файловий фолбек — атомарний temp+rename).
func (s *StateStore) Save(st *InstallState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	final := s.path(st.PackID)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

// NeedsRecovery — чи обірвалося встановлення на півдорозі.
func (st *InstallState) NeedsRecovery() bool {
	return st.Stage != StageNone && st.Stage != StageComplete
}

// CleanupOrphaned видаляє install-state файли для збірок, яких немає в activePackIDs (видалені/фантомні збірки).
func (s *StateStore) CleanupOrphaned(activePackIDs func() map[string]bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0
	}
	active := activePackIDs()
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		packID := strings.TrimSuffix(e.Name(), ".json")
		if !active[packID] {
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
			removed++
		}
	}
	return removed
}

// KnownPaths — усі файли, які поставила збірка (відносно теки гри, нижній регістр, прямі слеші),
// і корені тек-архівів, у межах яких відомий повний вміст.
func (s *InstallState) KnownPaths() (files map[string]bool, archiveRoots []string) {
	files = map[string]bool{}
	if s == nil {
		return files, nil
	}
	for _, rec := range s.Files {
		lp := strings.Trim(strings.ReplaceAll(rec.LocalPath, `\`, "/"), "/")
		if lp == "" {
			continue
		}
		if rec.Entries == nil {
			files[strings.ToLower(lp)] = true
			continue
		}
		archiveRoots = append(archiveRoots, lp)
		for e := range rec.Entries {
			files[strings.ToLower(lp+"/"+strings.Trim(e, "/"))] = true
		}
	}
	return files, archiveRoots
}
