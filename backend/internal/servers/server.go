// Package servers — менеджер серверів Minecraft у лаунчері.
package servers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/worldbackup"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Supported cores.
const (
	CoreVanilla  = "vanilla"
	CoreForge    = "forge"
	CoreNeoForge = "neoforge"
	CoreFabric   = "fabric"
	CoreQuilt    = "quilt"
	CorePaper    = "paper"
	CorePurpur   = "purpur"
	CoreVelocity = "velocity"
)

// Server — повна конфігурація одного сервера, збережена в .shaurma/server.json.
type Server struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Dir              string       `json:"dir"`
	Core             string       `json:"core"`
	MCVersion        string       `json:"mcVersion"`
	LoaderVer        string       `json:"loaderVer"`
	JavaMajor        int          `json:"javaMajor"`
	RAMMB            int          `json:"ramMB"`
	JvmArgs          string       `json:"jvmArgs"`
	ProgramArgs      string       `json:"programArgs"`
	Port             int          `json:"port"`
	IconPath         string       `json:"iconPath"`
	Icon             string       `json:"icon,omitempty"`
	LauncherIconPath string       `json:"launcherIconPath,omitempty"`
	Color            string       `json:"color"`
	Notes            string       `json:"notes"`
	NetworkID        string       `json:"networkId,omitempty"`
	NetworkRole      string       `json:"networkRole,omitempty"`
	NetworkOrder     int          `json:"networkOrder,omitempty"`
	NetworkWaitSec   int          `json:"networkWaitSec,omitempty"`
	AutoBackup       BackupConfig `json:"autoBackup"`
	AutoStartP2P     bool         `json:"autoStartP2P,omitempty"`
	// IdleStopMin — вимкнути сервер, коли на ньому стільки хвилин немає гравців (0 — не вимикати).
	IdleStopMin int `json:"idleStopMin,omitempty"`
	// WakeOnJoin — поки сервер вимкнений, лаунчер слухає його порт і запускає сервер, щойно хтось заходить.
	WakeOnJoin bool  `json:"wakeOnJoin,omitempty"`
	CreatedAt  int64 `json:"createdAt"`
}

// BackupConfig — налаштування періодичних бекапів світів.
type BackupConfig struct {
	Enabled       bool   `json:"enabled"`
	IntervalMin   int    `json:"intervalMin"`
	KeepCount     int    `json:"keepCount"`
	KeepDays      int    `json:"keepDays"`
	MaxPerDay     int    `json:"maxPerDay"`
	WorldDir      string `json:"worldDir"`
	BackupOnStop  bool   `json:"backupOnStop,omitempty"`
	BackupOnStart bool   `json:"backupOnStart,omitempty"`
}

// ServerStatus — поточний статус процесу сервера.
type ServerStatus struct {
	Status    string `json:"status"`
	PID       int    `json:"pid,omitempty"`
	UptimeSec int64  `json:"uptimeSec,omitempty"`
	ExitCode  int    `json:"exitCode,omitempty"`
	LastError string `json:"lastError,omitempty"`
	Recovered bool   `json:"recovered,omitempty"`
}

// ServerView — те, що бачить фронтенд.
type ServerView struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Dir              string       `json:"dir"`
	Core             string       `json:"core"`
	CoreLabel        string       `json:"coreLabel"`
	MCVersion        string       `json:"mcVersion"`
	LoaderVer        string       `json:"loaderVer"`
	JavaMajor        int          `json:"javaMajor"`
	JavaInstalled    bool         `json:"javaInstalled"`
	CoreInstalled    bool         `json:"coreInstalled"`
	RAMMB            int          `json:"ramMB"`
	Port             int          `json:"port"`
	Status           string       `json:"status"`
	PID              int          `json:"pid,omitempty"`
	UptimeSec        int64        `json:"uptimeSec,omitempty"`
	ExitCode         int          `json:"exitCode,omitempty"`
	Recovered        bool         `json:"recovered,omitempty"`
	JvmArgs          string       `json:"jvmArgs"`
	ProgramArgs      string       `json:"programArgs"`
	Notes            string       `json:"notes"`
	IconData         string       `json:"iconData,omitempty"`
	Icon             string       `json:"icon,omitempty"`
	LauncherIconData string       `json:"launcherIconData,omitempty"`
	Color            string       `json:"color,omitempty"`
	NetworkID        string       `json:"networkId,omitempty"`
	NetworkRole      string       `json:"networkRole,omitempty"`
	HasWorlds        bool         `json:"hasWorlds"`
	HasMods          bool         `json:"hasMods"`
	HasPlugins       bool         `json:"hasPlugins"`
	AutoStartP2P     bool         `json:"autoStartP2P"`
	IdleStopMin      int          `json:"idleStopMin"`
	WakeOnJoin       bool         `json:"wakeOnJoin"`
	LastError        string       `json:"lastError,omitempty"`
	CreatedAt        int64        `json:"createdAt"`
	AutoBackup       BackupConfig `json:"autoBackup"`
}

