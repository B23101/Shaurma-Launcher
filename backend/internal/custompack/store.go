package custompack

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/packdir"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Pack — повний опис кастомної (не-Shaurma) збірки користувача.
type Pack struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	IconPath       string `json:"iconPath,omitempty"`
	BackgroundPath string `json:"backgroundPath,omitempty"`
	Icon           string `json:"icon,omitempty"`
	Color          string `json:"color,omitempty"`
	Location       string `json:"location,omitempty"`

	MCVersion     string `json:"mcVersion"`
	Loader        string `json:"loader"`
	LoaderVersion string `json:"loaderVersion,omitempty"`

	UseCustomRAM bool `json:"useCustomRam"`
	MinRAMMB     int  `json:"minRamMb,omitempty"`
	MaxRAMMB     int  `json:"maxRamMb,omitempty"`

	UseSeparateJava bool   `json:"useSeparateJava"`
	JavaPath        string `json:"javaPath,omitempty"`

	Source     string `json:"source"`
	ImportFile string `json:"importFile,omitempty"`

	MigratedFrom *MigrationOrigin `json:"migratedFrom,omitempty"`

	SharedFrom string `json:"sharedFrom,omitempty"`

	ArchivePath string `json:"archivePath,omitempty"`

	SourceProjectID   string   `json:"sourceProjectId,omitempty"`
	SourceVersionID   string   `json:"sourceVersionId,omitempty"`
	SourceProjectSlug string   `json:"sourceProjectSlug,omitempty"`
	SourceArchiveURL  string   `json:"sourceArchiveUrl,omitempty"`
	SourceFiles       []string `json:"sourceFiles,omitempty"`

	ImportState *ImportState `json:"importState,omitempty"`

	BlockedMods []BlockedModInfo `json:"blockedMods,omitempty"`

	PlaytimeSeconds      int64 `json:"playtimeSeconds,omitempty"`
	FullscreenOverride   *bool `json:"fullscreenOverride,omitempty"`
	WindowWidthOverride  int   `json:"windowWidthOverride"`
	WindowHeightOverride int   `json:"windowHeightOverride"`

	PreLaunchCommandOverride string `json:"preLaunchCommandOverride"`
	WrapperCommandOverride   string `json:"wrapperCommandOverride"`
	PostExitCommandOverride  string `json:"postExitCommandOverride"`
	EnvVarsOverride          string `json:"envVarsOverride"`
	UseCustomCommands        bool   `json:"useCustomCommands"`

	JavaArgsOverride    string `json:"javaArgsOverride"`
	AccountIDOverride   string `json:"accountIDOverride"`
	LastDisclaimerShown string `json:"lastDisclaimerShown"`

	GalleryMeta map[string]GalleryEntry `json:"galleryMeta,omitempty"`

	TempMods map[string]TempModEntry `json:"tempMods,omitempty"`

	SidebarFolderOpen bool `json:"sidebarFolderOpen,omitempty"`

	// Multi — місце збірки в мультизбірці (головна чи варіант).
	Multi *multibuild.Ref `json:"multi,omitempty"`

	// OriginName і OriginVariant — якою збіркою та яким її варіантом була самостійна збірка.
	OriginName    string `json:"originName,omitempty"`
	OriginVariant string `json:"originVariant,omitempty"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	Rev uint64 `json:"rev,omitempty"`
}

// GalleryEntry — метадані одного скріншоту для пер-збіркової галереї.
type GalleryEntry struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// TempModEntry — один тимчасовий мод.
type TempModEntry struct {
	ExpiresAt         time.Time `json:"expiresAt"`
	Action            string    `json:"action"`
	AddedByDependency bool      `json:"addedByDependency,omitempty"`
	RequiredBy        string    `json:"requiredBy,omitempty"`
}

type MigrationOrigin struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Launcher string `json:"launcher,omitempty"`
	OrigID   string `json:"origId,omitempty"`
	OrigPath string `json:"origPath,omitempty"`
}

type ImportState struct {
	Stage           string    `json:"stage"`
	ManifestPath    string    `json:"manifestPath,omitempty"`
	FilesCompleted  int       `json:"filesCompleted,omitempty"`
	FilesTotal      int       `json:"filesTotal,omitempty"`
	BytesDownloaded int64     `json:"bytesDownloaded,omitempty"`
	BytesTotal      int64     `json:"bytesTotal,omitempty"`
	ArchivePath     string    `json:"archivePath,omitempty"`
	UpdatedAt       time.Time `json:"updatedAt,omitempty"`
}

// BlockedModInfo — інформація про заблокований мод після імпорту.
type BlockedModInfo struct {
	FileName   string `json:"fileName"`
	WebsiteURL string `json:"websiteUrl"`
	Required   bool   `json:"required"`
	Sha1       string `json:"sha1,omitempty"`
	Downloaded bool   `json:"downloaded,omitempty"`
}

// Store — персистентний реєстр кастомних збірок.
type Store struct {
	mu           sync.Mutex
	instancesDir string
	reserved     func() []string
}

// SetReservedIDs задає ID, які нова збірка не може отримати (наприклад, ID Шаурма-збірок).
func (s *Store) SetReservedIDs(fn func() []string) {
	s.mu.Lock()
	s.reserved = fn
	s.mu.Unlock()
}

// takenIDs — ID власних збірок разом із зарезервованими.
func (s *Store) takenIDs() map[string]bool {
	s.mu.Lock()
	all := s.load()
	reserved := s.reserved
	s.mu.Unlock()
	taken := make(map[string]bool, len(all))
	for id := range all {
		taken[id] = true
	}
	if reserved != nil {
		for _, id := range reserved() {
			taken[id] = true
		}
	}
	return taken
}

// NewStore створює Store з вказівником на папку installations/.
func NewStore(instancesDir string) *Store {
	return &Store{instancesDir: instancesDir}
}

func (s *Store) packPath(id string) string {
	return filepath.Join(packdir.Dir(s.instancesDir, id), "instance.json")
}

func (s *Store) load() map[string]Pack {
	out := make(map[string]Pack)
	if s.instancesDir == "" {
		return out
	}
	for _, e := range packdir.List(s.instancesDir) {
		p := readPack(filepath.Join(e.Dir, "instance.json"), e.ID)
		if p.ID == "" {
			continue
		}
		if e.Variant { // теку головної могли перейменувати — ID варіанта йде за нею
			p.ID = e.ID
		}
		out[p.ID] = p
	}
	return out
}

func (s *Store) loadPack(id string) Pack { return readPack(s.packPath(id), id) }

func readPack(path, id string) Pack {
	data, err := os.ReadFile(path)
	if err != nil {
		return Pack{}
	}
	var p Pack
	if json.Unmarshal(data, &p) != nil {
		return Pack{}
	}
	if p.ID == "" {
		p.ID = id
	}
	return p
}

func (s *Store) savePack(p Pack) error {
	if p.ID == "" {
		return fmt.Errorf("custompack: empty pack ID")
	}
	dir := packdir.Dir(s.instancesDir, p.ID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := mergeInstanceJSON(s.packPath(p.ID), p)
	if err != nil {
		return err
	}
	tmp := s.packPath(p.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.packPath(p.ID))
}

// packJSONKeys — ключі instance.json, якими володіє Pack (у нижньому регістрі, бо encoding/json не зважає на регістр).
var packJSONKeys = func() map[string]bool {
	keys := map[string]bool{}
	t := reflect.TypeOf(Pack{})
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			keys[strings.ToLower(name)] = true
		}
	}
	return keys
}()

// mergeInstanceJSON накладає Pack на наявний instance.json. Той самий файл зберігає налаштування
// інстансу (Java, сервери, автоприєднання, сесії гри), яких Pack не знає і не має права стирати.
func mergeInstanceJSON(path string, p Pack) ([]byte, error) {
	out := map[string]json.RawMessage{}
	if raw, err := os.ReadFile(path); err == nil {
		var existing map[string]json.RawMessage
		if json.Unmarshal(raw, &existing) == nil {
			for k, v := range existing {
				if !packJSONKeys[strings.ToLower(k)] {
					out[k] = v
				}
			}
		}
	}
	packBytes, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var packMap map[string]json.RawMessage
	if err := json.Unmarshal(packBytes, &packMap); err != nil {
		return nil, err
	}
	for k, v := range packMap {
		out[k] = v
	}
	return json.MarshalIndent(out, "", "  ")
}

// List повертає всі кастомні збірки.
func (s *Store) List() []Pack {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.load()
	out := make([]Pack, 0, len(all))
	for _, p := range all {
		out = append(out, p)
	}
	// Порядок сталий: нові — в кінці. Обхід мапи щоразу перемішував би список.
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Get повертає одну збірку за ID.
func (s *Store) Get(id string) (Pack, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.load()
	p, ok := all[id]
	return p, ok
}

// CleanText прибирає з користувацького тексту (назва/опис збірки) символи.
func CleanText(s string, maxRunes int, multiline bool) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			if !multiline {
				r = ' '
			}
		case r == '\r':
			continue
		case unicode.IsControl(r):
			continue
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r >= 0x200B && r <= 0x200F, r == 0xFEFF, r == 0x2028, r == 0x2029:
			continue
		}
		if maxRunes > 0 && n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// cleanPackText — єдина точка очищення назви й опису перед записом у Store (Save/Update).
func cleanPackText(p *Pack) {
	p.Name = CleanText(p.Name, 100, false)
	p.Description = CleanText(p.Description, 2000, true)
}

// Save створює/оновлює запис збірки в instance.json.
func (s *Store) Save(p Pack) error {
	cleanPackText(&p)
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.loadPack(p.ID)
	if prev.ID == "" {
		p.CreatedAt = time.Now()
		p.Rev = 1
	} else {
		p.CreatedAt = prev.CreatedAt
		if p.Rev < prev.Rev {
			p.Name, p.Description = prev.Name, prev.Description
			p.Icon, p.IconPath = prev.Icon, prev.IconPath
			p.Color, p.BackgroundPath = prev.Color, prev.BackgroundPath
		}
		p.Rev = prev.Rev + 1
	}
	p.UpdatedAt = time.Now()
	return s.savePack(p)
}

// Update — атомарна зміна наявної збірки.
func (s *Store) Update(id string, fn func(*Pack) error) (Pack, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(id)
	if p.ID == "" {
		return Pack{}, false, nil
	}
	if err := fn(&p); err != nil {
		return p, true, err
	}
	p.ID = id
	cleanPackText(&p)
	p.UpdatedAt = time.Now()
	p.Rev++
	if err := s.savePack(p); err != nil {
		return p, true, err
	}
	return p, true, nil
}

// RenameAccountRefs переносить прив'язку "запускати саме під акаунтом X".
func (s *Store) RenameAccountRefs(oldAccountID, newAccountID string) error {
	if oldAccountID == "" || newAccountID == "" || oldAccountID == newAccountID {
		return nil
	}
	s.mu.Lock()
	all := s.load()
	var touched []Pack
	for _, p := range all {
		if p.AccountIDOverride == oldAccountID {
			p.AccountIDOverride = newAccountID
			touched = append(touched, p)
		}
	}
	s.mu.Unlock()
	for _, p := range touched {
		if err := s.Save(p); err != nil {
			return err
		}
	}
	return nil
}

// Delete видаляє instance.json збірки з диску.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return nil
	}
	return os.Remove(s.packPath(id))
}

// slugInvalidRe — символи, які НЕ допустимі в іменах тек Windows.
var slugInvalidRe = regexp.MustCompile(`[<>:"/\\\\|?*\x00-\x1f]+`)

// SlugifyName перетворює назву збірки на ID для теки.
func SlugifyName(name string) string {
	s := strings.TrimSpace(name)
	s = slugInvalidRe.ReplaceAllString(s, "")
	s = strings.TrimRight(s, " .!~`@#$%^&()+=[]{}';,")
	s = strings.TrimLeft(s, " .")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(s)
	if s == "" {
		s = "pack"
	}
	base := strings.ToUpper(s)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if windowsReservedNames[strings.TrimSpace(base)] {
		s += "_"
	}
	return s
}

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// UniqueID повертає slug назви з числовим суфіксом при колізії.
func (s *Store) UniqueID(name string) string {
	base := SlugifyName(name)
	taken := s.takenIDs()
	if !taken[base] {
		return base
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !taken[candidate] {
			return candidate
		}
	}
	return base + "-" + randomHex(4)
}

// UniqueIDPackage — package-level функція для генерації унікального ID.
func UniqueIDPackage(existingIDs []string, name string) string {
	base := SlugifyName(name)
	taken := make(map[string]bool, len(existingIDs))
	for _, id := range existingIDs {
		taken[id] = true
	}
	if !taken[base] {
		return base
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !taken[candidate] {
			return candidate
		}
	}
	return base + "-" + randomHex(4)
}

// UniqueIDAndName — те саме, що UniqueID, але повертає і ID, і назву з суфіксом.
func (s *Store) UniqueIDAndName(name string) (string, string) {
	base := SlugifyName(name)
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = base
	}
	taken := s.takenIDs()
	if !taken[base] {
		return base, displayName
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		candidateName := fmt.Sprintf("%s (%d)", displayName, i)
		if !taken[candidate] {
			return candidate, candidateName
		}
	}
	return base + "-" + randomHex(4), displayName + " " + randomHex(4)
}

