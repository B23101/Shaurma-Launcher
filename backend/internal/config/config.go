package config

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/atomicfile"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/season"
	"shaurma-launcher-backend/internal/store"
	"shaurma-launcher-backend/internal/winbehavior"
)

var DefaultSettings = model.Settings{
	Language:          "uk",
	Accent:            "orange",
	AccentCustom:      "#ff8a00",
	AccentCustom2:     "#ff5e00",
	AccentCustomMode:  "flat",
	Theme:             "dark",
	AnimationsEnabled: true,
	WinterMode:        true,
	WinterStart:       season.DefaultStart,
	WinterEnd:         season.DefaultEnd,
	Font:              "inter",
	AutoUpdate:        true,
	UpdateChannel:     "stable",
	LastUpdateCheck:   "",
	ShowConsole:       false,
	SaveLogs:          true,
	ConfirmOnStop:     true,
	MaxRAM:            4096,

	ConsoleMaxLines:         10000,
	ConsoleInfoColor:        "#8fd3ff",
	ConsoleWarnColor:        "#ffd166",
	ConsoleErrorColor:       "#ff6b6b",
	ConsoleWrap:             false,
	ConsoleAI:               true,
	ConsoleAIKey:            "",
	ConsoleFontSize:         12,
	UIScale:                 100,
	JavaProvider:            "mojang",
	ConsoleFontFamily:       "mono",
	ConsoleFontMode:         "all",
	ConsoleInfoFont:         "mono",
	ConsoleWarnFont:         "mono",
	ConsoleErrorFont:        "mono",
	ConsoleFontPath:         "",
	ShowConsoleOnCrash:      true,
	MaxConcurrentDownloads:  10,
	MaxRetries:              6,
	HTTPTimeoutSec:          60,
	ProxyMode:               "system",
	WindowWidth:             854,
	WindowHeight:            480,
	RecordGameTime:          true,
	ShowRamWarnings:         true,
	WarnUnknownFiles:        true,
	SandboxMode:             "never",
	SandboxNetwork:          true,
	ShowServerWarnings:      true,
	ShowSessionTime:         true,
	ShowGameTimeOnPage:      true,
	TempModsDeleteByDefault: false,
	DiscordRPCEnabled:       true,
	DiscordRPCDetails:       "{pack}",
	CleanupAfterPackDelete:  true,
	DiscordRPCState:         "{list}",
	XboxOnlineNotify:        true,

	SidebarWidth:      220,
	SidebarScale:      1.0,
	SidebarOnlyPinned: false,
	ThemeCustomBg:     "#0f0f0f",
	ThemeCustomCard:   "#161616",
	ThemeCustomText:   "#ffffff",

	CurseForgeAPIKey:         "",
	UseModrinthForBlocked:    true,
	HardwareAcceleration:     true,
	UseDedicatedGPU:          true,
	PerformanceMode:          false,
	InactiveWindowMode:       "freeze",
	LowMemoryMode:            false,
	StartupMode:              winbehavior.Defaults().StartupMode,
	CloseAction:              winbehavior.Defaults().CloseAction,
	MinimizeAction:           winbehavior.Defaults().MinimizeAction,
	GameLaunchAction:         winbehavior.Defaults().GameLaunchAction,
	GameLaunchDelaySec:       winbehavior.Defaults().GameLaunchDelaySec,
	GameExitAction:           winbehavior.Defaults().GameExitAction,
	RestoreOnCrash:           winbehavior.Defaults().RestoreOnCrash,
	DisableModSuggestions:    false,
	AllowAlphaBetaModUpdates: false,

	NotifyEnabled:         true,
	NotifyDurationSec:     7,
	NotifyDnd:             false,
	ChatMuteAll:           false,
	ChatMuteSound:         false,
	MutedChats:            []string{},
	NotifyProfileActivity: true,
	NotifyFriendServers:   true,
	NotifyRemoteControl:   true,
}

type Manager struct {
	mu               sync.RWMutex
	settings         model.Settings
	accounts         []model.Account
	agentAccounts    []model.Account
	st               *store.Store
	dir              string
	installDir       string
	instDirOverride  string
	javaDirOverride  string
	cacheDirOverride string
	logsDirOverride  string
}

// inFlatpak — лаунчер працює в пісочниці Flatpak.
func inFlatpak() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if os.Getenv("FLATPAK_ID") != "" {
		return true
	}
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

// flatpakDataBaseDir — папка даних лаунчера у Flatpak: $XDG_DATA_HOME/.shaurm
// (~/.var/app/<id>/data/.shaurm). Лише ця гілка домашньої теки переживає перезапуск
// пісочниці й видима для хоста; решта $HOME у Flatpak — тимчасова.
func flatpakDataBaseDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, ".shaurm")
}

// lostFlatpakHomePath — чи веде шлях у $HOME/.shaurm всередині Flatpak:
// там нічого не живе між запусками, тож його треба ігнорувати.
func lostFlatpakHomePath(p string) bool {
	if p == "" || !inFlatpak() {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	lost := filepath.Clean(filepath.Join(home, ".shaurm"))
	p = filepath.Clean(p)
	return p == lost || strings.HasPrefix(p, lost+string(filepath.Separator))
}

// defaultBaseDir — системний дефолт папки даних лаунчера.
func defaultBaseDir() string {
	if inFlatpak() {
		return flatpakDataBaseDir()
	}
	var dir string
	if os.Getenv("OS") == "Windows_NT" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			dir = filepath.Join(appdata, ".shaurm")
		}
	}
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".shaurm")
	}
	return dir
}