// NewServerRequest — запит на створення нового сервера.
type NewServerRequest struct {
	Core          string  `json:"core"`
	MCVersion     string  `json:"mcVersion"`
	LoaderVer     string  `json:"loaderVer"`
	Name          string  `json:"name"`
	ID            string  `json:"id"`
	Dir           string  `json:"dir"`
	RAMMB         int     `json:"ramMB"`
	Port          int     `json:"port"`
	RequirePort   bool    `json:"requirePort,omitempty"`
	OnlineMode    *bool   `json:"onlineMode,omitempty"`
	CommandBlocks *bool   `json:"commandBlocks,omitempty"`
	MaxPlayers    *int    `json:"maxPlayers,omitempty"`
	MOTD          *string `json:"motd,omitempty"`
	AcceptEULA    bool    `json:"acceptEula"`
	JavaMajor     int     `json:"javaMajor"`
	JvmArgs       string  `json:"jvmArgs"`
	ProgramArgs   string  `json:"programArgs"`
}

// ChangeCoreRequest — запит на зміну ядра/версії вже створеного сервера (вкладка «Налаштування» → «Ядро»).
type ChangeCoreRequest struct {
	Core      string `json:"core"`
	MCVersion string `json:"mcVersion"`
	LoaderVer string `json:"loaderVer"`
	JavaMajor int    `json:"javaMajor"`
}

// CoreDetectResult — результат аналізу папки.
type CoreDetectResult struct {
	Core         string   `json:"core"`
	MCVersion    string   `json:"mcVersion"`
	LoaderVer    string   `json:"loaderVer"`
	JavaMajor    int      `json:"javaMajor"`
	Port         int      `json:"port"`
	Confidence   string   `json:"confidence"`
	Messages     []string `json:"messages"`
	ServerJar    string   `json:"serverJar,omitempty"`
	InstallerJar string   `json:"installerJar,omitempty"`
}

// ServerFolderCheck — результат перевірки ID (імені теки) сервера.
type ServerFolderCheck struct {
	Folder string `json:"folder"`
	Free   bool   `json:"free"`
	Reason string `json:"reason,omitempty"`
}

const maxServerFolderRunes = 120

// SanitizeServerFolder приводить довільний рядок до безпечного імені теки сервера.
func SanitizeServerFolder(s string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case strings.ContainsRune(`<>:"/\|?*`, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r) ||
			r == '-' || r == '_' || r == '.' || r == '(' || r == ')' ||
			r == '+' || r == '&' || r == '\'' || r == '!':
			b.WriteRune(r)
			prevSpace = false
		case unicode.IsSpace(r):
			if !prevSpace && b.Len() > 0 {
				b.WriteRune(' ')
			}
			prevSpace = true
		default:
			if !prevSpace && b.Len() > 0 {
				b.WriteRune('-')
			}
			prevSpace = true
		}
	}
	out := strings.Trim(b.String(), " .")
	if r := []rune(out); len(r) > maxServerFolderRunes {
		out = strings.Trim(string(r[:maxServerFolderRunes]), " .")
	}
	if out == "" {
		return "server"
	}
	if isReservedWindowsName(out) {
		return "srv-" + out
	}
	return out
}

