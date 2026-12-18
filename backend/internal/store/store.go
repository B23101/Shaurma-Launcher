// Package store — JSON-сховище даних лаунчера.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/shaurmaid"
)

// FileName — ім'я головного JSON-файлу даних (поруч із DLL).
const FileName = "shaurma.json"

// InstanceFileName — ім'я per-instance конфігу.
const InstanceFileName = "instance.json"

// LayoutFileName — файл сортування sidebar (поруч із installations).
const LayoutFileName = ".build-layout.json"

// UIStateFileName — файл «останнього вікна».
const UIStateFileName = ".ui-state.json"

const BookmarksFileName = ".bookmarks.json"

const SearchHistoryFileName = ".search-history.json"

// BackupSuffix — суфікс резервної копії.
const BackupSuffix = ".bak"

// BackupMaxAge — максимальний вік резервної копії (12 годин).
const BackupMaxAge = 12 * time.Hour

// DBHealth — стан здоров'я при відкритті.
type DBHealth struct {
	RestoredFromBackup  bool   `json:"restoredFromBackup"`
	BackupAt            string `json:"backupAt"`
	ErasedIntentionally bool   `json:"erasedIntentionally"`
	ErasedAt            string `json:"erasedAt"`
	MigratedFromDB      bool   `json:"migratedFromDB"`
}

// globalData — структура shaurma.json (всі дані лаунчера).
type globalData struct {
	Settings          string                  `json:"settings,omitempty"`
	MinecraftDefaults string                  `json:"minecraftDefaults,omitempty"`
	Accounts          []model.Account         `json:"accounts,omitempty"`
	Playtime          map[string]int64        `json:"playtime,omitempty"`
	PlaytimeSessions  []PlaytimeSession       `json:"playtimeSessions,omitempty"`
	SetupProgress     *model.SetupProgress    `json:"setupProgress,omitempty"`
	Meta              map[string]string       `json:"meta,omitempty"`
	BuildsRegistry    []RegistryEntry         `json:"buildsRegistry,omitempty"`
	GalleryMeta       []GalleryMetaEntry      `json:"galleryMeta,omitempty"`
	Shortcuts         map[string]string       `json:"shortcuts,omitempty"`
	AICache           map[string]aiCacheEntry `json:"aiCache,omitempty"`
	WardrobePresets   map[string]string       `json:"wardrobePresets,omitempty"`
	ExportSettings    map[string]string       `json:"exportSettings,omitempty"`
	DuplicateSettings map[string]string       `json:"duplicateSettings,omitempty"`
}

// BuildLayout — порядок збірок у sidebar (окремий файл).
type BuildLayout struct {
	PackOrder     []string             `json:"packOrder,omitempty"`
	PackPinned    []string             `json:"packPinned,omitempty"`
	PackFolders   []model.PackFolder   `json:"packFolders,omitempty"`
	ServerFolders []model.ServerFolder `json:"serverFolders,omitempty"`
	OpenFolders   []string             `json:"openFolders,omitempty"`
}

// UIState — «останнє вікно».
type UIState struct {
	Page        string                 `json:"page,omitempty"`
	InstanceTab string                 `json:"instanceTab,omitempty"`
	SettingsTab string                 `json:"settingsTab,omitempty"`
	OpenPackID  string                 `json:"openPackId,omitempty"`
	LastPacks   []string               `json:"lastPacks,omitempty"`
	Pages       map[string]float64     `json:"pages,omitempty"`
	Packs       map[string]PackUIState `json:"packs,omitempty"`
}

// PackUIState — стан UI сторінки однієї збірки.
type PackUIState struct {
	Tab     string             `json:"tab,omitempty"`
	Scroll  float64            `json:"scroll,omitempty"`
	Scrolls map[string]float64 `json:"scrolls,omitempty"`
}

// Bookmark — один збережений проєкт браузера контенту.
type Bookmark struct {
	Source        string    `json:"source"`
	ProjectID     string    `json:"projectId"`
	ProjectType   string    `json:"projectType"`
	Name          string    `json:"name"`
	IconURL       string    `json:"iconUrl,omitempty"`
	Author        string    `json:"author,omitempty"`
	CollectionID  string    `json:"collectionId,omitempty"`
	VersionID     string    `json:"versionId,omitempty"`
	VersionNumber string    `json:"versionNumber,omitempty"`
	AddedAt       time.Time `json:"addedAt"`
}