// NewManager визначає папку даних лаунчера.
func NewManager(installDir string) *Manager {
	m := &Manager{dir: defaultBaseDir(), settings: DefaultSettings, installDir: installDir}
	m.loadLocationConfig()
	return m
}

func (m *Manager) LocationConfigFile() string {
	if m.installDir != "" {
		return filepath.Join(m.installDir, "launcher-location.json")
	}
	if os.Getenv("OS") == "Windows_NT" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "ShaurmLauncher", "launcher-location.json")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "shaurm-launcher", "launcher-location.json")
}

// legacyLocationConfigFile — запасне розташування launcher-location.json, звідки його переносить міграція.
func (m *Manager) legacyLocationConfigFile() string {
	if os.Getenv("OS") == "Windows_NT" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "ShaurmLauncher", "launcher-location.json")
		}
	}
	return ""
}

func (m *Manager) loadLocationConfig() {
	path := m.LocationConfigFile()
	data, err := os.ReadFile(path)
	if err != nil {
		legacy := m.legacyLocationConfigFile()
		if legacy == "" || legacy == path {
			return
		}
		data, err = os.ReadFile(legacy)
		if err != nil {
			return
		}
		if tmp := path + ".tmp"; os.MkdirAll(filepath.Dir(path), 0755) == nil {
			if os.WriteFile(tmp, data, 0644) == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
	var loc struct {
		BaseDir       string `json:"baseDir"`
		Installations string `json:"installations"`
		Java          string `json:"java"`
		Cache         string `json:"cache"`
		Logs          string `json:"logs"`
	}
	if err := json.Unmarshal(data, &loc); err != nil {
		return
	}
	if loc.BaseDir != "" && !lostFlatpakHomePath(loc.BaseDir) {
		m.dir = loc.BaseDir
	}
	for _, p := range []*string{&loc.Installations, &loc.Java, &loc.Cache, &loc.Logs} {
		if lostFlatpakHomePath(*p) {
			*p = ""
		}
	}
	m.instDirOverride = loc.Installations
	m.javaDirOverride = loc.Java
	m.cacheDirOverride = loc.Cache
	m.logsDirOverride = loc.Logs
}

// SaveLocationConfig пише baseDir + кастомні підтеки у launcher-location.json.
func (m *Manager) SaveLocationConfig(baseDir, installations, javaDir, cacheDir, logsDir string) error {
	if baseDir == "" {
		baseDir = m.dir
	}
	data, err := json.MarshalIndent(map[string]string{
		"baseDir":       baseDir,
		"installations": installations,
		"java":          javaDir,
		"cache":         cacheDir,
		"logs":          logsDir,
	}, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(m.LocationConfigFile(), data, 0o644)
}

func (m *Manager) Dir() string { return m.dir }

// InstallDir повертає реальну теку встановлення лаунчера.
func (m *Manager) InstallDir() string { return m.installDir }

// Store повертає SQLite-сховище (nil, якщо базу не вдалось відкрити).
func (m *Manager) Store() *store.Store { return m.st }

// DefaultBaseDir — системний дефолт папки даних лаунчера.
func (m *Manager) DefaultBaseDir() string { return defaultBaseDir() }

// FolderPaths повертає поточні шляхи всіх тек лаунчера для вкладки «Теки та шляхи».
func (m *Manager) FolderPaths() model.FolderPaths {
	return model.FolderPaths{
		BaseDir:             m.dir,
		Installations:       m.InstancesDir(),
		Java:                m.JavaDir(),
		Cache:               m.CacheDir(),
		Logs:                m.LogsDir(),
		Config:              m.ConfigDir(),
		InstallationsCustom: m.customDirFor("installations"),
		JavaCustom:          m.customDirFor("java"),
		CacheCustom:         m.customDirFor("cache"),
		LogsCustom:          m.customDirFor("logs"),
		DefaultBaseDir:      m.DefaultBaseDir(),
	}
}

// SetAppDir змінює папку даних лаунчера на вибрану користувачем теку і зберігає її у launcher-location.json.
func (m *Manager) SetAppDir(newDir string) error {
	if newDir == "" {
		return fmt.Errorf("порожня папка даних")
	}
	oldDir := m.dir
	m.dir = newDir
	if err := m.EnsureDirs(); err != nil {
		return err
	}
	oldInstDef := filepath.Join(oldDir, "installations")
	if samePathCleaned(m.settings.InstanceDir, oldInstDef) {
		m.settings.InstanceDir = filepath.Join(newDir, "installations")
	}
	oldJavaDef := filepath.Join(oldDir, "java")
	if samePathCleaned(m.settings.JavaPath, oldJavaDef) {
		m.settings.JavaPath = filepath.Join(newDir, "java")
	}
	return m.SaveLocationConfig(newDir, m.instDirOverride, m.javaDirOverride, m.cacheDirOverride, m.logsDirOverride)
}

// SetFolderPaths збережено лише для сумісності зі старим wizard-флоу.
func (m *Manager) SetFolderPaths(installations, javaDir string) error {
	return nil
}

// SetFolderPath змінює одну теку лаунчера за іменем (kind).
func (m *Manager) SetFolderPath(kind, path string) error {
	switch kind {
	case "baseDir":
		return m.SetAppDir(path)
	case "installations", "java", "cache", "logs":
		return fmt.Errorf("%s завжди всередині папки даних лаунчера — змінюється лише сама папка даних (.shaurm)", kind)
	default:
		return fmt.Errorf("невідома тека: %s", kind)
	}
}

// samePathCleaned порівнює два шляхи нормалізовано.
func samePathCleaned(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// customDirFor повертає кастомну теку підтеки ("" = дефолтна похідна baseDir).
func (m *Manager) customDirFor(kind string) string {
	var override, s string
	switch kind {
	case "installations":
		override, s = m.instDirOverride, m.settings.InstanceDir
	case "java":
		override, s = m.javaDirOverride, m.settings.JavaPath
	case "cache":
		override = m.cacheDirOverride
	}
	var custom string
	if override != "" {
		custom = override
	} else if s != "" {
		def := filepath.Join(m.dir, kind)
		if !samePathCleaned(s, def) {
			custom = s
		}
	}
	if custom != "" && dirExists(custom) && !lostFlatpakHomePath(custom) {
		return custom
	}
	return ""
}

// dirExists — чи існує шлях на диску (для fail-safe кастомних тек).
func dirExists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// CustomInstancesDir / CustomJavaDir.
func (m *Manager) CustomInstancesDir() string { return m.customDirFor("installations") }
func (m *Manager) CustomJavaDir() string      { return m.customDirFor("java") }

// ClearCustomDirs прибирає кастомні override-шляхи з launcher-location.json.
func (m *Manager) ClearCustomDirs() error {
	m.instDirOverride = ""
	m.javaDirOverride = ""
	m.cacheDirOverride = ""
	m.logsDirOverride = ""
	return m.SaveLocationConfig(m.dir, "", "", "", "")
}

// FolderDir повертає ефективну теку за іменем (kind): з урахуванням кастомних шляхів користувача.
func (m *Manager) FolderDir(kind string) string {
	switch kind {
	case "baseDir":
		return m.dir
	case "installations":
		return m.InstancesDir()
	case "java":
		return m.JavaDir()
	case "cache":
		return m.CacheDir()
	case "logs":
		return m.LogsDir()
	}
	return ""
}

func (m *Manager) CacheDir() string {
	if c := m.customDirFor("cache"); c != "" {
		return c
	}
	return filepath.Join(m.dir, "cache")
}

// LogsDir — тека логів лаунчера (launcher.log, launcher-errors.json).
func (m *Manager) LogsDir() string {
	return filepath.Join(m.ConfigDir(), "logs")
}

// ConfigDir — стабільна тека конфігурації лаунчера.
func (m *Manager) ConfigDir() string {
	return filepath.Dir(m.LocationConfigFile())
}

// SettingsPath / AccountsPath / SetupProgressPath.
func (m *Manager) SettingsPath() string { return filepath.Join(m.ConfigDir(), "settings.json") }
func (m *Manager) AccountsPath() string { return filepath.Join(m.ConfigDir(), "accounts.json") }
func (m *Manager) SetupProgressPath() string {
	return filepath.Join(m.ConfigDir(), "setup-progress.json")
}

// InstancesDir — тека збірок лаунчера.
func (m *Manager) InstancesDir() string {
	if c := m.customDirFor("installations"); c != "" {
		return c
	}
	return filepath.Join(m.dir, "installations")
}

// ShaurmaPacksDir — тека Shaurma-збірок (окремо від кастомних).
func (m *Manager) ShaurmaPacksDir() string {
	return filepath.Join(m.InstancesDir(), "shaurma_packs")
}

// JavaDir — власна тека вбудованої Java лаунчера.
func (m *Manager) JavaDir() string {
	if c := m.customDirFor("java"); c != "" {
		return c
	}
	return filepath.Join(m.dir, "java")
}

// JavaExePath — шлях до виконуваного файлу вбудованої Java (javaw.exe на Windows, java деінде).
func (m *Manager) JavaExePath() string {
	return filepath.Join(m.JavaDir(), "bin", javaExeNameFor(runtime.GOOS))
}

func (m *Manager) EnsureDirs() error {
	for _, d := range []string{m.dir, m.InstancesDir(), m.CacheDir(), m.LogsDir(), m.JavaDir(), m.ConfigDir()} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return err
		}
		MarkNotIndexed(d)
	}
	return nil
}

// migrateConfigFiles переносить конфігурацію зі старої папки даних (baseDir).
func (m *Manager) migrateConfigFiles() {
	names := []string{"settings.json", "setup-progress.json", "accounts.json"}
	for _, name := range names {
		old := filepath.Join(m.dir, name)
		if _, err := os.Stat(old); err != nil {
			continue
		}
		if err := os.MkdirAll(m.ConfigDir(), 0755); err != nil {
			continue
		}
		dest := filepath.Join(m.ConfigDir(), name)
		if _, err := os.Stat(dest); err == nil {
			os.Remove(old)
			continue
		}
		os.Rename(old, dest)
	}

	legacy := m.legacyLocationConfigFile()
	if legacy != "" && legacy != m.LocationConfigFile() {
		cfgDest := m.LocationConfigFile()
		if _, err := os.Stat(cfgDest); err != nil && m.installDir != "" {
			if data, err := os.ReadFile(legacy); err == nil {
				if os.MkdirAll(filepath.Dir(cfgDest), 0755) == nil {
					_ = os.WriteFile(cfgDest, data, 0644)
				}
			}
		}
		legacyDB := filepath.Join(filepath.Dir(legacy), "shaurma.db")
		dbDest := filepath.Join(m.ConfigDir(), "shaurma.db")
		if _, err := os.Stat(dbDest); err != nil && m.installDir != "" {
			if _, err := os.Stat(legacyDB); err == nil {
				if os.MkdirAll(m.ConfigDir(), 0755) == nil {
					_ = os.Rename(legacyDB, dbDest)
				}
			}
		}
	}
}

// ResolveJavaExe перетворює збережений javaPath (тека Java або сам виконуваний файл) у шлях до
// виконуваного файлу для запуску гри: javaw.exe на Windows, java на Linux і macOS.
func (m *Manager) ResolveJavaExe(path string) string {
	if path == "" {
		return m.JavaExePath()
	}
	// Просто ім'я команди (напр. "java") — шукаємо в PATH, як це зробила б консоль.
	if !strings.ContainsAny(path, `/\`) && !fileExists(path) {
		if found, err := exec.LookPath(path); err == nil {
			if abs, err := filepath.Abs(found); err == nil {
				found = abs
			}
			path = found
		}
	}
	return resolveJavaExeFor(runtime.GOOS, path)
}

func resolveJavaExeFor(goos, path string) string {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "javaw.exe":
		return path
	case "java.exe":
		// javaw.exe не відкриває вікно консолі; java.exe лишаємо, якщо javaw.exe поруч немає.
		if w := filepath.Join(filepath.Dir(path), "javaw.exe"); fileExists(w) {
			return w
		}
		return path
	case "java":
		if goos != "windows" {
			return path
		}
	}
	if goos != "windows" && fileExists(path) {
		return path
	}
	exe := javaExeNameFor(goos)
	if goos == "darwin" {
		// JDK на macOS: Foo.jdk/Contents/Home/bin/java.
		if p := filepath.Join(path, "Contents", "Home", "bin", exe); fileExists(p) {
			return p
		}
	}
	return filepath.Join(path, "bin", exe)
}

// javaExeNameFor — ім'я виконуваного файлу JVM для гри на ОС goos.
func javaExeNameFor(goos string) string {
	if goos == "windows" {
		return "javaw.exe"
	}
	return "java"
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// openStore відкриває SQLite-базу в стабільній теці конфігурації (ConfigDir/shaurma.db).
func (m *Manager) openStore() {
	st, err := store.Open(m.ConfigDir(), m.InstancesDir())
	if err != nil {
		log.Printf("store: не вдалось відкрити JSON store: %v — лаунчер працює у пам'яті без збереження", err)
		m.st = nil
		return
	}
	st.SetShaurmaInstancesDir(m.ShaurmaPacksDir())
	st.MigrateFromSQLiteIfAvailable(m.ConfigDir())
	st.MigrateCustomPacksToInstance()
	st.MigratePlaytimeSessionsToInstances()
	st.CleanupStaleFields()
	st.RefreshKnownShaurmaIDs()
	st.ScanAndRegisterInstances()
	m.st = st
}

func (m *Manager) Load() error {
	m.migrateConfigFiles()
	m.EnsureDirs()
	m.openStore()
	if err := m.loadSettings(); err != nil {
		m.settings = DefaultSettings
	}
	m.normalize()
	m.loadAccounts()
	return nil
}

func (m *Manager) loadSettings() error {
	if m.st == nil {
		return fmt.Errorf("SQLite-сховище недоступне")
	}
	raw, ok, err := m.st.GetSettingsRaw()
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrNotExist
	}
	var rawMap map[string]json.RawMessage
	_ = json.Unmarshal([]byte(raw), &rawMap)
	settings := DefaultSettings
	settings.MutedChats = []string{}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return err
	}
	m.settings = settings
	if rawMap != nil {
		migrateWindowBehavior(&m.settings, rawMap)
	}
	return nil
}

func migrateWindowBehavior(s *model.Settings, raw map[string]json.RawMessage) {
	w := winbehavior.MigrateLegacy(raw, windowSettingsOf(*s))
	applyWindowSettings(s, w)
}

func windowSettingsOf(s model.Settings) winbehavior.Settings {
	return winbehavior.Settings{
		StartupMode:        s.StartupMode,
		CloseAction:        s.CloseAction,
		MinimizeAction:     s.MinimizeAction,
		GameLaunchAction:   s.GameLaunchAction,
		GameLaunchDelaySec: s.GameLaunchDelaySec,
		GameExitAction:     s.GameExitAction,
		RestoreOnCrash:     s.RestoreOnCrash,
	}
}

func applyWindowSettings(s *model.Settings, w winbehavior.Settings) {
	s.StartupMode = w.StartupMode
	s.CloseAction = w.CloseAction
	s.MinimizeAction = w.MinimizeAction
	s.GameLaunchAction = w.GameLaunchAction
	s.GameLaunchDelaySec = w.GameLaunchDelaySec
	s.GameExitAction = w.GameExitAction
	s.RestoreOnCrash = w.RestoreOnCrash
}

// WindowSettings повертає налаштування вікна для чистих функцій рішень (internal/winbehavior).
func WindowSettings(s model.Settings) winbehavior.Settings { return windowSettingsOf(s) }

// normalize доповнює налаштування дефолтними значеннями для полів.
func (m *Manager) normalize() {
	s := &m.settings
	if !season.Valid(s.WinterStart) {
		s.WinterStart = season.DefaultStart
	}
	if !season.Valid(s.WinterEnd) {
		s.WinterEnd = season.DefaultEnd
	}
	if s.Language == "" {
		s.Language = DefaultSettings.Language
	}
	if s.Accent == "" {
		s.Accent = DefaultSettings.Accent
	}
	if s.Theme == "" {
		s.Theme = DefaultSettings.Theme
	}
	if s.Font == "" {
		s.Font = DefaultSettings.Font
	}
	if s.Font == "custom" && s.FontPath == "" {
		s.Font = DefaultSettings.Font
	}
	if s.InstanceDir == "" || lostFlatpakHomePath(s.InstanceDir) {
		s.InstanceDir = m.InstancesDir()
	}
	if s.JavaPath == "" || lostFlatpakHomePath(s.JavaPath) {
		s.JavaPath = m.JavaDir()
	}
	if strings.HasSuffix(s.JavaPath, "javaw.exe") {
		s.JavaPath = filepath.Dir(filepath.Dir(s.JavaPath))
	}
	if s.MaxRAM <= 0 {
		s.MaxRAM = DefaultSettings.MaxRAM
	}
	if s.UpdateChannel == "" {
		s.UpdateChannel = DefaultSettings.UpdateChannel
	}
	applyWindowSettings(s, winbehavior.Normalize(windowSettingsOf(*s)))
	if s.SidebarWidth < 220 {
		s.SidebarWidth = DefaultSettings.SidebarWidth
	}
	if s.SidebarWidth > 400 {
		s.SidebarWidth = 400
	}
	if s.SidebarScale <= 0 {
		s.SidebarScale = DefaultSettings.SidebarScale
	}
	if s.SidebarScale > 1.5 {
		s.SidebarScale = 1.5
	}
	s.SidebarHideCreate = normalizeSidebarHide(s.SidebarHideCreate)
	s.SidebarHideSwitch = normalizeSidebarHide(s.SidebarHideSwitch)
	if s.ThemeCustomBg == "" {
		s.ThemeCustomBg = DefaultSettings.ThemeCustomBg
	}
	if s.ThemeCustomCard == "" {
		s.ThemeCustomCard = DefaultSettings.ThemeCustomCard
	}
	if s.ThemeCustomText == "" {
		s.ThemeCustomText = DefaultSettings.ThemeCustomText
	}
	if len(s.ThemeCustomExtra) > 2048 || (s.ThemeCustomExtra != "" && !json.Valid([]byte(s.ThemeCustomExtra))) {
		s.ThemeCustomExtra = ""
	}
	if s.AccentCustom == "" {
		s.AccentCustom = DefaultSettings.AccentCustom
	}
	if s.AccentCustom2 == "" {
		s.AccentCustom2 = DefaultSettings.AccentCustom2
	}
	switch s.InactiveWindowMode {
	case "freeze", "memory", "off":
	default:
		s.InactiveWindowMode = DefaultSettings.InactiveWindowMode
	}
	if s.AccentCustomMode != "gradient" && s.AccentCustomMode != "flat" {
		s.AccentCustomMode = DefaultSettings.AccentCustomMode
	}
	if s.ConsoleMaxLines <= 0 {
		s.ConsoleMaxLines = DefaultSettings.ConsoleMaxLines
	}
	if s.ConsoleInfoColor == "" {
		s.ConsoleInfoColor = DefaultSettings.ConsoleInfoColor
	}
	if s.ConsoleWarnColor == "" {
		s.ConsoleWarnColor = DefaultSettings.ConsoleWarnColor
	}
	if s.ConsoleErrorColor == "" {
		s.ConsoleErrorColor = DefaultSettings.ConsoleErrorColor
	}
	if s.ConsoleFontSize <= 0 {
		s.ConsoleFontSize = DefaultSettings.ConsoleFontSize
	}
	if s.UIScale == 0 {
		s.UIScale = DefaultSettings.UIScale
	}
	s.UIScale = ClampUIScale(s.UIScale)
	if s.SandboxMode != "unknown" && s.SandboxMode != "always" {
		s.SandboxMode = "never"
	}
	if !ValidJavaProvider(s.JavaProvider) {
		s.JavaProvider = DefaultSettings.JavaProvider
	}
	if s.ConsoleFontFamily == "" {
		s.ConsoleFontFamily = DefaultSettings.ConsoleFontFamily
	}
	if s.ConsoleFontMode == "" {
		s.ConsoleFontMode = DefaultSettings.ConsoleFontMode
	}
	if s.NotifyDurationSec <= 0 {
		s.NotifyDurationSec = DefaultSettings.NotifyDurationSec
	}
	if s.NotifyDurationSec < notifyDurationRange.min {
		s.NotifyDurationSec = notifyDurationRange.min
	}
	if s.NotifyDurationSec > notifyDurationRange.max {
		s.NotifyDurationSec = notifyDurationRange.max
	}
	if s.DiscordRPCDetails == "" {
		s.DiscordRPCDetails = DefaultSettings.DiscordRPCDetails
	}
	if s.DiscordRPCState == "" {
		s.DiscordRPCState = DefaultSettings.DiscordRPCState
	}
	if s.ConsoleInfoFont == "" {
		s.ConsoleInfoFont = DefaultSettings.ConsoleInfoFont
	}
	if s.ConsoleWarnFont == "" {
		s.ConsoleWarnFont = DefaultSettings.ConsoleWarnFont
	}
	if s.ConsoleErrorFont == "" {
		s.ConsoleErrorFont = DefaultSettings.ConsoleErrorFont
	}
	if s.MaxConcurrentDownloads <= 0 {
		s.MaxConcurrentDownloads = DefaultSettings.MaxConcurrentDownloads
	}
	if s.MaxRetries <= 0 {
		s.MaxRetries = DefaultSettings.MaxRetries
	}
	if s.ProxyMode == "" {
		s.ProxyMode = DefaultSettings.ProxyMode
	}
	if s.HTTPTimeoutSec <= 0 {
		s.HTTPTimeoutSec = DefaultSettings.HTTPTimeoutSec
	}
	if s.WindowWidth <= 0 {
		s.WindowWidth = DefaultSettings.WindowWidth
	}
	if s.WindowHeight <= 0 {
		s.WindowHeight = DefaultSettings.WindowHeight
	}
}

func (m *Manager) SaveSettings() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.st == nil {
		return nil
	}
	data, err := json.Marshal(m.settings)
	if err != nil {
		return err
	}
	return m.st.SaveSettingsRaw(string(data))
}

func (m *Manager) GetSettings() model.Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Manager) UpdateSettings(s model.Settings) error {
	m.mu.Lock()
	m.settings = s
	m.normalize()
	m.mu.Unlock()
	return m.SaveSettings()
}

// GetMinecraftDefaults повертає збережені дефолтні налаштування гри.
func (m *Manager) GetMinecraftDefaults() model.MinecraftDefaults {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.st == nil {
		return model.DefaultMinecraftDefaults()
	}
	raw, ok, err := m.st.GetMinecraftDefaultsRaw()
	if err != nil || !ok {
		return model.DefaultMinecraftDefaults()
	}
	var d model.MinecraftDefaults
	if json.Unmarshal([]byte(raw), &d) != nil {
		return model.DefaultMinecraftDefaults()
	}
	model.NormalizeMinecraftDefaults(&d)
	return d
}

// SaveMinecraftDefaults зберігає дефолтні налаштування гри у SQLite.
func (m *Manager) SaveMinecraftDefaults(d model.MinecraftDefaults) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st == nil {
		return nil
	}
	model.NormalizeMinecraftDefaults(&d)
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return m.st.SaveMinecraftDefaultsRaw(string(data))
}

func (m *Manager) loadAccounts() {
	if m.st == nil {
		m.accounts = []model.Account{}
		return
	}
	accounts, err := m.st.LoadAccounts()
	if err != nil {
		m.accounts = []model.Account{}
		return
	}
	m.accounts = accounts
}

func (m *Manager) SaveAccounts() error {
	if m.st == nil {
		return nil
	}
	return m.st.SaveAccounts(m.accounts)
}

func (m *Manager) GetAccounts() []model.Account {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.agentAccounts) > 0 {
		out := make([]model.Account, 0, len(m.accounts)+len(m.agentAccounts))
		out = append(out, m.accounts...)
		return append(out, m.agentAccounts...)
	}
	if m.accounts == nil {
		return []model.Account{}
	}
	return m.accounts
}

// GetUserAccounts — лише акаунти гравця (без внутрішніх акаунтів ШІ-агента); для UI.
func (m *Manager) GetUserAccounts() []model.Account {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.accounts == nil {
		return []model.Account{}
	}
	return m.accounts
}

// SetAgentAccount реєструє внутрішній акаунт ШІ-агента тільки в пам'яті.
func (m *Manager) SetAgentAccount(a model.Account) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.agentAccounts {
		if m.agentAccounts[i].ID == a.ID {
			m.agentAccounts[i] = a
			return
		}
	}
	m.agentAccounts = append(m.agentAccounts, a)
}

// GetAccountByID повертає акаунт за ID.
func (m *Manager) GetAccountByID(id string) (model.Account, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, a := range m.accounts {
		if a.ID == id {
			return a, true
		}
	}
	for _, a := range m.agentAccounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.Account{}, false
}

// AddAccount додає акаунт або замінює наявний із тим самим ID і робить його активним.
func (m *Manager) AddAccount(a model.Account) error {
	m.mu.Lock()
	replaced := false
	for i := range m.accounts {
		if m.accounts[i].ID == a.ID {
			m.accounts[i] = a
			replaced = true
			break
		}
	}
	if !replaced {
		m.accounts = append(m.accounts, a)
	}
	m.settings.ActiveAccountID = a.ID
	m.mu.Unlock()
	if err := m.SaveAccounts(); err != nil {
		return err
	}
	return m.SaveSettings()
}

// ActiveAccount повертає обраний для гри акаунт.
func (m *Manager) ActiveAccount() model.Account {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.accounts) == 0 {
		return model.Account{}
	}
	for _, a := range m.accounts {
		if a.ID == m.settings.ActiveAccountID {
			return a
		}
	}
	return m.accounts[0]
}

// SetActiveAccountID зберігає обраний акаунт у settings.json (переживає перезапуск).
func (m *Manager) SetActiveAccountID(id string) error {
	m.mu.Lock()
	m.settings.ActiveAccountID = id
	m.mu.Unlock()
	return m.SaveSettings()
}

// UpdateAccount замінює акаунт з тим самим ID.
func (m *Manager) UpdateAccount(a model.Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.accounts {
		if m.accounts[i].ID == a.ID {
			m.accounts[i] = a
			return m.SaveAccounts()
		}
	}
	return nil
}

// ReplaceAccountID замінює акаунт зі старим ID на новий запис.
func (m *Manager) ReplaceAccountID(oldID string, newAccount model.Account) error {
	m.mu.Lock()
	found := false
	for i := range m.accounts {
		if m.accounts[i].ID == oldID {
			m.accounts[i] = newAccount
			found = true
			break
		}
	}
	if found && m.settings.ActiveAccountID == oldID {
		m.settings.ActiveAccountID = newAccount.ID
	}
	m.mu.Unlock()
	if !found {
		return fmt.Errorf("акаунт %s не знайдено", oldID)
	}
	if err := m.SaveAccounts(); err != nil {
		return err
	}
	return m.SaveSettings()
}

func (m *Manager) RemoveAccount(id string) error {
	m.mu.Lock()
	for i, a := range m.accounts {
		if a.ID == id {
			m.accounts = append(m.accounts[:i], m.accounts[i+1:]...)
			break
		}
	}
	if m.settings.ActiveAccountID == id {
		m.settings.ActiveAccountID = ""
	}
	m.mu.Unlock()
	if err := m.SaveAccounts(); err != nil {
		return err
	}
	return m.SaveSettings()
}

// ReorderAccounts змінює порядок акаунтів відповідно до ids.
func (m *Manager) ReorderAccounts(ids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	byID := make(map[string]model.Account, len(m.accounts))
	for _, a := range m.accounts {
		byID[a.ID] = a
	}
	ordered := make([]model.Account, 0, len(m.accounts))
	seen := make(map[string]bool, len(m.accounts))
	for _, id := range ids {
		a, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		ordered = append(ordered, a)
	}
	for _, a := range m.accounts {
		if !seen[a.ID] {
			ordered = append(ordered, a)
		}
	}
	m.accounts = ordered
	return m.SaveAccounts()
}

func (m *Manager) IsFirstRun() bool {
	if m.st != nil {
		_, ok, err := m.st.GetSettingsRaw()
		if err == nil {
			return !ok
		}
	}
	_, err := os.Stat(m.SettingsPath())
	return os.IsNotExist(err)
}

func (m *Manager) SetupComplete(s model.Settings) error {
	s.InstanceDir = m.InstancesDir()
	s.JavaPath = m.JavaDir()
	m.mu.Lock()
	m.settings = s
	m.normalize()
	m.mu.Unlock()
	if err := m.SaveSettings(); err != nil {
		return err
	}
	if m.st != nil {
		_ = m.st.DeleteSetupProgress()
	}
	return nil
}

// SaveSetupProgress пишеться при кожній зміні кроку/поля майстра.
func (m *Manager) SaveSetupProgress(p model.SetupProgress) error {
	if m.st == nil {
		return nil
	}
	return m.st.SaveSetupProgress(p)
}

// LoadSetupProgress повертає збережений крок майстра.
func (m *Manager) LoadSetupProgress() (model.SetupProgress, error) {
	var p model.SetupProgress
	if m.st == nil {
		return p, nil
	}
	p, ok, err := m.st.LoadSetupProgress()
	if err != nil || !ok {
		return model.SetupProgress{}, nil
	}
	return p, nil
}

// Записується час, проведений у кожній збірці, якщо увімкнено RecordGameTime.
func (m *Manager) GetPlaytime() map[string]int64 {
	if m.st == nil {
		return map[string]int64{}
	}
	pt, err := m.st.LoadPlaytime()
	if err != nil || pt == nil {
		return map[string]int64{}
	}
	return pt
}

// AddPlaytime додає секунди до збірки з вказаним ID.
func (m *Manager) AddPlaytime(instanceID string, seconds int64) error {
	if m.st == nil {
		return nil
	}
	return m.st.AddPlaytime(instanceID, seconds)
}

// AddPlaytimeSession записує одну завершену ігрову сесію.
func (m *Manager) AddPlaytimeSession(instanceID, accountID, accountName string, seconds int64, startedAt time.Time) error {
	if m.st == nil || seconds <= 0 {
		return nil
	}
	return m.st.AddPlaytimeSession(instanceID, accountID, accountName, seconds, startedAt)
}

// CompactPlaytime згортає сесії старші за store.PlaytimeCompactAfter у місячні підсумки.
func (m *Manager) CompactPlaytime() (int, error) {
	if m.st == nil {
		return 0, nil
	}
	return m.st.CompactPlaytimeSessions(time.Now().Add(-store.PlaytimeCompactAfter))
}

// LoadAllPlaytimeSessions повертає всі ігрові сесії (усі збірки, усі ніки).
func (m *Manager) LoadAllPlaytimeSessions() ([]store.PlaytimeSession, error) {
	if m.st == nil {
		return nil, nil
	}
	return m.st.LoadPlaytimeSessions("")
}

// GetAnalytics рахує повний знімок аналітики ігрового часу з таблиці сесій.
func (m *Manager) GetAnalytics(accountName string) (model.AnalyticsSummary, error) {
	var out model.AnalyticsSummary
	if m.st == nil {
		return out, nil
	}
	recs, err := m.st.LoadPlaytimeSessions(accountName)
	if err != nil {
		return out, err
	}

	now := time.Now()

	days := make([]time.Time, 7)
	for i := range days {
		d := now.AddDate(0, 0, i-6)
		days[i] = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
	}
	weeks := make([]time.Time, 12)
	for i := range weeks {
		w := now.AddDate(0, 0, (i-11)*7)
		wd := int(w.Weekday())
		if wd == 0 {
			wd = 7
		}
		start := w.AddDate(0, 0, -(wd - 1))
		weeks[i] = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	}
	months := make([]time.Time, 12)
	for i := range months {
		months[i] = time.Date(now.Year(), now.Month()-time.Month(11-i), 1, 0, 0, 0, 0, now.Location())
	}
	years := make([]time.Time, 8)
	for i := range years {
		years[i] = time.Date(now.Year()-7+i, 1, 1, 0, 0, 0, 0, now.Location())
	}

	bucketOf := func(starts []time.Time, t time.Time) int {
		if t.Before(starts[0]) {
			return -1
		}
		idx := 0
		for i, s := range starts {
			if !t.Before(s) {
				idx = i
			}
		}
		return idx
	}

	daySec := make([]int64, len(days))
	weekSec := make([]int64, len(weeks))
	monthSec := make([]int64, len(months))
	yearSec := make([]int64, len(years))

	byInstance := map[string]*model.AnalyticsInstance{}
	for _, r := range recs {
		n := r.Sessions
		if n <= 0 {
			n = 1
		}
		out.TotalSeconds += r.Seconds
		out.TotalSessions += n
		if i := bucketOf(days, r.StartedAt); i >= 0 {
			daySec[i] += r.Seconds
		}
		if i := bucketOf(weeks, r.StartedAt); i >= 0 {
			weekSec[i] += r.Seconds
		}
		if i := bucketOf(months, r.StartedAt); i >= 0 {
			monthSec[i] += r.Seconds
		}
		if i := bucketOf(years, r.StartedAt); i >= 0 {
			yearSec[i] += r.Seconds
		}

		ai := byInstance[r.InstanceID]
		if ai == nil {
			ai = &model.AnalyticsInstance{InstanceID: r.InstanceID}
			byInstance[r.InstanceID] = ai
		}
		ai.Seconds += r.Seconds
		ai.Sessions += n
	}

	out.Last7Days = make([]model.AnalyticsPoint, len(days))
	for i, d := range days {
		out.Last7Days[i] = model.AnalyticsPoint{Start: d.Format("2006-01-02"), Seconds: daySec[i]}
	}
	out.Weeks = make([]model.AnalyticsPoint, len(weeks))
	for i, w := range weeks {
		out.Weeks[i] = model.AnalyticsPoint{Start: w.Format("2006-01-02"), Seconds: weekSec[i]}
	}
	out.Months = make([]model.AnalyticsPoint, len(months))
	for i, mt := range months {
		out.Months[i] = model.AnalyticsPoint{Start: mt.Format("2006-01-02"), Seconds: monthSec[i]}
	}
	out.Years = make([]model.AnalyticsPoint, len(years))
	for i, y := range years {
		out.Years[i] = model.AnalyticsPoint{Start: y.Format("2006"), Seconds: yearSec[i]}
	}

	list := make([]model.AnalyticsInstance, 0, len(byInstance))
	for _, ai := range byInstance {
		list = append(list, *ai)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Seconds != list[j].Seconds {
			return list[i].Seconds > list[j].Seconds
		}
		return list[i].InstanceID < list[j].InstanceID
	})
	if len(list) > 8 {
		list = list[:8]
	}
	out.TopInstances = list

	for _, ai := range list {
		if ai.Seconds > 0 {
			out.PlayedInstances++
		}
	}
	if out.TotalSessions > 0 {
		out.AvgSessionSeconds = out.TotalSeconds / out.TotalSessions
	}
	return out, nil
}

// Тут зберігаються лише ті параметри збірки.
func (m *Manager) loadInstanceConfigs() map[string]model.InstanceConfig {
	if m.st == nil {
		return map[string]model.InstanceConfig{}
	}
	all, err := m.st.LoadInstanceConfigs()
	if err != nil {
		return map[string]model.InstanceConfig{}
	}
	return all
}

// GetInstanceConfig повертає збережені override-параметри збірки.
func (m *Manager) GetInstanceConfig(id string) model.InstanceConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.st == nil {
		return model.InstanceConfig{ID: id}
	}
	cfg, ok, err := m.st.GetInstanceConfig(id)
	if err != nil || !ok {
		return model.InstanceConfig{ID: id}
	}
	return cfg
}

// AllInstanceConfigs повертає копію всіх збережених per-instance конфігів.
func (m *Manager) AllInstanceConfigs() map[string]model.InstanceConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.loadInstanceConfigs()
}

// SaveInstanceConfig зберігає override-параметри однієї збірки, не торкаючись конфігурацій решти збірок.
func (m *Manager) SaveInstanceConfig(cfg model.InstanceConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st == nil {
		return nil
	}
	return m.st.SaveInstanceConfig(cfg)
}

// DeleteInstanceConfig прибирає збережені override-и збірки (наприклад, коли її видаляють).
func (m *Manager) DeleteInstanceConfig(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st == nil {
		return nil
	}
	return m.st.DeleteInstanceConfig(id)
}

// RenameInstanceConfig копіює конфіг інстанції з oldID → newID і видаляє старий.
func (m *Manager) RenameInstanceConfig(oldID, newID string) {
	if m.st == nil {
		return
	}
	// Тека вже переїхала разом зі своїм instance.json — порожній конфіг не має його перекрити.
	cfg, ok, err := m.st.GetInstanceConfig(oldID)
	if err != nil || !ok {
		return
	}
	cfg.ID = newID
	_ = m.SaveInstanceConfig(cfg)
	_ = m.st.DeleteInstanceConfig(oldID)
}

// normalizeSidebarHide повертає дозволений режим приховування елемента sidebar.
func normalizeSidebarHide(v string) string {
	switch v {
	case "collapsed", "expanded", "all":
		return v
	}
	return ""
}

// Межі масштабу інтерфейсу.
const (
	UIScaleMin = 70
	UIScaleMax = 150
)

// ClampUIScale тримає масштаб у розумних межах.
func ClampUIScale(v int) int {
	if v < UIScaleMin {
		return UIScaleMin
	}
	if v > UIScaleMax {
		return UIScaleMax
	}
	return v
}

// ValidJavaProvider — чи відомий провайдер Java (для налаштувань лаунчера).
func ValidJavaProvider(p string) bool {
	switch p {
	case "mojang", "adoptium", "zulu":
		return true
	}
	return false
}