// isReservedWindowsName — імена, заборонені у Windows.
func isReservedWindowsName(name string) bool {
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5",
		"COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5",
		"LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

// ServerConfigPatch — часткове оновлення конфігу сервера.
type ServerConfigPatch struct {
	Name         *string       `json:"name,omitempty"`
	RAMMB        *int          `json:"ramMB,omitempty"`
	JvmArgs      *string       `json:"jvmArgs,omitempty"`
	ProgramArgs  *string       `json:"programArgs,omitempty"`
	Port         *int          `json:"port,omitempty"`
	Icon         *string       `json:"icon,omitempty"`
	Color        *string       `json:"color,omitempty"`
	Notes        *string       `json:"notes,omitempty"`
	JavaMajor    *int          `json:"javaMajor,omitempty"`
	AutoBackup   *BackupConfig `json:"autoBackup,omitempty"`
	AutoStartP2P *bool         `json:"autoStartP2P,omitempty"`
	IdleStopMin  *int          `json:"idleStopMin,omitempty"`
	WakeOnJoin   *bool         `json:"wakeOnJoin,omitempty"`
}

// Store — потоко-безпечне зберігання серверів.
type Store struct {
	mu       sync.RWMutex
	servers  map[string]*Server
	dataDir  string
	scanDirs []string
	extDirs  []string
}

// serverJSON — те, що зберігається в .shaurma/server.json.
type serverJSON = Server

// NewStore створює store і сканує <dataDir>/servers/ для серверів.
func NewStore(dataDir string) *Store {
	s := &Store{
		servers: make(map[string]*Server),
		dataDir: dataDir,
	}
	s.loadExternalDirs()
	s.scanServersDirs()
	return s
}

// externalRegistryPath — реєстр зовнішніх тек серверів.
func (s *Store) externalRegistryPath() string {
	return filepath.Join(s.dataDir, "servers-external.json")
}

// loadExternalDirs читає реєстр зовнішніх тек у пам'ять.
func (s *Store) loadExternalDirs() {
	data, err := os.ReadFile(s.externalRegistryPath())
	if err != nil {
		return
	}
	var dirs []string
	if json.Unmarshal(data, &dirs) != nil {
		return
	}
	s.extDirs = dirs
}

// saveExternalDirs атомарно пише реєстр зовнішніх тек.
func (s *Store) saveExternalDirs() {
	data, err := json.MarshalIndent(s.extDirs, "", "  ")
	if err != nil {
		return
	}
	path := s.externalRegistryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	_ = atomicfile.WriteFile(path, data, 0644)
}

// isManagedDir — тека сервера лежить у стандартній <dataDir>/servers/.
func (s *Store) isManagedDir(dir string) bool {
	base := filepath.Join(s.dataDir, "servers")
	rel, err := filepath.Rel(base, dir)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// registerExternal додає теку сервера в реєстр (якщо вона поза стандартною) і зберігає реєстр на диск.
func (s *Store) registerExternal(dir string) {
	clean := filepath.Clean(dir)
	if s.isManagedDir(clean) {
		return
	}
	for _, d := range s.extDirs {
		if filepath.Clean(d) == clean {
			return
		}
	}
	s.extDirs = append(s.extDirs, clean)
	s.saveExternalDirs()
}

// unregisterExternal прибирає теку з реєстру (сервер видалено/перенесено).
func (s *Store) unregisterExternal(dir string) {
	clean := filepath.Clean(dir)
	out := s.extDirs[:0]
	changed := false
	for _, d := range s.extDirs {
		if filepath.Clean(d) == clean {
			changed = true
			continue
		}
		out = append(out, d)
	}
	if changed {
		s.extDirs = out
		s.saveExternalDirs()
	}
}

// AddScanDir додає додаткову теку для сканування серверів.
func (s *Store) AddScanDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanDirs = append(s.scanDirs, dir)
	s.scanServersDirsLocked()
}

// scanServersDirs сканує <dataDir>/servers/ + додаткові теки на наявність серверів.
func (s *Store) scanServersDirs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanServersDirsLocked()
}