// FindBySource шукає збірку за source + projectID.
func (s *Store) FindBySource(source, projectID string) (Pack, bool) {
	if source == "" || projectID == "" {
		return Pack{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.load()
	for _, p := range all {
		if p.Source == source && p.SourceProjectID == projectID {
			return p, true
		}
	}
	return Pack{}, false
}

// Rename перейменовує збірку (змінює ID, перейменовує папку).
func (s *Store) Rename(instancesDir, oldID, newID string) (Pack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	all := s.load()
	p, ok := all[oldID]
	if !ok {
		return Pack{}, fmt.Errorf("збірку %q не знайдено", oldID)
	}

	oldDir := packdir.Dir(instancesDir, oldID)
	newDir := filepath.Join(instancesDir, newID)
	if p.Multi != nil && !p.Multi.Root { // варіант лишається всередині головної збірки
		if slug, ok := packdir.Slug(p.Multi.Group, newID); ok {
			newDir = packdir.VariantDir(instancesDir, p.Multi.Group, slug)
		}
	}
	if err := os.MkdirAll(filepath.Dir(newDir), 0755); err != nil {
		return Pack{}, err
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return Pack{}, fmt.Errorf("перейменування папки: %w", err)
	}

	p.ID = newID
	p.UpdatedAt = time.Now()
	remapPath := func(p string) string {
		if p == "" {
			return p
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		if samePathWithin(abs, oldDir) {
			rel, err := filepath.Rel(oldDir, abs)
			if err != nil {
				return p
			}
			return filepath.Join(newDir, rel)
		}
		return p
	}
	p.IconPath = remapPath(p.IconPath)
	p.BackgroundPath = remapPath(p.BackgroundPath)
	p.ArchivePath = remapPath(p.ArchivePath)

	if err := s.savePack(p); err != nil {
		return Pack{}, err
	}

	return p, nil
}

// RemapAssetPaths пере-мапить абсолютні шляхи асетів після зміни папки даних.
func (s *Store) RemapAssetPaths(oldBase, newBase string) error {
	if oldBase == "" || newBase == "" || oldBase == newBase {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.load()
	changed := false
	remap := func(p string) string {
		if p == "" {
			return p
		}
		if !samePathWithin(p, oldBase) {
			return p
		}
		rel, err := filepath.Rel(oldBase, p)
		if err != nil {
			return p
		}
		return filepath.Join(newBase, rel)
	}
	for _, p := range all {
		np := p
		np.IconPath = remap(p.IconPath)
		np.BackgroundPath = remap(p.BackgroundPath)
		np.ArchivePath = remap(p.ArchivePath)
		if np.IconPath != p.IconPath || np.BackgroundPath != p.BackgroundPath || np.ArchivePath != p.ArchivePath {
			_ = s.savePack(np)
			changed = true
		}
	}
	_ = changed
	return nil
}

// GetGallery повертає метадані всіх скріншотів збірки.
func (s *Store) GetGallery(packID string) map[string]GalleryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.GalleryMeta == nil {
		return map[string]GalleryEntry{}
	}
	out := make(map[string]GalleryEntry, len(p.GalleryMeta))
	for k, v := range p.GalleryMeta {
		out[k] = v
	}
	return out
}

// SetGallery зберігає метадані одного скріншоту збірки.
func (s *Store) SetGallery(packID, fileName string, m GalleryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.GalleryMeta == nil {
		p.GalleryMeta = map[string]GalleryEntry{}
	}
	if m.Title == "" && m.Description == "" {
		delete(p.GalleryMeta, fileName)
	} else {
		p.GalleryMeta[fileName] = m
	}
	if len(p.GalleryMeta) == 0 {
		p.GalleryMeta = nil
	}
	return s.savePack(p)
}

// DeleteGallery видаляє метадані скріншоту збірки.
func (s *Store) DeleteGallery(packID, fileName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.GalleryMeta != nil {
		delete(p.GalleryMeta, fileName)
		if len(p.GalleryMeta) == 0 {
			p.GalleryMeta = nil
		}
	}
	return s.savePack(p)
}

// RenameGallery перейменовує ключ метаданих скріншоту збірки.
func (s *Store) RenameGallery(packID, oldName, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.GalleryMeta == nil {
		return nil
	}
	if m, ok := p.GalleryMeta[oldName]; ok {
		delete(p.GalleryMeta, oldName)
		p.GalleryMeta[newName] = m
		return s.savePack(p)
	}
	return nil
}

// GetTempMods повертає копію мапи тимчасових модів збірки (fileName → TempModEntry).
func (s *Store) GetTempMods(packID string) map[string]TempModEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.TempMods == nil {
		return map[string]TempModEntry{}
	}
	out := make(map[string]TempModEntry, len(p.TempMods))
	for k, v := range p.TempMods {
		out[k] = v
	}
	return out
}

// SetTempMod ставить/оновлює тимчасову мітку одного файлу мода.
func (s *Store) SetTempMod(packID, fileName string, e TempModEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.TempMods == nil {
		p.TempMods = map[string]TempModEntry{}
	}
	p.TempMods[fileName] = e
	return s.savePack(p)
}

// RemoveTempMod знімає тимчасову мітку з файлу мода.
func (s *Store) RemoveTempMod(packID, fileName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	if p.TempMods == nil {
		return nil
	}
	delete(p.TempMods, fileName)
	if len(p.TempMods) == 0 {
		p.TempMods = nil
	}
	return s.savePack(p)
}

// AllPacksWithTempMods повертає.
func (s *Store) AllPacksWithTempMods() map[string]map[string]TempModEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.load()
	out := map[string]map[string]TempModEntry{}
	for id, p := range all {
		if len(p.TempMods) == 0 {
			continue
		}
		m := make(map[string]TempModEntry, len(p.TempMods))
		for k, v := range p.TempMods {
			m[k] = v
		}
		out[id] = m
	}
	return out
}

// GetSidebarFolderOpen повертає стан розгорнутості папки в sidebar.
func (s *Store) GetSidebarFolderOpen(packID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadPack(packID).SidebarFolderOpen
}

// SetSidebarFolderOpen зберігає стан розгорнутості папки в sidebar.
func (s *Store) SetSidebarFolderOpen(packID string, open bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadPack(packID)
	p.SidebarFolderOpen = open
	return s.savePack(p)
}

func samePathWithin(p, base string) bool {
	if p == "" || base == "" {
		return false
	}
	ap, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	ab, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(ab, ap)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