// Collection — груповий набір контенту ("тег-архів").
type Collection struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Icon        string    `json:"icon,omitempty"`
	Color       string    `json:"color,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// BookmarksData — вміст .bookmarks.json.
type BookmarksData struct {
	Bookmarks   []Bookmark   `json:"bookmarks,omitempty"`
	Collections []Collection `json:"collections,omitempty"`
}

type SearchHistoryEntry struct {
	Query       string    `json:"query"`
	ProjectType string    `json:"projectType"`
	ResultCount int       `json:"resultCount"`
	SearchedAt  time.Time `json:"searchedAt"`
}

// SearchHistoryData — вміст .search-history.json.
type SearchHistoryData struct {
	Entries []SearchHistoryEntry `json:"entries,omitempty"`
}

type PlaytimeSession struct {
	InstanceID  string    `json:"instanceId"`
	AccountID   string    `json:"accountId"`
	AccountName string    `json:"accountName"`
	StartedAt   time.Time `json:"startedAt"`
	Seconds     int64     `json:"seconds"`
	Sessions    int64     `json:"sessions,omitempty"`
}

type aiCacheEntry struct {
	CacheKey  string    `json:"cacheKey"`
	Kind      string    `json:"kind"`
	Data      string    `json:"data"`
	CreatedAt time.Time `json:"createdAt"`
}

type RegistryEntry struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	InstalledVersion string `json:"installedVersion"`
	InstalledAt      int64  `json:"installedAt"`
}

type AICacheEntry struct {
	CacheKey  string
	Kind      string
	Data      string
	CreatedAt time.Time
}

type GalleryMetaEntry struct {
	PackID   string
	FileName string
	Data     string
}

type Store struct {
	mu                  sync.Mutex
	globalPath          string
	instancesDir        string
	shaurmaInstancesDir string
	health              DBHealth
	data                globalData
	knownShaurmaIDs     map[string]bool
	sealer              *shaurmaid.Sealer
	kept                map[string]keptTokens
	keptSettings        map[string]string
}

// SetShaurmaInstancesDir підключає другу теку збірок (офіційні Shaurma, config.Manager.ShaurmaPacksDir()).
func (s *Store) SetShaurmaInstancesDir(dir string) {
	s.mu.Lock()
	s.shaurmaInstancesDir = dir
	s.mu.Unlock()
}

// resolveInstanceDir повертає теку (не файл), у якій ЦЯ конкретна збірка фізично зберігає instance.json.
func (s *Store) resolveInstanceDir(id string) string {
	if s.shaurmaInstancesDir != "" {
		shaurmaPath := filepath.Join(s.shaurmaInstancesDir, id)
		if _, err := os.Stat(shaurmaPath); err == nil {
			return s.shaurmaInstancesDir
		}
		if s.knownShaurmaIDs[id] {
			return s.shaurmaInstancesDir
		}
	}
	return s.instancesDir
}

// Open відкриває JSON-сховище.
func Open(dir, instancesDir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	s := &Store{
		globalPath:   filepath.Join(dir, FileName),
		instancesDir: instancesDir,
		data:         globalData{},
	}
	s.loadFromDisk()
	s.initAccountSecrets(dir)
	s.knownShaurmaIDs = make(map[string]bool)
	for _, e := range s.data.BuildsRegistry {
		if e.Kind == "shaurma" {
			s.knownShaurmaIDs[e.ID] = true
		}
	}
	return s, nil
}

func (s *Store) Close() error                { return nil }
func (s *Store) Path() string                { return s.globalPath }
func (s *Store) Health() DBHealth            { return s.health }
func (s *Store) SchemaVersion() (int, error) { return 1, nil }
func (s *Store) SetInstancesDir(dir string)  { s.instancesDir = dir }

func (s *Store) loadFromDisk() {
	raw, err := os.ReadFile(s.globalPath)
	if err != nil {
		return
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		bakPath := s.globalPath + BackupSuffix
		if raw2, rerr := os.ReadFile(bakPath); rerr == nil {
			var testData globalData
			if json.Unmarshal(raw2, &testData) == nil && !s.isEmptyData(testData) {
				s.data = testData
				_ = os.WriteFile(s.globalPath, raw2, 0644)
				s.health.RestoredFromBackup = true
				s.health.BackupAt = time.Now().UTC().Format(time.RFC3339)
				log.Printf("store: відновлено з резервної копії (%s)", bakPath)
			}
		}
	}
	if v, ok := s.data.Meta["db_erased"]; ok && v != "" {
		s.health.ErasedIntentionally = true
		s.health.ErasedAt = v
	}
}

// isEmptyData перевіряє, чи дані порожні/дефолтні (не варто бекапити).
func (s *Store) isEmptyData(d globalData) bool {
	return d.Settings == "" &&
		d.MinecraftDefaults == "" &&
		len(d.Accounts) == 0 &&
		len(d.Playtime) == 0 &&
		len(d.PlaytimeSessions) == 0 &&
		len(d.BuildsRegistry) == 0 &&
		len(d.WardrobePresets) == 0
}

// marshalGlobal серіалізує дані для запису на диск: токени акаунтів — зашифровані.
func (s *Store) marshalGlobal() ([]byte, error) {
	d := s.data
	d.Accounts = s.accountsForDisk()
	d.Settings = s.settingsForDisk()
	return json.Marshal(d)
}

// saveGlobal атомарно записує shaurma.json.
func (s *Store) saveGlobal() error {
	if !s.isEmptyData(s.data) {
		s.backupBeforeWrite()
	}

	data, err := s.marshalGlobal()
	if err != nil {
		return fmt.Errorf("store: marshal: %w", err)
	}

	tmpPath := s.globalPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("store: write tmp: %w", err)
	}
	if err := os.Rename(tmpPath, s.globalPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("store: rename: %w", err)
	}

	bakPath := s.globalPath + BackupSuffix
	if _, err := os.Stat(bakPath); err != nil {
		tmpBak := bakPath + ".tmp"
		if err := os.WriteFile(tmpBak, data, 0644); err == nil {
			os.Rename(tmpBak, bakPath)
		}
	}

	return nil
}

var clearableInstanceKeys = []string{"skinPresetId", "skinRestoreOnExit", "fullscreenOverride", "skinSystemOverride", "contentInstallChannel"}

// saveInstanceConfig атомарно записує instance.json у теці збірки.
func (s *Store) saveInstanceConfig(cfg model.InstanceConfig) error {
	baseDir := s.resolveInstanceDir(cfg.ID)
	if baseDir == "" {
		return nil
	}
	dir := filepath.Join(baseDir, cfg.ID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("store: mkdir %s: %w", dir, err)
	}
	path := filepath.Join(dir, InstanceFileName)

	existing := make(map[string]json.RawMessage)
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &existing)
	}

	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	cfgMap := make(map[string]json.RawMessage)
	if err := json.Unmarshal(cfgBytes, &cfgMap); err != nil {
		return err
	}
	for k, v := range cfgMap {
		if k == "playtimeSessions" || k == "playtimeRollups" {
			continue
		}
		existing[k] = v
	}
	for _, k := range clearableInstanceKeys {
		if _, present := cfgMap[k]; !present {
			delete(existing, k)
		}
	}
	for k, v := range existing {
		if string(v) == "null" {
			delete(existing, k)
		}
	}

	data, _ := json.MarshalIndent(existing, "", "  ")
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// WriteInstanceOverlay записує поля cfg поверх наявного instance.json, не чіпаючи решти ключів.
// Той самий файл зберігає і опис збірки (custompack.Pack: іконка, джерело, розташування тощо),
// якого немає в InstanceConfig, тому переписувати файл самою лише структурою не можна.
func WriteInstanceOverlay(path string, cfg model.InstanceConfig) error {
	existing := make(map[string]json.RawMessage)
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &existing)
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	cfgMap := make(map[string]json.RawMessage)
	if err := json.Unmarshal(cfgBytes, &cfgMap); err != nil {
		return err
	}
	for k, v := range cfgMap {
		if k == "playtimeSessions" || k == "playtimeRollups" || string(v) == "null" {
			continue
		}
		existing[k] = v
	}
	data, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// deleteInstanceConfig видаляє override-поля з instance.json теки збірки.
func (s *Store) deleteInstanceConfig(id string) error {
	baseDir := s.resolveInstanceDir(id)
	if baseDir == "" {
		return nil
	}
	path := filepath.Join(baseDir, id, InstanceFileName)
	return os.Remove(path)
}

// loadInstanceConfigs сканує обидві теки збірок (custom + shaurma, якщо SetShaurmaInstancesDir викликано).
func (s *Store) loadInstanceConfigs() (map[string]model.InstanceConfig, error) {
	out := map[string]model.InstanceConfig{}
	scanDir := func(dir string) {
		if dir == "" {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			id := e.Name()
			path := filepath.Join(dir, id, InstanceFileName)
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var cfg model.InstanceConfig
			if err := json.Unmarshal(raw, &cfg); err != nil {
				continue
			}
			if cfg.ID == "" {
				cfg.ID = id
			}
			out[id] = cfg
		}
	}
	scanDir(s.instancesDir)
	scanDir(s.shaurmaInstancesDir)
	return out, nil
}

func (s *Store) BackupNow() {
	if s.isEmptyData(s.data) {
		return
	}
	raw, err := os.ReadFile(s.globalPath)
	if err != nil {
		return
	}
	bakPath := s.globalPath + BackupSuffix
	tmpBak := bakPath + ".tmp"
	if err := os.WriteFile(tmpBak, raw, 0644); err == nil {
		os.Rename(tmpBak, bakPath)
	}
}

func (s *Store) backupBeforeWrite() {
	bakPath := s.globalPath + BackupSuffix
	if info, err := os.Stat(bakPath); err == nil && time.Since(info.ModTime()) <= BackupMaxAge {
		return
	}
	raw, err := os.ReadFile(s.globalPath)
	if err != nil {
		return
	}
	tmpBak := bakPath + ".tmp"
	if err := os.WriteFile(tmpBak, raw, 0644); err != nil {
		return
	}
	os.Rename(tmpBak, bakPath)
}

func (s *Store) MarkDBErased() error {
	return s.SetMeta("db_erased", time.Now().UTC().Format(time.RFC3339))
}

func (s *Store) GetSettingsRaw() (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Settings == "" {
		return "", false, nil
	}
	return s.data.Settings, true, nil
}

func (s *Store) SaveSettingsRaw(value string) error {
	s.mu.Lock()
	s.data.Settings = value
	err := s.saveGlobal()
	s.mu.Unlock()
	return err
}

func (s *Store) GetMinecraftDefaultsRaw() (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.MinecraftDefaults == "" {
		return "", false, nil
	}
	return s.data.MinecraftDefaults, true, nil
}

func (s *Store) SaveMinecraftDefaultsRaw(value string) error {
	s.mu.Lock()
	s.data.MinecraftDefaults = value
	err := s.saveGlobal()
	s.mu.Unlock()
	return err
}

func (s *Store) LoadAccounts() ([]model.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Account, len(s.data.Accounts))
	copy(out, s.data.Accounts)
	return out, nil
}

func (s *Store) SaveAccounts(accounts []model.Account) error {
	s.mu.Lock()
	s.data.Accounts = accounts
	err := s.saveGlobal()
	s.mu.Unlock()
	return err
}

func (s *Store) LoadPlaytime() (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int64)
	if s.instancesDir != "" {
		entries, err := os.ReadDir(s.instancesDir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				path := filepath.Join(s.instancesDir, e.Name(), InstanceFileName)
				raw, err := os.ReadFile(path)
				if err != nil {
					continue
				}
				var cfg model.InstanceConfig
				if json.Unmarshal(raw, &cfg) == nil && cfg.PlaytimeSeconds > 0 {
					out[cfg.ID] = cfg.PlaytimeSeconds
				}
			}
		}
	}
	for k, v := range s.data.Playtime {
		if _, exists := out[k]; !exists && v > 0 {
			out[k] = v
		}
	}
	return out, nil
}

func (s *Store) AddPlaytime(instanceID string, seconds int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if instanceID == "" {
		return nil
	}
	if s.instancesDir == "" {
		if s.data.Playtime == nil {
			s.data.Playtime = map[string]int64{}
		}
		s.data.Playtime[instanceID] += seconds
		return s.saveGlobal()
	}
	dir := filepath.Join(s.instancesDir, instanceID)
	path := filepath.Join(dir, InstanceFileName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("store: mkdir %s: %w", dir, err)
	}
	var cfg model.InstanceConfig
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.ID == "" {
		cfg.ID = instanceID
	}
	cfg.PlaytimeSeconds += seconds
	return WriteInstanceOverlay(path, cfg)
}

func (s *Store) RenamePlaytime(oldID, newID string) error {
	if oldID == newID || oldID == "" || newID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.instancesDir != "" {
		oldPath := filepath.Join(s.instancesDir, oldID, InstanceFileName)
		var oldCfg model.InstanceConfig
		if raw, err := os.ReadFile(oldPath); err == nil {
			_ = json.Unmarshal(raw, &oldCfg)
		}
		if oldCfg.PlaytimeSeconds > 0 {
			newPath := filepath.Join(s.instancesDir, newID, InstanceFileName)
			var newCfg model.InstanceConfig
			if raw, err := os.ReadFile(newPath); err == nil {
				_ = json.Unmarshal(raw, &newCfg)
			}
			if newCfg.ID == "" {
				newCfg.ID = newID
			}
			newCfg.PlaytimeSeconds += oldCfg.PlaytimeSeconds
			_ = os.MkdirAll(filepath.Dir(newPath), 0755)
			_ = WriteInstanceOverlay(newPath, newCfg)
		}
	}
	return nil
}

// AddPlaytimeSession дописує одну сесію в playtimeSessions відповідного instance.json.
func (s *Store) AddPlaytimeSession(instanceID, accountID, accountName string, seconds int64, startedAt time.Time) error {
	s.mu.Lock()
	err := s.appendPlaytimeSessionToInstance(instanceID, PlaytimeSessionEntry{
		AccountID:   accountID,
		AccountName: accountName,
		StartedAt:   startedAt,
		Seconds:     seconds,
	})
	s.mu.Unlock()
	return err
}

// appendPlaytimeSessionToInstance читає instance.json збірки, дописує сесію в playtimeSessions і пише назад.
func (s *Store) appendPlaytimeSessionToInstance(instanceID string, entry PlaytimeSessionEntry) error {
	baseDir := s.resolveInstanceDir(instanceID)
	if baseDir == "" {
		return nil
	}
	dir := filepath.Join(baseDir, instanceID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("store: mkdir %s: %w", dir, err)
	}
	path := filepath.Join(dir, InstanceFileName)

	existing := make(map[string]json.RawMessage)
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &existing)
	}

	var sessions []PlaytimeSessionEntry
	if raw, ok := existing["playtimeSessions"]; ok {
		_ = json.Unmarshal(raw, &sessions)
	}
	sessions = append(sessions, entry)
	sessBytes, err := json.Marshal(sessions)
	if err != nil {
		return err
	}
	existing["playtimeSessions"] = sessBytes
	if _, ok := existing["id"]; !ok {
		idBytes, _ := json.Marshal(instanceID)
		existing["id"] = idBytes
	}

	data, _ := json.MarshalIndent(existing, "", "  ")
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// LoadPlaytimeSessions сканує playtimeSessions з кожного instance.json.
func (s *Store) LoadPlaytimeSessions(accountName string) ([]PlaytimeSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []PlaytimeSession

	scanDir := func(dir string) {
		if dir == "" {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			instanceID := e.Name()
			path := filepath.Join(dir, instanceID, InstanceFileName)
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var wrapper struct {
				PlaytimeSessions []PlaytimeSessionEntry `json:"playtimeSessions"`
				PlaytimeRollups  []PlaytimeRollupEntry  `json:"playtimeRollups"`
			}
			if err := json.Unmarshal(raw, &wrapper); err != nil {
				continue
			}
			for _, ru := range wrapper.PlaytimeRollups {
				if accountName != "" && ru.AccountName != accountName {
					continue
				}
				month, err := time.ParseInLocation("2006-01", ru.Month, time.Local)
				if err != nil || ru.Seconds <= 0 {
					continue
				}
				out = append(out, PlaytimeSession{
					InstanceID:  instanceID,
					AccountID:   ru.AccountID,
					AccountName: ru.AccountName,
					StartedAt:   month.Add(12 * time.Hour),
					Seconds:     ru.Seconds,
					Sessions:    ru.Sessions,
				})
			}
			for _, rec := range wrapper.PlaytimeSessions {
				if accountName != "" && rec.AccountName != accountName {
					continue
				}
				out = append(out, PlaytimeSession{
					InstanceID:  instanceID,
					AccountID:   rec.AccountID,
					AccountName: rec.AccountName,
					StartedAt:   rec.StartedAt,
					Seconds:     rec.Seconds,
				})
			}
		}
	}
	scanDir(s.instancesDir)
	scanDir(s.shaurmaInstancesDir)

	for _, rec := range s.data.PlaytimeSessions {
		if accountName != "" && rec.AccountName != accountName {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

type PlaytimeSessionEntry struct {
	AccountID   string    `json:"accountId,omitempty"`
	AccountName string    `json:"accountName,omitempty"`
	StartedAt   time.Time `json:"startedAt"`
	Seconds     int64     `json:"seconds"`
}

// PlaytimeRollupEntry — місячний підсумок старих сесій однієї збірки для одного гравця.
type PlaytimeRollupEntry struct {
	Month       string `json:"month"`
	AccountID   string `json:"accountId,omitempty"`
	AccountName string `json:"accountName,omitempty"`
	Seconds     int64  `json:"seconds"`
	Sessions    int64  `json:"sessions"`
}

// CompactPlaytimeSessions згортає сирі сесії.
func (s *Store) CompactPlaytimeSessions(olderThan time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	var firstErr error
	for _, dir := range []string{s.instancesDir, s.shaurmaInstancesDir} {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			n, err := compactInstancePlaytime(filepath.Join(dir, e.Name(), InstanceFileName), olderThan)
			total += n
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return total, firstErr
}

// PlaytimeCompactAfter — вік сесії, з якого її згортають у місяць.
const PlaytimeCompactAfter = 120 * 24 * time.Hour

func compactInstancePlaytime(path string, olderThan time.Time) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, nil
	}
	existing := make(map[string]json.RawMessage)
	if json.Unmarshal(raw, &existing) != nil {
		return 0, nil
	}
	rawSess, ok := existing["playtimeSessions"]
	if !ok {
		return 0, nil
	}
	var sessions []PlaytimeSessionEntry
	if json.Unmarshal(rawSess, &sessions) != nil {
		return 0, nil
	}
	var rollups []PlaytimeRollupEntry
	if r, ok := existing["playtimeRollups"]; ok {
		_ = json.Unmarshal(r, &rollups)
	}

	type key struct{ month, id, name string }
	idx := make(map[key]int, len(rollups))
	for i, r := range rollups {
		idx[key{r.Month, r.AccountID, r.AccountName}] = i
	}

	keep := sessions[:0:0]
	folded := 0
	for _, se := range sessions {
		if se.StartedAt.IsZero() || !se.StartedAt.Before(olderThan) {
			keep = append(keep, se)
			continue
		}
		k := key{se.StartedAt.In(time.Local).Format("2006-01"), se.AccountID, se.AccountName}
		if i, ok := idx[k]; ok {
			rollups[i].Seconds += se.Seconds
			rollups[i].Sessions++
		} else {
			idx[k] = len(rollups)
			rollups = append(rollups, PlaytimeRollupEntry{
				Month: k.month, AccountID: k.id, AccountName: k.name,
				Seconds: se.Seconds, Sessions: 1,
			})
		}
		folded++
	}
	if folded == 0 {
		return 0, nil
	}

	sb, err := json.Marshal(keep)
	if err != nil {
		return 0, err
	}
	rb, err := json.Marshal(rollups)
	if err != nil {
		return 0, err
	}
	existing["playtimeSessions"] = sb
	existing["playtimeRollups"] = rb
	data, _ := json.MarshalIndent(existing, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, err
	}
	return folded, nil
}

func (s *Store) GetInstanceConfig(id string) (model.InstanceConfig, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfgs, _ := s.loadInstanceConfigs()
	if cfg, ok := cfgs[id]; ok {
		return cfg, true, nil
	}
	return model.InstanceConfig{}, false, nil
}

func (s *Store) LoadInstanceConfigs() (map[string]model.InstanceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadInstanceConfigs()
}

func (s *Store) SaveInstanceConfig(cfg model.InstanceConfig) error {
	s.mu.Lock()
	err := s.saveInstanceConfig(cfg)
	s.mu.Unlock()
	return err
}

func (s *Store) DeleteInstanceConfig(id string) error {
	s.mu.Lock()
	err := s.deleteInstanceConfig(id)
	s.mu.Unlock()
	return err
}

func (s *Store) LoadSetupProgress() (model.SetupProgress, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.SetupProgress == nil {
		return model.SetupProgress{}, false, nil
	}
	return *s.data.SetupProgress, true, nil
}

func (s *Store) SaveSetupProgress(p model.SetupProgress) error {
	s.mu.Lock()
	s.data.SetupProgress = &p
	err := s.saveGlobal()
	s.mu.Unlock()
	return err
}

func (s *Store) DeleteSetupProgress() error {
	s.mu.Lock()
	s.data.SetupProgress = nil
	err := s.saveGlobal()
	s.mu.Unlock()
	return err
}

func (s *Store) GetMeta(key string) (string, bool, error) {
	return s.getEntry(&s.data.Meta, key)
}

func (s *Store) SetMeta(key, value string) error {
	return s.setEntry(&s.data.Meta, key, value)
}

// CleanupStaleFields видаляє застарілі поля з shaurma.json.
func (s *Store) CleanupStaleFields() {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.globalPath)
	if err != nil {
		return
	}
	if !strings.Contains(string(data), `"customPacks"`) && !strings.Contains(string(data), `"installState"`) {
		return
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return
	}

	changed := false
	for _, key := range []string{"customPacks", "installState"} {
		if _, exists := raw[key]; exists {
			delete(raw, key)
			changed = true
		}
	}
	if !changed {
		return
	}
	cleaned, _ := json.MarshalIndent(raw, "", "  ")
	tmpPath := s.globalPath + ".tmp"
	if err := os.WriteFile(tmpPath, cleaned, 0644); err == nil {
		_ = os.Rename(tmpPath, s.globalPath)
		log.Printf("store: очищено застарілі поля з %s", s.globalPath)
	}
	cfgDir := filepath.Dir(s.globalPath)
	cpPath := filepath.Join(cfgDir, "custom-packs.json")
	if err := os.Remove(cpPath); err == nil {
		log.Printf("store: видалено застарілий %s", cpPath)
	}
}

// MigrateFromSQLiteIfAvailable конвертує shaurma.db → shaurma.json + instance.json.
func (s *Store) MigrateFromSQLiteIfAvailable(configDir string) {
	dbPath := filepath.Join(configDir, "shaurma.db")
	if _, err := os.Stat(dbPath); err != nil {
		return
	}

	if _, err := os.Stat(s.globalPath); err == nil {
		if raw, rerr := os.ReadFile(s.globalPath); rerr == nil && len(raw) > 10 {
			log.Printf("store: shaurma.json вже існує — видаляємо застару БД")
			s.removeDBFiles(dbPath)
			return
		}
	}

	log.Printf("store: знайдено shaurma.db — конвертація в JSON...")
	if err := s.migrateFromDB(dbPath); err != nil {
		log.Printf("store: помилка конвертації: %v — видаляємо БД все одно", err)
		s.removeDBFiles(dbPath)
		return
	}

	log.Printf("store: конвертація завершена, видаляємо shaurma.db")
	s.removeDBFiles(dbPath)
	s.health.MigratedFromDB = true
}

// removeDBFiles видаляє shaurma.db та WAL/SHM файли.
func (s *Store) removeDBFiles(dbPath string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(dbPath + suffix); err == nil {
			log.Printf("store: видалено %s", dbPath+suffix)
		}
	}
}

// migrateFromDB читає всі дані з SQLite і пише в JSON.
func (s *Store) migrateFromDB(dbPath string) error {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return fmt.Errorf("відкриття БД: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if raw, ok, _ := sqliteStr(db, `SELECT value FROM settings WHERE id = 1`); ok {
		s.data.Settings = raw
	}

	if raw, ok, _ := sqliteStr(db, `SELECT value FROM minecraft_defaults WHERE id = 1`); ok {
		s.data.MinecraftDefaults = raw
	}

	if acc, err := sqliteAccounts(db); err == nil && len(acc) > 0 {
		s.data.Accounts = acc
	}

	if pt, err := sqlitePlaytime(db); err == nil && len(pt) > 0 {
		for id, seconds := range pt {
			s.migratePlaytimeToInstance(id, seconds)
		}
	}

	if sessions, err := sqliteSessions(db); err == nil && len(sessions) > 0 {
		s.data.PlaytimeSessions = sessions
	}

	if cfgs, err := sqliteInstanceConfigs(db); err == nil {
		for id, cfg := range cfgs {
			if cfg.ID == "" {
				cfg.ID = id
			}
			if err := s.saveInstanceConfig(cfg); err != nil {
				log.Printf("store: конвертація instance %s: %v", id, err)
			}
		}
	}

	if raw, ok, _ := sqliteStr(db, `SELECT value FROM setup_progress WHERE id = 1`); ok {
		var p model.SetupProgress
		if json.Unmarshal([]byte(raw), &p) == nil && p.Step > 0 {
			s.data.SetupProgress = &p
		}
	}

	if meta, err := sqliteStrMap(db, `SELECT key, value FROM app_meta`); err == nil {
		s.data.Meta = meta
	}

	if builds, err := sqliteBuildsRegistry(db); err == nil {
		s.data.BuildsRegistry = builds
	}

	if packs, err := sqliteStrMap(db, `SELECT id, data FROM custom_packs`); err == nil && len(packs) > 0 {
		for id, rawJSON := range packs {
			_ = id
			_ = rawJSON
		}
		if err := s.writeCustomPacksJSON(packs); err != nil {
			log.Printf("store: конвертація custom_packs: %v", err)
		}
	}

	if gallery, err := sqliteGalleryMeta(db); err == nil {
		s.data.GalleryMeta = gallery
	}

	if shortcuts, err := sqliteStrMap(db, `SELECT pack_id, lnk_name FROM shortcuts`); err == nil {
		s.data.Shortcuts = shortcuts
	}

	if ai, err := sqliteAICache(db); err == nil {
		s.data.AICache = ai
	}

	if state, err := sqliteStrMap(db, `SELECT pack_id, data FROM install_state`); err == nil && len(state) > 0 {
		_ = s.writeInstallStateJSON(state)
	}

	if wp, err := sqliteStrMap(db, `SELECT account_id, data FROM wardrobe_presets`); err == nil {
		s.data.WardrobePresets = wp
	}

	if es, err := sqliteStrMap(db, `SELECT pack_id, data FROM export_settings`); err == nil {
		s.data.ExportSettings = es
	}

	if ds, err := sqliteStrMap(db, `SELECT pack_id, data FROM duplicate_settings`); err == nil {
		s.data.DuplicateSettings = ds
	}

	if err := s.saveGlobal(); err != nil {
		return err
	}

	s.migrateLayoutFromSettings()

	s.migrateAssetPaths(db)

	return nil
}

// writeCustomPacksJSON записує custom packs з map[id]json в custom-packs.json.
func (s *Store) writeCustomPacksJSON(packs map[string]string) error {
	if len(packs) == 0 {
		return nil
	}
	type packEntry struct {
		ID   string          `json:"id"`
		Rest json.RawMessage `json:"-"`
	}
	var list []json.RawMessage
	for _, raw := range packs {
		var obj map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &obj) == nil {
			list = append(list, json.RawMessage(raw))
		}
	}
	if len(list) == 0 {
		return nil
	}
	cfgDir := filepath.Dir(s.globalPath)
	cpPath := filepath.Join(cfgDir, "custom-packs.json")
	return atomicfile.WriteJSONAtomic(cpPath, list)
}

// writeInstallStateJSON записує install state з map[packID]json в install-state/<packID>.json файли.
func (s *Store) writeInstallStateJSON(states map[string]string) error {
	if len(states) == 0 {
		return nil
	}
	cfgDir := filepath.Dir(s.globalPath)
	dir := filepath.Join(cfgDir, "install-state")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for packID, raw := range states {
		tmp := filepath.Join(dir, packID+".json.tmp")
		final := filepath.Join(dir, packID+".json")
		if err := os.WriteFile(tmp, []byte(raw), 0644); err != nil {
			continue
		}
		_ = os.Rename(tmp, final)
	}
	return nil
}

// migrateLayoutFromSettings витягує PackOrder/PackPinned/PackFolders з settings JSON і пише в .build-layout.json.
func (s *Store) migrateLayoutFromSettings() {
	if s.data.Settings == "" || s.instancesDir == "" {
		return
	}
	var settingsMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s.data.Settings), &settingsMap); err != nil {
		return
	}

	var layout BuildLayout

	if raw, ok := settingsMap["packOrder"]; ok {
		_ = json.Unmarshal(raw, &layout.PackOrder)
	}
	if raw, ok := settingsMap["packPinned"]; ok {
		_ = json.Unmarshal(raw, &layout.PackPinned)
	}
	if raw, ok := settingsMap["packFolders"]; ok {
		_ = json.Unmarshal(raw, &layout.PackFolders)
	}

	if len(layout.PackOrder) > 0 || len(layout.PackPinned) > 0 || len(layout.PackFolders) > 0 {
		_ = s.saveBuildLayout(layout)
		log.Printf("store: layout (order/pinned/folders) перенесено в %s", LayoutFileName)
	}
}

// migrateAssetPaths копіює іконки/фони зі старих шляхів custom_packs поруч із instance.json.
func (s *Store) migrateAssetPaths(db *sql.DB) {
	if s.instancesDir == "" {
		return
	}
	rows, err := db.Query(`SELECT id, data FROM custom_packs`)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			continue
		}
		var pack struct {
			Name           string `json:"name"`
			Description    string `json:"description"`
			IconPath       string `json:"iconPath"`
			BackgroundPath string `json:"backgroundPath"`
			MCVersion      string `json:"mcVersion"`
			Loader         string `json:"loader"`
			LoaderVersion  string `json:"loaderVersion"`
			Color          string `json:"color"`
			Source         string `json:"source"`
		}
		if err := json.Unmarshal([]byte(raw), &pack); err != nil {
			continue
		}

		instDir := filepath.Join(s.instancesDir, id)
		if err := os.MkdirAll(instDir, 0755); err != nil {
			continue
		}

		instPath := filepath.Join(instDir, InstanceFileName)
		var icfg model.InstanceConfig
		if data, rerr := os.ReadFile(instPath); rerr == nil {
			_ = json.Unmarshal(data, &icfg)
		}
		if icfg.ID == "" {
			icfg.ID = id
		}
		if icfg.Name == "" {
			icfg.Name = pack.Name
		}
		if icfg.Description == "" {
			icfg.Description = pack.Description
		}
		if icfg.MCVersion == "" {
			icfg.MCVersion = pack.MCVersion
		}
		if icfg.Loader == "" {
			icfg.Loader = pack.Loader
		}
		if icfg.LoaderVersion == "" {
			icfg.LoaderVersion = pack.LoaderVersion
		}
		if icfg.Color == "" {
			icfg.Color = pack.Color
		}
		if icfg.Source == "" {
			icfg.Source = pack.Source
		}

		if pack.IconPath != "" {
			if copyFileToDir(pack.IconPath, filepath.Join(instDir, "icon.png")) {
				icfg.IconPath = "icon.png"
				log.Printf("store: іконка %s → %s", pack.IconPath, filepath.Join(instDir, "icon.png"))
			}
		}
		if pack.BackgroundPath != "" {
			if copyFileToDir(pack.BackgroundPath, filepath.Join(instDir, "background.png")) {
				icfg.BackgroundPath = "background.png"
				log.Printf("store: фон %s → %s", pack.BackgroundPath, filepath.Join(instDir, "background.png"))
			}
		}

		if err := WriteInstanceOverlay(instPath, icfg); err == nil {
		}
	}
}

// MigrateCustomPacksToInstance переносить метадані збірок з custom-packs.json в окремі instance.json файли.
func (s *Store) MigrateCustomPacksToInstance() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.instancesDir == "" {
		return
	}

	cfgDir := filepath.Dir(s.globalPath)
	cpPath := filepath.Join(cfgDir, "custom-packs.json")
	cpData, err := os.ReadFile(cpPath)
	if err != nil {
		return
	}
	var packsList []json.RawMessage
	if json.Unmarshal(cpData, &packsList) != nil || len(packsList) == 0 {
		return
	}

	migrated := 0
	for _, rawJSON := range packsList {
		var idHolder struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(rawJSON, &idHolder) != nil || idHolder.ID == "" {
			continue
		}
		id := idHolder.ID
		var pack struct {
			Name           string `json:"name"`
			Description    string `json:"description"`
			IconPath       string `json:"iconPath"`
			BackgroundPath string `json:"backgroundPath"`
			MCVersion      string `json:"mcVersion"`
			Loader         string `json:"loader"`
			LoaderVersion  string `json:"loaderVersion"`
			Color          string `json:"color"`
			Source         string `json:"source"`
		}
		if json.Unmarshal([]byte(rawJSON), &pack) != nil {
			continue
		}

		instDir := filepath.Join(s.instancesDir, id)
		instPath := filepath.Join(instDir, InstanceFileName)

		var icfg model.InstanceConfig
		if data, err := os.ReadFile(instPath); err == nil {
			_ = json.Unmarshal(data, &icfg)
		}
		if icfg.ID == "" {
			icfg.ID = id
		}

		if icfg.Name == "" {
			icfg.Name = pack.Name
		}
		if icfg.Description == "" {
			icfg.Description = pack.Description
		}
		if icfg.MCVersion == "" {
			icfg.MCVersion = pack.MCVersion
		}
		if icfg.Loader == "" {
			icfg.Loader = pack.Loader
		}
		if icfg.LoaderVersion == "" {
			icfg.LoaderVersion = pack.LoaderVersion
		}
		if icfg.Color == "" {
			icfg.Color = pack.Color
		}
		if icfg.Source == "" {
			icfg.Source = pack.Source
		}

		if pack.IconPath != "" && icfg.IconPath == "" {
			if copyFileToDir(pack.IconPath, filepath.Join(instDir, "icon.png")) {
				icfg.IconPath = "icon.png"
			}
		}
		if pack.BackgroundPath != "" && icfg.BackgroundPath == "" {
			if copyFileToDir(pack.BackgroundPath, filepath.Join(instDir, "background.png")) {
				icfg.BackgroundPath = "background.png"
			}
		}

		_ = os.MkdirAll(instDir, 0755)
		if err := WriteInstanceOverlay(instPath, icfg); err == nil {
			migrated++
		}
	}

	if migrated > 0 {
		log.Printf("store: перенесено %d збірок з custom-packs.json → instance.json", migrated)
	}
}

// migratePlaytimeToInstance переносить playtime секунди в per-instance JSON.
func (s *Store) migratePlaytimeToInstance(id string, seconds int64) {
	baseDir := s.resolveInstanceDir(id)
	if baseDir == "" || id == "" {
		return
	}
	instPath := filepath.Join(baseDir, id, InstanceFileName)
	var cfg model.InstanceConfig
	if raw, err := os.ReadFile(instPath); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.ID == "" {
		cfg.ID = id
	}
	cfg.PlaytimeSeconds = seconds
	_ = os.MkdirAll(filepath.Dir(instPath), 0755)
	_ = WriteInstanceOverlay(instPath, cfg)
}

// MigratePlaytimeSessionsToInstances переносить старі сесії зі спільного shaurma.json.playtimeSessions у playtimeSessions кожного.
func (s *Store) MigratePlaytimeSessionsToInstances() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.data.PlaytimeSessions) == 0 {
		return
	}

	byInstance := map[string][]PlaytimeSession{}
	var skipped int
	for _, rec := range s.data.PlaytimeSessions {
		if rec.InstanceID == "" {
			skipped++
			continue
		}
		byInstance[rec.InstanceID] = append(byInstance[rec.InstanceID], rec)
	}

	migrated := 0
	for instanceID, recs := range byInstance {
		baseDir := s.resolveInstanceDir(instanceID)
		if baseDir == "" {
			continue
		}
		dir := filepath.Join(baseDir, instanceID)
		path := filepath.Join(dir, InstanceFileName)

		existing := make(map[string]json.RawMessage)
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &existing)
		}
		var sessions []PlaytimeSessionEntry
		if raw, ok := existing["playtimeSessions"]; ok {
			_ = json.Unmarshal(raw, &sessions)
		}
		for _, rec := range recs {
			sessions = append(sessions, PlaytimeSessionEntry{
				AccountID:   rec.AccountID,
				AccountName: rec.AccountName,
				StartedAt:   rec.StartedAt,
				Seconds:     rec.Seconds,
			})
		}
		sessBytes, err := json.Marshal(sessions)
		if err != nil {
			continue
		}
		existing["playtimeSessions"] = sessBytes
		if _, ok := existing["id"]; !ok {
			idBytes, _ := json.Marshal(instanceID)
			existing["id"] = idBytes
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			continue
		}
		data, _ := json.MarshalIndent(existing, "", "  ")
		tmpPath := path + ".tmp"
		if err := os.WriteFile(tmpPath, data, 0644); err != nil {
			continue
		}
		if err := os.Rename(tmpPath, path); err != nil {
			continue
		}
		migrated += len(recs)
	}

	if migrated > 0 {
		s.data.PlaytimeSessions = nil
		_ = s.saveGlobalLocked()
		log.Printf("store: перенесено %d ігрових сесій зі shaurma.json → instance.json (%d записів без instanceId пропущено)", migrated, skipped)
	}
}

// copyFileToDir копіює файл src до dst (замінює якщо є).
func copyFileToDir(src, dst string) bool {
	data, err := os.ReadFile(src)
	if err != nil {
		return false
	}
	return os.WriteFile(dst, data, 0644) == nil
}

// RefreshKnownShaurmaIDs оновлює кеш відомих Shaurma ID з поточного BuildsRegistry.
func (s *Store) RefreshKnownShaurmaIDs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.knownShaurmaIDs = make(map[string]bool)
	for _, e := range s.data.BuildsRegistry {
		if e.Kind == "shaurma" {
			s.knownShaurmaIDs[e.ID] = true
		}
	}
}

// ScanAndRegisterInstances сканує instancesDir та shaurma_packs/ на наявність папок з .minecraft/.
func (s *Store) ScanAndRegisterInstances() int {
	if s.instancesDir == "" {
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	knownIDs := map[string]bool{}
	for _, e := range s.data.BuildsRegistry {
		knownIDs[e.ID] = true
	}

	registered := 0
	var toNormalize []string
	dirs := []string{s.instancesDir}
	shaurmaDir := filepath.Join(s.instancesDir, "shaurma_packs")
	if fi, err := os.Stat(shaurmaDir); err == nil && fi.IsDir() {
		dirs = append(dirs, shaurmaDir)
	}

	for _, scanDir := range dirs {
		entries, err := os.ReadDir(scanDir)
		if err != nil {
			continue
		}

		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			id := e.Name()
			instDir := filepath.Join(scanDir, id)

			if strings.HasPrefix(id, ".") {
				continue
			}

			if scanDir == s.instancesDir {
				duplicate := filepath.Join(shaurmaDir, id)
				if _, err := os.Stat(duplicate); err == nil {
					continue
				}
			}

			cfgPath := filepath.Join(instDir, InstanceFileName)
			mcDir := filepath.Join(instDir, ".minecraft")
			hasInstanceJSON := fileExists(cfgPath)
			hasMC := dirExists(mcDir)

			if !hasInstanceJSON && !hasMC {
				continue
			}

			if !hasInstanceJSON {
				cfg := model.InstanceConfig{ID: id, Name: id, Loader: "vanilla"}
				data, _ := json.MarshalIndent(cfg, "", "  ")
				_ = os.WriteFile(cfgPath, data, 0644)
			} else {
				toNormalize = append(toNormalize, cfgPath)
			}

			if !knownIDs[id] {
				kind := "custom"
				if scanDir == shaurmaDir {
					kind = "shaurma"
				} else if s.knownShaurmaIDs[id] {
					kind = "shaurma"
				}
				s.data.BuildsRegistry = append(s.data.BuildsRegistry, RegistryEntry{
					ID:               id,
					Kind:             kind,
					InstalledVersion: "",
					InstalledAt:      time.Now().Unix(),
				})
				knownIDs[id] = true
				registered++
			}
		}
	}

	fixed := 0
	if _, err := os.Stat(shaurmaDir); err == nil {
		shaurmaOnDisk := map[string]bool{}
		if entries, err := os.ReadDir(shaurmaDir); err == nil {
			for _, e := range entries {
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					shaurmaOnDisk[e.Name()] = true
				}
			}
		}
		for i, e := range s.data.BuildsRegistry {
			if e.Kind == "custom" && shaurmaOnDisk[e.ID] {
				s.data.BuildsRegistry[i].Kind = "shaurma"
				s.knownShaurmaIDs[e.ID] = true
				fixed++
			}
		}
	}
	if fixed > 0 {
		log.Printf("store: виправлено Kind на \"shaurma\" для %d збірок (фізично в shaurma_packs/, помилково позначені custom)", fixed)
	}

	if registered > 0 || fixed > 0 {
		_ = s.saveGlobalLocked()
		log.Printf("store: авто-виявлено %d збірок в %s", registered, s.instancesDir)
	}

	if len(toNormalize) > 0 {
		go s.normalizeInstanceFiles(toNormalize)
	}

	return registered
}

// Кожен файл перечитується під s.mu.
func (s *Store) normalizeInstanceFiles(paths []string) {
	defer func() { _ = recover() }()
	for _, cfgPath := range paths {
		s.mu.Lock()
		raw, err := os.ReadFile(cfgPath)
		if err == nil {
			var cfg model.InstanceConfig
			if json.Unmarshal(raw, &cfg) == nil {
				changed := false
				if cfg.Name == "" {
					cfg.Name = cfg.ID
					changed = true
				}
				if cfg.Loader == "" {
					cfg.Loader = "vanilla"
					changed = true
				}
				if changed {
					_ = WriteInstanceOverlay(cfgPath, cfg)
				}
			}
		}
		s.mu.Unlock()
	}
}

func (s *Store) loadBuildLayout() BuildLayout {
	if s.instancesDir == "" {
		return BuildLayout{}
	}
	path := filepath.Join(s.instancesDir, LayoutFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return BuildLayout{}
	}
	var layout BuildLayout
	_ = json.Unmarshal(raw, &layout)
	return layout
}

func (s *Store) saveBuildLayout(layout BuildLayout) error {
	if s.instancesDir == "" {
		return nil
	}
	path := filepath.Join(s.instancesDir, LayoutFileName)
	data, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// GetBuildLayout повертає порядок збірок у sidebar.
func (s *Store) GetBuildLayout() BuildLayout {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadBuildLayout()
}

// SaveBuildLayout зберігає порядок збірок у sidebar.
func (s *Store) SaveBuildLayout(layout BuildLayout) error {
	s.mu.Lock()
	err := s.saveBuildLayout(layout)
	s.mu.Unlock()
	return err
}

func (s *Store) loadUIState() UIState {
	if s.instancesDir == "" {
		return UIState{}
	}
	path := filepath.Join(s.instancesDir, UIStateFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return UIState{}
	}
	var st UIState
	_ = json.Unmarshal(raw, &st)
	return st
}

func (s *Store) saveUIState(st UIState) error {
	if s.instancesDir == "" {
		return nil
	}
	path := filepath.Join(s.instancesDir, UIStateFileName)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// GetUIState повертає «останнє вікно» користувача.
func (s *Store) GetUIState() UIState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadUIState()
}

// SaveUIState зберігає «останнє вікно» користувача.
func (s *Store) SaveUIState(st UIState) error {
	s.mu.Lock()
	err := s.saveUIState(st)
	s.mu.Unlock()
	return err
}

func (s *Store) bookmarksPath() string {
	return filepath.Join(s.instancesDir, BookmarksFileName)
}

func (s *Store) loadBookmarksData() BookmarksData {
	if s.instancesDir == "" {
		return BookmarksData{}
	}
	raw, err := os.ReadFile(s.bookmarksPath())
	if err != nil {
		return BookmarksData{}
	}
	var d BookmarksData
	_ = json.Unmarshal(raw, &d)
	return d
}

func (s *Store) saveBookmarksData(d BookmarksData) error {
	if s.instancesDir == "" {
		return nil
	}
	return atomicfile.WriteJSONAtomic(s.bookmarksPath(), d)
}

// GetBookmarksData повертає всі закладки та колекції одним знімком.
func (s *Store) GetBookmarksData() BookmarksData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadBookmarksData()
}

// bookmarkKey — унікальний ключ закладки/запису колекції.
func bookmarkKey(b Bookmark) string {
	return b.Source + "|" + b.ProjectID + "|" + b.CollectionID
}

// AddBookmark додає закладку (CollectionID="") або запис колекції (CollectionID=ID колекції).
func (s *Store) AddBookmark(b Bookmark) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadBookmarksData()
	key := bookmarkKey(b)
	if b.AddedAt.IsZero() {
		b.AddedAt = time.Now()
	}
	replaced := false
	for i, existing := range d.Bookmarks {
		if bookmarkKey(existing) == key {
			b.AddedAt = existing.AddedAt
			d.Bookmarks[i] = b
			replaced = true
			break
		}
	}
	if !replaced {
		d.Bookmarks = append(d.Bookmarks, b)
	}
	return s.saveBookmarksData(d)
}

// RemoveBookmark прибирає закладку/запис колекції за (source, projectId, collectionId).
func (s *Store) RemoveBookmark(source, projectID, collectionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadBookmarksData()
	key := source + "|" + projectID + "|" + collectionID
	out := d.Bookmarks[:0]
	for _, b := range d.Bookmarks {
		if bookmarkKey(b) == key {
			continue
		}
		out = append(out, b)
	}
	d.Bookmarks = out
	return s.saveBookmarksData(d)
}

// IsBookmarked — чи є (source, projectId) серед звичайних закладок (CollectionID="").
func (s *Store) IsBookmarked(source, projectID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadBookmarksData()
	for _, b := range d.Bookmarks {
		if b.CollectionID == "" && b.Source == source && b.ProjectID == projectID {
			return true
		}
	}
	return false
}

// SaveCollection створює нову колекцію.
func (s *Store) SaveCollection(c Collection) (Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadBookmarksData()
	now := time.Now()
	if c.ID == "" {
		c.ID = randomHex(8)
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	updated := false
	for i, existing := range d.Collections {
		if existing.ID == c.ID {
			if c.CreatedAt.IsZero() {
				c.CreatedAt = existing.CreatedAt
			}
			d.Collections[i] = c
			updated = true
			break
		}
	}
	if !updated {
		if c.CreatedAt.IsZero() {
			c.CreatedAt = now
		}
		d.Collections = append(d.Collections, c)
	}
	if err := s.saveBookmarksData(d); err != nil {
		return Collection{}, err
	}
	return c, nil
}

// DeleteCollection видаляє колекцію і всі її записи (Bookmark з тим самим CollectionID).
func (s *Store) DeleteCollection(collectionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadBookmarksData()
	outColl := d.Collections[:0]
	for _, c := range d.Collections {
		if c.ID == collectionID {
			continue
		}
		outColl = append(outColl, c)
	}
	d.Collections = outColl
	outBookmarks := d.Bookmarks[:0]
	for _, b := range d.Bookmarks {
		if b.CollectionID == collectionID {
			continue
		}
		outBookmarks = append(outBookmarks, b)
	}
	d.Bookmarks = outBookmarks
	return s.saveBookmarksData(d)
}

// maxSearchHistoryEntries — межа розміру файлу історії.
const maxSearchHistoryEntries = 30

func (s *Store) searchHistoryPath() string {
	return filepath.Join(s.instancesDir, SearchHistoryFileName)
}

func (s *Store) loadSearchHistoryData() SearchHistoryData {
	if s.instancesDir == "" {
		return SearchHistoryData{}
	}
	raw, err := os.ReadFile(s.searchHistoryPath())
	if err != nil {
		return SearchHistoryData{}
	}
	var d SearchHistoryData
	_ = json.Unmarshal(raw, &d)
	return d
}

func (s *Store) saveSearchHistoryData(d SearchHistoryData) error {
	if s.instancesDir == "" {
		return nil
	}
	return atomicfile.WriteJSONAtomic(s.searchHistoryPath(), d)
}

// GetSearchHistory повертає історію, найновіші записи першими.
func (s *Store) GetSearchHistory() []SearchHistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadSearchHistoryData()
	out := make([]SearchHistoryEntry, len(d.Entries))
	copy(out, d.Entries)
	return out
}

// AddSearchHistory записує успішний пошуковий запит (той, що дав хоч один результат).
func (s *Store) AddSearchHistory(query, projectType string, resultCount int) error {
	q := strings.TrimSpace(query)
	if q == "" || resultCount <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadSearchHistoryData()

	qLower := strings.ToLower(q)
	entries := d.Entries[:0]
	for _, e := range d.Entries {
		if strings.ToLower(e.Query) == qLower && e.ProjectType == projectType {
			continue
		}
		entries = append(entries, e)
	}
	entries = append([]SearchHistoryEntry{{
		Query:       q,
		ProjectType: projectType,
		ResultCount: resultCount,
		SearchedAt:  time.Now(),
	}}, entries...)

	if len(entries) > maxSearchHistoryEntries {
		entries = entries[:maxSearchHistoryEntries]
	}
	d.Entries = entries
	return s.saveSearchHistoryData(d)
}

// RemoveSearchHistoryEntry прибирає один запис історії.
func (s *Store) RemoveSearchHistoryEntry(query, projectType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.loadSearchHistoryData()
	qLower := strings.ToLower(strings.TrimSpace(query))
	out := d.Entries[:0]
	for _, e := range d.Entries {
		if strings.ToLower(e.Query) == qLower && e.ProjectType == projectType {
			continue
		}
		out = append(out, e)
	}
	d.Entries = out
	return s.saveSearchHistoryData(d)
}

// ClearSearchHistory очищає всю історію («Очистити історію» в UI).
func (s *Store) ClearSearchHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveSearchHistoryData(SearchHistoryData{})
}

// saveGlobalLocked — запис з припущеним lock (викликається зсередини lock).
func (s *Store) saveGlobalLocked() error {
	if !s.isEmptyData(s.data) {
		s.backupBeforeWrite()
	}
	data, err := s.marshalGlobal()
	if err != nil {
		return err
	}
	tmpPath := s.globalPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.globalPath)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// randomHex повертає n випадкових байтів у hex-кодуванні.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