func (s *Store) scanServersDirsLocked() {
	allDirs := []string{}
	serversBase := filepath.Join(s.dataDir, "servers")
	allDirs = append(allDirs, serversBase)
	allDirs = append(allDirs, s.scanDirs...)

	knownIDs := map[string]bool{}
	for id := range s.servers {
		knownIDs[id] = true
	}

	for _, baseDir := range allDirs {
		entries, err := os.ReadDir(baseDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			dir := filepath.Join(baseDir, e.Name())
			jsonPath := filepath.Join(dir, ".shaurma", "server.json")
			raw, err := os.ReadFile(jsonPath)
			if err != nil {
				continue
			}
			var srv Server
			if err := json.Unmarshal(raw, &srv); err != nil {
				continue
			}
			if srv.ID == "" {
				continue
			}
			if !knownIDs[srv.ID] {
				s.servers[srv.ID] = &srv
				knownIDs[srv.ID] = true
			}
		}
	}

	stale := false
	for _, dir := range s.extDirs {
		jsonPath := filepath.Join(dir, ".shaurma", "server.json")
		raw, err := os.ReadFile(jsonPath)
		if err != nil {
			stale = true
			continue
		}
		var srv Server
		if err := json.Unmarshal(raw, &srv); err != nil || srv.ID == "" {
			stale = true
			continue
		}
		if !knownIDs[srv.ID] {
			s.servers[srv.ID] = &srv
			knownIDs[srv.ID] = true
		}
	}
	if stale {
		out := s.extDirs[:0]
		for _, dir := range s.extDirs {
			if _, err := os.Stat(filepath.Join(dir, ".shaurma", "server.json")); err == nil {
				out = append(out, dir)
			}
		}
		s.extDirs = out
		s.saveExternalDirs()
	}
}

// ServerJSONPath повертає шлях до .shaurma/server.json для сервера.
func (s *Store) ServerJSONPath(serverDir string) string {
	return filepath.Join(serverDir, ".shaurma", "server.json")
}

// LoadAll сканує індекс і завантажує всі сервери.
func (s *Store) LoadAll() map[string]*Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]*Server, len(s.servers))
	for id, srv := range s.servers {
		out[id] = srv
	}
	return out
}

// Get повертає сервер за ID.
func (s *Store) Get(id string) (*Server, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	srv, ok := s.servers[id]
	if !ok {
		return nil, fmt.Errorf("сервер не знайдено: %s", id)
	}
	return srv, nil
}

// GetNoErr повертає сервер і прапорець успіху (без помилки) — зручно в циклах, де сервер може бути відсутнім.
func (s *Store) GetNoErr(id string) (*Server, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	srv, ok := s.servers[id]
	return srv, ok
}

// Save зберігає сервер: пише .shaurma/server.json та оновлює індекс.
func (s *Store) Save(srv *Server) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	shaurmaDir := filepath.Join(srv.Dir, ".shaurma")
	if err := os.MkdirAll(shaurmaDir, 0755); err != nil {
		return fmt.Errorf("створення .shaurma: %w", err)
	}

	data, err := json.MarshalIndent(srv, "", "  ")
	if err != nil {
		return fmt.Errorf("серіалізація: %w", err)
	}
	jsonPath := filepath.Join(shaurmaDir, "server.json")
	if err := os.WriteFile(jsonPath, data, 0644); err != nil {
		return fmt.Errorf("запис %s: %w", jsonPath, err)
	}

	s.registerExternal(srv.Dir)

	s.servers[srv.ID] = srv
	return nil
}

// Delete видаляє сервер з індексу (файли сервера НЕ видаляються).
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	srv, ok := s.servers[id]
	if !ok {
		return fmt.Errorf("сервер не знайдено: %s", id)
	}

	jsonPath := filepath.Join(srv.Dir, ".shaurma", "server.json")
	os.Remove(jsonPath)

	s.unregisterExternal(srv.Dir)

	delete(s.servers, id)
	return nil
}

// Refresh сканує теки заново для оновлення списку серверів.
func (s *Store) Refresh() {
	s.scanServersDirs()
}

// CoreLabel повертає локалізовану назву ядра.
func CoreLabel(core string) string {
	switch core {
	case CoreVanilla:
		return "Vanilla"
	case CoreForge:
		return "Forge"
	case CoreNeoForge:
		return "NeoForge"
	case CoreFabric:
		return "Fabric"
	case CoreQuilt:
		return "Quilt"
	case CorePaper:
		return "Paper"
	case CorePurpur:
		return "Purpur"
	case CoreVelocity:
		return "Velocity"
	default:
		return core
	}
}

