// Пакет builds — архітектурне ядро керування збірками лаунчера.
package builds

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Kind — тип збірки.
type Kind string

const (
	KindShaurma Kind = "shaurma"
	KindCustom  Kind = "custom"
)

// Status — стан збірки для поточного акаунта.
type Status string

const (
	StatusNotInstalled Status = "not-installed"
	StatusNeedsUpdate  Status = "needs-update"
	StatusReady        Status = "ready"
	StatusDownloading  Status = "downloading"
	StatusUpdating     Status = "updating"
	StatusRunning      Status = "running"
	StatusError        Status = "error"
)

// Progress — прогрес завантаження/оновлення збірки (для sidebar і тайлів).
type Progress struct {
	Percent     int    `json:"percent"`
	BytesDone   int64  `json:"bytesDone"`
	BytesTotal  int64  `json:"bytesTotal"`
	FilesDone   int    `json:"filesDone"`
	FilesTotal  int    `json:"filesTotal"`
	CurrentFile string `json:"currentFile"`
	SpeedBPS    int64  `json:"speedBps"`
	Mode        string `json:"mode,omitempty"`
	Stage       string `json:"stage,omitempty"`
	NoInternet  bool   `json:"noInternet,omitempty"`
}

// Build — уніфікований опис збірки.
type Build struct {
	ID              string   `json:"id"`
	Kind            Kind     `json:"kind"`
	Name            string   `json:"name"`
	Description     string   `json:"description,omitempty"`
	MCVersion       string   `json:"mcVersion"`
	Loader          string   `json:"loaderType"`
	LoaderVersion   string   `json:"loaderVersion"`
	IconURL         string   `json:"iconUrl,omitempty"`
	BackgroundURL   string   `json:"backgroundUrl,omitempty"`
	Icon            string   `json:"icon,omitempty"`
	Color           string   `json:"color,omitempty"`
	Version         string   `json:"version,omitempty"`
	Source          string   `json:"source,omitempty"`
	SourceProjectID string   `json:"sourceProjectId,omitempty"`
	SourceVersionID string   `json:"sourceVersionId,omitempty"`
	ServerIP        string   `json:"serverIp,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	FolderID        string   `json:"folderId,omitempty"`
	FolderName      string   `json:"folderName,omitempty"`
	FolderColor     string   `json:"folderColor,omitempty"`
	FolderOrder     int      `json:"folderOrder,omitempty"`
	FolderPosition  int      `json:"folderPosition,omitempty"`
	// Group — ID головної збірки для учасників мультизбірки.
	Group        string `json:"group,omitempty"`
	VariantLabel string `json:"variantLabel,omitempty"`
	VariantCount int    `json:"variantCount,omitempty"` // лише в головної
	// OriginName і OriginVariant — якою збіркою та яким її варіантом була самостійна збірка.
	OriginName    string `json:"originName,omitempty"`
	OriginVariant string `json:"originVariant,omitempty"`
	InSidebar     bool   `json:"inSidebar,omitempty"` // варіант, який гравець показує в бічній панелі
}

// RunningAccount — акаунт, на якому збірка зараз запущена (для голів акаунтів у sidebar/картці/сторінці збірки).
type RunningAccount struct {
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
}

// View — стан збірки для поточного (активного) акаунта.
type View struct {
	Build       Build            `json:"build"`
	Status      Status           `json:"status"`
	Installed   bool             `json:"installed"`
	Progress    *Progress        `json:"progress,omitempty"`
	RunningOn   []RunningAccount `json:"runningOn,omitempty"`
	StartedAtMs int64            `json:"startedAtMs,omitempty"`
	Error       string           `json:"error,omitempty"`
}

// Entry — запис реєстру встановленої збірки.
type Entry struct {
	ID               string    `json:"id"`
	Kind             Kind      `json:"kind"`
	InstalledVersion string    `json:"installedVersion"`
	InstalledAt      time.Time `json:"installedAt"`
}

// Registry — персистентний реєстр встановлених збірок.
type Registry struct {
	mu       sync.Mutex
	path     string
	db       bool
	loadDB   func() ([]Entry, error)
	saveDB   func([]Entry) error
	removeDB func(id string) error
	entries  map[string]Entry
}

// NewRegistry створює реєстр із вказаним шляхом до builds.json.
func NewRegistry(path string) *Registry {
	return &Registry{path: path, entries: map[string]Entry{}}
}

// SetDBHooks підключає SQLite-бекенд (викликається App з main-пакета).
func (r *Registry) SetDBHooks(loadDB func() ([]Entry, error), saveDB func([]Entry) error, removeDB func(id string) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.db = true
	r.loadDB = loadDB
	r.saveDB = saveDB
	r.removeDB = removeDB
}

// Load читає реєстр зі сховища.
func (r *Registry) Load() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db && r.loadDB != nil {
		entries, err := r.loadDB()
		if err != nil {
			return
		}
		r.entries = make(map[string]Entry, len(entries))
		for _, e := range entries {
			r.entries[e.ID] = e
		}
		return
	}
	data, err := os.ReadFile(r.path)
	if err != nil {
		return
	}
	var list []Entry
	if json.Unmarshal(data, &list) != nil {
		return
	}
	r.entries = make(map[string]Entry, len(list))
	for _, e := range list {
		r.entries[e.ID] = e
	}
}

// SetInstalled записує/оновлює запис встановленої збірки і зберігає на диск.
func (r *Registry) SetInstalled(id string, kind Kind, version string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = map[string]Entry{}
	}
	r.entries[id] = Entry{ID: id, Kind: kind, InstalledVersion: version, InstalledAt: time.Now()}
	r.saveLocked()
}

// Get повертає запис збірки.
func (r *Registry) Get(id string) (Entry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	return e, ok
}

// Remove видаляє запис збірки.
func (r *Registry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, id)
	if r.db && r.removeDB != nil {
		_ = r.removeDB(id)
		return
	}
	r.saveLocked()
}

// saveLocked пише реєстр у сховище.
func (r *Registry) saveLocked() {
	list := make([]Entry, 0, len(r.entries))
	for _, e := range r.entries {
		list = append(list, e)
	}
	if r.db && r.saveDB != nil {
		_ = r.saveDB(list)
		return
	}
	_ = atomicfile.WriteJSONAtomic(r.path, list)
}

// ComputeFileStatus обчислює стан файлів збірки.
func ComputeFileStatus(installed bool, installedVersion, remoteVersion string) Status {
	if !installed {
		return StatusNotInstalled
	}
	if remoteVersion != "" && installedVersion != remoteVersion {
		return StatusNeedsUpdate
	}
	return StatusReady
}

// Exists повертає true якщо збірка з таким ID зареєстрована.
func (r *Registry) Exists(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.entries[id]
	return ok
}

// AllIDs повертає зріз всіх зареєстрованих ID.
func (r *Registry) AllIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	return ids
}

// RenameID перейменовує запис реєстру з oldID → newID.
func (r *Registry) RenameID(oldID, newID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[oldID]
	if !ok {
		return
	}
	e.ID = newID
	delete(r.entries, oldID)
	r.entries[newID] = e
	r.saveLocked()
}