// HasMods повертає true, якщо ядро підтримує моди.
func HasMods(core string) bool {
	switch core {
	case CoreForge, CoreNeoForge, CoreFabric, CoreQuilt:
		return true
	}
	return false
}

// HasPlugins повертає true, якщо ядро підтримує плагіни.
func HasPlugins(core string) bool {
	switch core {
	case CorePaper, CorePurpur, CoreVelocity:
		return true
	}
	return false
}

// HasWorlds повертає true, якщо сервер має світи (не velocity).
func HasWorlds(core string) bool {
	return core != CoreVelocity
}

// JavaMajorForVersion повертає рекомендований Java major за MC-версією.
func JavaMajorForVersion(mcVersion string) int {
	var major, minor, patch int
	fmt.Sscanf(mcVersion, "%d.%d.%d", &major, &minor, &patch)
	if patch == 0 {
		fmt.Sscanf(mcVersion, "%d.%d", &major, &minor)
	}

	if major >= 26 {
		return 25
	}

	mcVer := minor
	if major != 1 {
		mcVer = major
	}

	switch {
	case mcVer >= 21:
		return 21
	case mcVer == 20 && patch >= 5:
		return 21
	case mcVer == 20:
		return 17
	case mcVer == 19:
		return 17
	case mcVer == 18:
		return 17
	case mcVer == 17:
		return 16
	case mcVer >= 12:
		return 8
	default:
		return 8
	}
}

// CoreForStopCommand повертає команду зупинки для ядра.
func CoreForStopCommand(core string) string {
	if core == CoreVelocity {
		return "end"
	}
	return "stop"
}

// DefaultJVMArgs повертає пресет JVM-аргументів за Java major + RAM.
func DefaultJVMArgs(javaMajor, ramMB int) string {
	if javaMajor >= 25 {
		return fmt.Sprintf("-Xms%dM -Xmx%dM -XX:+UseZGC -XX:+ZGenerational -XX:+AlwaysPreTouch -XX:+UnlockExperimentalVMOptions",
			ramMB, ramMB)
	}
	return fmt.Sprintf(`-Xms%dM -Xmx%dM -XX:+UseG1GC -XX:+ParallelRefProcEnabled -XX:MaxGCPauseMillis=200 -XX:+UnlockExperimentalVMOptions -XX:+DisableExplicitGC -XX:+AlwaysPreTouch -XX:G1NewSizePercent=30 -XX:G1MaxNewSizePercent=40 -XX:G1HeapRegionSize=8M -XX:G1ReservePercent=20 -XX:G1HeapWastePercent=5 -XX:G1MixedGCCountTarget=4 -XX:InitiatingHeapOccupancyPercent=15 -XX:G1MixedGCLiveThresholdPercent=90 -XX:G1RSetUpdatingPauseTimePercent=5 -XX:SurvivorRatio=32 -XX:+PerfDisableSharedMem -XX:MaxTenuringThreshold=1 -Dusing.aikars.flags=https://mcflags.emc.gs -Daikars.new.flags=true`,
		ramMB, ramMB)
}

// DefaultProxyJVMArgs — рекомендовані прапорці Velocity (docs.papermc.io/ velocity/tuning).
func DefaultProxyJVMArgs(ramMB int) string {
	return fmt.Sprintf("-Xms%dM -Xmx%dM -XX:+UseG1GC -XX:G1HeapRegionSize=4M -XX:+UnlockExperimentalVMOptions -XX:+ParallelRefProcEnabled -XX:+AlwaysPreTouch -XX:MaxInlineLevel=15",
		ramMB, ramMB)
}

// NowMs повертає поточний час як Unix milliseconds.
func NowMs() int64 {
	return time.Now().UnixMilli()
}

// NewServerDir — вільна тека для сервера з такою назвою всередині теки лаунчера.
func (a *API) NewServerDir(name string) string {
	base := filepath.Join(a.dataDir, "servers", worldbackup.SafeSegment(name))
	dir := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			return dir
		}
		dir = base + " " + strconv.Itoa(i)
	}
}

// Adopt реєструє готову теку сервера (відновленого з хмари) з відомими параметрами.
func (a *API) Adopt(srv Server) (Server, error) {
	srv.ID = generateID()
	srv.CreatedAt = NowMs()
	return srv, a.store.Save(&srv)
}
