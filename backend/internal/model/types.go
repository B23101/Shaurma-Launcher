package model

import "time"

type Instance struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Loader        string `json:"loader"`
	MCVersion     string `json:"mcVersion"`
	LoaderVersion string `json:"loaderVersion"`
	Icon          string `json:"icon"`
	Color         string `json:"color"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	Downloaded    int64  `json:"downloaded"`
	TotalBytes    int64  `json:"totalBytes"`
	IsShaurma     bool   `json:"isShaurma"`
	GameDir       string `json:"gameDir"`
}

// GameLanguage — одна мова гри з оригінального asset index Mojang (minecraft/lang/<code>.json).
type GameLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type Account struct {
	ID                   string `json:"id"`
	Username             string `json:"username"`
	Type                 string `json:"type"`
	AccessToken          string `json:"accessToken"`
	MsAccessToken        string `json:"msAccessToken"`
	RefreshToken         string `json:"refreshToken"`
	ExpiresAt            int64  `json:"expiresAt"`
	UUID                 string `json:"uuid"`
	IsLicensed           bool   `json:"isLicensed"`
	MsIDToken            string `json:"-"`
	IsShaurmaSkinAccount bool   `json:"isShaurmaSkinAccount"`
	LicensedNickMine     bool   `json:"licensedNickMine"`
	XblToken             string `json:"xblToken"`
	XblUHS               string `json:"xblUHS"`
	XboxUserID           string `json:"xboxUserID"`
	Gamertag             string `json:"gamertag"`
}

// Public повертає копію акаунта без токенів — єдина форма, яку можна віддавати у WebView.
func (a Account) Public() Account {
	a.AccessToken, a.MsAccessToken, a.RefreshToken, a.MsIDToken = "", "", "", ""
	return a
}

// XboxFriend — друг з People Hub + присутність (одна сутність для UI).
type XboxFriend struct {
	XUID         string `json:"xuid"`
	Gamertag     string `json:"gamertag"`
	Avatar       string `json:"avatar"`
	State        string `json:"state"`
	Title        string `json:"title"`
	TitleID      uint32 `json:"titleId"`
	RichPresence string `json:"richPresence"`
	Joinable     bool   `json:"joinable"`
	JoinAddress  string `json:"joinAddress"`
}

// XboxPrivacy — налаштування приватності Xbox + локальний перемикач сповіщень.
type XboxPrivacy struct {
	ShareFriendsList    string `json:"shareFriendsList"`
	AllowFriendRequests string `json:"allowFriendRequests"`
	OnlineNotify        bool   `json:"onlineNotify"`
}

// BuildConsoleLine — рядок консолі з контекстом збірки/акаунта (подія buildConsole:line).
type BuildConsoleLine struct {
	BuildID   string `json:"buildId"`
	AccountID string `json:"accountId"`
	Line      string `json:"line"`
}

// BuildStartEvent — контекст запуску збірки (подія build:started).
type BuildStartEvent struct {
	BuildID     string `json:"buildId"`
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	StartedAt   int64  `json:"startedAt"`
}

// BuildExitEvent — контекст завершення збірки (подія build:exit).
type BuildExitEvent struct {
	BuildID     string `json:"buildId"`
	AccountID   string `json:"accountId"`
	Code        int    `json:"code"`
	WasUserStop bool   `json:"wasUserStop"`
}

// ConsoleAIEvent — новий AI-діагноз крашу для конкретної збірки (подія console:ai).
type ConsoleAIEvent struct {
	BuildID   string      `json:"buildId"`
	Diagnosis AIDiagnosis `json:"diagnosis"`
}

type Settings struct {
	Language                string `json:"language"`
	Accent                  string `json:"accent"`
	AccentCustom            string `json:"accentCustom"`
	AccentCustom2           string `json:"accentCustom2"`
	AccentCustomMode        string `json:"accentCustomMode"`
	Theme                   string `json:"theme"`
	UIScale                 int    `json:"uiScale"`
	SidebarAnimAlways       bool   `json:"sidebarAnimAlways"`
	PinnedServersCompact    bool   `json:"pinnedServersCompact"`
	AnimationsEnabled       bool   `json:"animationsEnabled"`
	PackBannerFull          bool   `json:"packBannerFull"`
	WinterMode              bool   `json:"winterMode"`
	WinterStart             string `json:"winterStart"` // «ММ-ДД»
	WinterEnd               string `json:"winterEnd"`
	Font                    string `json:"font"`
	FontPath                string `json:"fontPath"`
	AutoUpdate              bool   `json:"autoUpdate"`
	UpdateChannel           string `json:"updateChannel"`
	LastUpdateCheck         string `json:"lastUpdateCheck"`
	ShowConsole             bool   `json:"showConsole"`
	SaveLogs                bool   `json:"saveLogs"`
	AutoDownloadAfterCreate bool   `json:"autoDownloadAfterCreate"`
	// DefaultServers — сервери, які додаються в список серверів кожної нової збірки (з фільтром версій).
	DefaultServers []DefaultServer `json:"defaultServers,omitempty"`
	InstanceDir             string `json:"instanceDir"`
	JavaPath                string `json:"javaPath"`
	JavaProvider            string `json:"javaProvider"`
	MaxRAM                  int    `json:"maxRAM"`
	JavaArgs                string `json:"javaArgs"`
	ActiveAccountID         string `json:"activeAccountId"`

	DisableSkins              bool `json:"disableSkins"`
	DisableMojangSkinFallback bool `json:"disableMojangSkinFallback"`
	DisableP2P                bool `json:"disableP2P"`
	DisableCloudPlaytime      bool `json:"disableCloudPlaytime"`

	NotifyEnabled         bool     `json:"notifyEnabled"`
	NotifyDurationSec     int      `json:"notifyDurationSec"`
	NotifyDnd             bool     `json:"notifyDnd"`
	PresenceMode          string   `json:"presenceMode"`
	ChatMuteAll           bool     `json:"chatMuteAll"`
	ChatMuteSound         bool     `json:"chatMuteSound"`
	MutedChats            []string `json:"mutedChats"`
	NotifyProfileActivity bool     `json:"notifyProfileActivity"`
	NotifyFriendServers   bool     `json:"notifyFriendServers"`
	NotifyRemoteControl   bool     `json:"notifyRemoteControl"`

	ConsoleMaxLines     int    `json:"consoleMaxLines"`
	ConsoleInfoColor    string `json:"consoleInfoColor"`
	ConsoleWarnColor    string `json:"consoleWarnColor"`
	ConsoleErrorColor   string `json:"consoleErrorColor"`
	ConsoleWrap         bool   `json:"consoleWrap"`
	ConsoleAI           bool   `json:"consoleAI"`
	ConsoleAIKey        string `json:"consoleAIKey"`
	ConsoleFontSize     int    `json:"consoleFontSize"`
	ConsoleFontFamily   string `json:"consoleFontFamily"`
	ConsoleFontMode     string `json:"consoleFontMode"`
	ConsoleInfoFont     string `json:"consoleInfoFont"`
	ConsoleWarnFont     string `json:"consoleWarnFont"`
	ConsoleErrorFont    string `json:"consoleErrorFont"`
	ConsoleFontPath     string `json:"consoleFontPath"`
	ShowConsoleOnLaunch bool   `json:"showConsoleOnLaunch"`
	ShowConsoleOnCrash  bool   `json:"showConsoleOnCrash"`
	ShowConsoleOnClose  bool   `json:"showConsoleOnClose"`
	DisableAutoRepair   bool   `json:"disableAutoRepair"`

	MaxConcurrentDownloads int `json:"maxConcurrentDownloads"`
	MaxRetries             int `json:"maxRetries"`
	HTTPTimeoutSec         int `json:"httpTimeoutSec"`

	ProxyMode     string `json:"proxyMode"`
	ProxyHost     string `json:"proxyHost"`
	ProxyPort     int    `json:"proxyPort"`
	ProxyUser     string `json:"proxyUser"`
	ProxyPassword string `json:"proxyPassword"`

	UseGameMode     bool `json:"useGameMode"`
	UseMangoHud     bool `json:"useMangoHud"`
	UseZink         bool `json:"useZink"`
	UseSystemGLFW   bool `json:"useSystemGLFW"`
	UseSystemOpenAL bool `json:"useSystemOpenAL"`

	VisualVMPath  string `json:"visualVMPath"`
	JProfilerPath string `json:"jprofilerPath"`

	PreLaunchCommand string `json:"preLaunchCommand"`
	WrapperCommand   string `json:"wrapperCommand"`
	PostExitCommand  string `json:"postExitCommand"`
	EnvVars          string `json:"envVars"`

	Fullscreen         bool   `json:"fullscreen"`
	WindowWidth        int    `json:"windowWidth"`
	WindowHeight       int    `json:"windowHeight"`
	StartupMode        string `json:"startupMode"`
	CloseAction        string `json:"closeAction"`
	MinimizeAction     string `json:"minimizeAction"`
	GameLaunchAction   string `json:"gameLaunchAction"`
	GameLaunchDelaySec int    `json:"gameLaunchDelaySec"`
	GameExitAction     string `json:"gameExitAction"`
	RestoreOnCrash     bool   `json:"restoreOnCrash"`
	ConfirmOnStop      bool   `json:"confirmOnStop"`

	ShowGameTime       bool `json:"showGameTime"`
	RecordGameTime     bool `json:"recordGameTime"`
	ShowTotalGameTime  bool `json:"showTotalGameTime"`
	GameTimeInHours    bool `json:"gameTimeInHours"`
	ShowSessionTime    bool `json:"showSessionTime"`
	ShowGameTimeOnPage bool `json:"showGameTimeOnPage"`

	TempModsDeleteByDefault bool `json:"tempModsDeleteByDefault"`

	ShowRamWarnings       bool `json:"showRamWarnings"`
	WarnUnknownFiles      bool `json:"warnUnknownFiles"`

	// Пісочниця для гри: never | unknown | always і що їй дозволено.
	SandboxMode      string `json:"sandboxMode"`
	SandboxNetwork   bool   `json:"sandboxNetwork"`
	SandboxDownloads bool   `json:"sandboxDownloads"`
	SandboxDocuments bool   `json:"sandboxDocuments"`
	SandboxFolders   string `json:"sandboxFolders,omitempty"`

	ShowServerWarnings    bool `json:"showServerWarnings"`
	ServerWarnIgnoreRAM   bool `json:"serverWarnIgnoreRam"`
	ServerWarnIgnoreJava  bool `json:"serverWarnIgnoreJava"`
	ServerWarnIgnoreDisk  bool `json:"serverWarnIgnoreDisk"`
	ServerWarnIgnoreCrash bool `json:"serverWarnIgnoreCrash"`

	DiscordRPCEnabled bool   `json:"discordRpcEnabled"`
	DiscordRPCDetails string `json:"discordRPCDetails,omitempty"`
	DiscordRPCState   string `json:"discordRPCState,omitempty"`

	CleanupAfterPackDelete bool `json:"cleanupAfterPackDelete"`
	HashOldPacks           bool `json:"hashOldPacks"`

	CurseForgeAPIKey      string `json:"curseForgeApiKey"`
	UseModrinthForBlocked bool   `json:"useModrinthForBlocked"`

	HardwareAcceleration     bool   `json:"hardwareAcceleration"`
	UseDedicatedGPU          bool   `json:"useDedicatedGPU"`
	PerformanceMode          bool   `json:"performanceMode"`
	InactiveWindowMode       string `json:"inactiveWindowMode"`
	LowMemoryMode            bool   `json:"lowMemoryMode"`
	DisableModSuggestions    bool   `json:"disableModSuggestions"`
	AllowAlphaBetaModUpdates bool   `json:"allowAlphaBetaModUpdates"`

	SidebarWidth      int     `json:"sidebarWidth"`
	SidebarScale      float64 `json:"sidebarScale"`
	SidebarOnlyPinned bool    `json:"sidebarOnlyPinned"`
	SidebarCollapsed  bool    `json:"sidebarCollapsed"`
	SidebarHideCreate string  `json:"sidebarHideCreate"`
	SidebarHideSwitch string  `json:"sidebarHideSwitch"`
	ThemeCustomBg     string  `json:"themeCustomBg"`
	ThemeCustomCard   string  `json:"themeCustomCard"`
	ThemeCustomText   string  `json:"themeCustomText"`
	ThemeCustomExtra  string  `json:"themeCustomExtra,omitempty"`

	PackOrder         []string     `json:"packOrder,omitempty"`
	PackPinned        []string     `json:"packPinned,omitempty"`
	PackFolders       []PackFolder `json:"packFolders,omitempty"`
	PinnedServerOrder []string     `json:"pinnedServerOrder,omitempty"`

	XboxOnlineNotify bool `json:"xboxOnlineNotify"`
	McOnlineNotify   bool `json:"mcOnlineNotify"`

	MigrationPromptShown bool `json:"migrationPromptShown,omitempty"`
}

// PackFolder — папка кастомних збірок у «Мої збірки»/sidebar.
type PackFolder struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Color   string   `json:"color,omitempty"`
	Icon    string   `json:"icon,omitempty"`
	PackIds []string `json:"packIds"`
}

// Parts повертає вказівники на ID, назву та збірки папки.
func (f *PackFolder) Parts() (id, name *string, items *[]string) { return &f.ID, &f.Name, &f.PackIds }

// ServerFolder — папка серверів у «Бібліотеці серверів» (аналог PackFolder).
type ServerFolder struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Color     string   `json:"color,omitempty"`
	Icon      string   `json:"icon,omitempty"`
	ServerIds []string `json:"serverIds"`
}

// Parts повертає вказівники на ID, назву та сервери папки.
func (f *ServerFolder) Parts() (id, name *string, items *[]string) {
	return &f.ID, &f.Name, &f.ServerIds
}

type MinecraftDefaults struct {
	Enabled     bool               `json:"enabled"`
	Language    string             `json:"language"`
	GuiScale    int                `json:"guiScale"`
	SoundLevels map[string]float64 `json:"soundLevels"`
	KeyBindings map[string]string  `json:"keyBindings"`

	Fullscreen  bool `json:"fullscreen"`
	EnableVsync bool `json:"enableVsync"`
	MaxFps      int  `json:"maxFps"`

	AutoJump         bool    `json:"autoJump"`
	MouseSensitivity float64 `json:"mouseSensitivity"`
	InvertYMouse     bool    `json:"invertYMouse"`

	Fov                         float64 `json:"fov"`
	DarkMojangStudiosBackground bool    `json:"darkMojangStudiosBackground"`
}

// DefaultMinecraftDefaults повертає значення «за замовчуванням» для налаштувань гри.
func DefaultMinecraftDefaults() MinecraftDefaults {
	return MinecraftDefaults{
		Enabled:                     false,
		Language:                    "uk_ua",
		GuiScale:                    0,
		Fullscreen:                  false,
		EnableVsync:                 true,
		MaxFps:                      120,
		AutoJump:                    false,
		MouseSensitivity:            0.5,
		InvertYMouse:                false,
		Fov:                         0.0,
		DarkMojangStudiosBackground: false,
		SoundLevels: map[string]float64{
			"master":  1.0,
			"music":   0.0,
			"record":  1.0,
			"weather": 1.0,
			"block":   1.0,
			"hostile": 1.0,
			"neutral": 1.0,
			"player":  1.0,
			"ambient": 1.0,
			"voice":   1.0,
		},
		KeyBindings: map[string]string{
			"key.attack":               "key.mouse.left",
			"key.use":                  "key.mouse.right",
			"key.forward":              "key.keyboard.w",
			"key.back":                 "key.keyboard.s",
			"key.left":                 "key.keyboard.a",
			"key.right":                "key.keyboard.d",
			"key.jump":                 "key.keyboard.space",
			"key.sneak":                "key.keyboard.left.shift",
			"key.sprint":               "key.keyboard.left.control",
			"key.inventory":            "key.keyboard.e",
			"key.swapOffhand":          "key.keyboard.f",
			"key.drop":                 "key.keyboard.q",
			"key.chat":                 "key.keyboard.t",
			"key.command":              "key.keyboard.slash",
			"key.playerlist":           "key.keyboard.tab",
			"key.pickItem":             "key.mouse.middle",
			"key.screenshot":           "key.keyboard.f2",
			"key.togglePerspective":    "key.keyboard.f5",
			"key.fullscreen":           "key.keyboard.f11",
			"key.spectatorOutlines":    "key.keyboard.unknown",
			"key.smoothCamera":         "key.keyboard.unknown",
			"key.advancements":         "key.keyboard.l",
			"key.saveToolbarActivator": "key.keyboard.c",
			"key.loadToolbarActivator": "key.keyboard.x",
			"key.hotbar.1":             "key.keyboard.1",
			"key.hotbar.2":             "key.keyboard.2",
			"key.hotbar.3":             "key.keyboard.3",
			"key.hotbar.4":             "key.keyboard.4",
			"key.hotbar.5":             "key.keyboard.5",
			"key.hotbar.6":             "key.keyboard.6",
			"key.hotbar.7":             "key.keyboard.7",
			"key.hotbar.8":             "key.keyboard.8",
			"key.hotbar.9":             "key.keyboard.9",
		},
	}
}

// NormalizeMinecraftDefaults доповнює відсутні поля дефолтами (старий/новий блоб у SQLite без якихось полів).
func NormalizeMinecraftDefaults(d *MinecraftDefaults) {
	def := DefaultMinecraftDefaults()
	if d.Language == "" {
		d.Language = def.Language
	}
	if d.SoundLevels == nil {
		d.SoundLevels = def.SoundLevels
	} else {
		for k, v := range def.SoundLevels {
			if _, ok := d.SoundLevels[k]; !ok {
				d.SoundLevels[k] = v
			}
		}
	}
	if d.KeyBindings == nil {
		d.KeyBindings = def.KeyBindings
	} else {
		for k, v := range def.KeyBindings {
			if _, ok := d.KeyBindings[k]; !ok {
				d.KeyBindings[k] = v
			}
		}
	}
}

// PackOptionsView — знімок options.txt збірки для розділу «Гра» на сторінці збірки.
type PackOptionsView struct {
	Exists  bool              `json:"exists"`
	Options map[string]string `json:"options"`
	Path    string            `json:"path"`
}

// LaunchWarnings — результат GetLaunchWarnings: чи потрібно показати RAM-попередження перед запуском збірки.
type LaunchWarnings struct {
	PackID               string `json:"packId"`
	EffectiveRAMMB       int    `json:"effectiveRamMb"`
	RecommendedRAMMB     int    `json:"recommendedRamMb"`
	AvailableRAMMB       int64  `json:"availableRamMb"`
	TotalRAMMB           int64  `json:"totalRamMb"`
	RecommendedDismissed bool   `json:"recommendedDismissed"`
	LowRamDismissed      bool   `json:"lowRamDismissed"`
	WarningsEnabled      bool   `json:"warningsEnabled"`
	ShowRecommended      bool   `json:"showRecommended"`
	ShowLowRam           bool   `json:"showLowRam"`
}

// ControllerOffer — чи пропонувати встановити Controlify перед запуском збірки.
type ControllerOffer struct {
	Offer     bool   `json:"offer"`
	ProjectID string `json:"projectId,omitempty"`
}

// SystemInfo — зведення про систему для кроку "Продуктивність" майстра та сторінки налаштувань.
type SystemInfo struct {
	CPUCount   int    `json:"cpuCount"`
	TotalRAMMB int64  `json:"totalRAMMB"`
	FreeRAMMB  int64  `json:"freeRAMMB"`
	FreeDiskMB int64  `json:"freeDiskMB"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	Platform   string `json:"platform"`
}

// JavaStatus — стан вбудованої Java лаунчера (для кроку «Теки та Java» майстра та сторінки налаштувань).
type JavaStatus struct {
	Installed bool   `json:"installed"`
	Dir       string `json:"dir"`
	ExePath   string `json:"exePath"`
	Version   string `json:"version"`
}

// SettingOption — один варіант вибору для налаштування типу select/accent/language.
type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Desc  string `json:"desc,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

// SettingCond — умова показу налаштування.
type SettingCond struct {
	Key string   `json:"key"`
	In  []string `json:"in"`
	Not bool     `json:"not,omitempty"`
}

// SettingDef — декларативний опис одного налаштування (архітектура налаштувань).
type SettingDef struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Group       string          `json:"group"`
	Label       string          `json:"label"`
	Desc        string          `json:"desc"`
	Default     interface{}     `json:"default"`
	Options     []SettingOption `json:"options,omitempty"`
	Min         *int            `json:"min,omitempty"`
	Max         *int            `json:"max,omitempty"`
	Step        *int            `json:"step,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	Action      string          `json:"action,omitempty"`
	Multiline   bool            `json:"multiline,omitempty"`
	ShowIf      []SettingCond   `json:"showIf,omitempty"`
}

// FolderPaths — поточні шляхи тек лаунчера для вкладки «Теки та шляхи».
type FolderPaths struct {
	BaseDir             string `json:"baseDir"`
	Installations       string `json:"installations"`
	Java                string `json:"java"`
	Cache               string `json:"cache"`
	Logs                string `json:"logs"`
	Config              string `json:"config"`
	InstallationsCustom string `json:"installationsCustom"`
	JavaCustom          string `json:"javaCustom"`
	CacheCustom         string `json:"cacheCustom"`
	LogsCustom          string `json:"logsCustom"`
	DefaultBaseDir      string `json:"defaultBaseDir"`
}

// StorageEntry — одна тека на вкладці «Пам'ять і кеш»: назва, шлях, розмір.
type StorageEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// StorageInfo — зведення зайнятого місця для вкладки «Пам'ять і кеш».
type StorageInfo struct {
	Entries    []StorageEntry `json:"entries"`
	TotalBytes int64          `json:"totalBytes"`
	FreeDiskMB int64          `json:"freeDiskMB"`
}

// StoragePackEntry — одна встановлена збірка у списку «Пам'ять і кеш» (для швидкого видалення зайвого місця).
type StoragePackEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	IconURL string `json:"iconUrl"`
	Icon    string `json:"icon"`
	Color   string `json:"color"`
}

// SetupProgress — чернетка майстра першого запуску (wizard).
type SetupProgress struct {
	Step        int    `json:"step"`
	InstanceDir string `json:"instanceDir"`
	JavaPath    string `json:"javaPath"`
	Language    string `json:"language"`
	Accent      string `json:"accent"`
	MaxRAM      int    `json:"maxRAM"`
	JavaArgs    string `json:"javaArgs"`
}

type DownloadProgress struct {
	InstanceID string  `json:"instanceId"`
	FileName   string  `json:"fileName"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Speed      float64 `json:"speed"`
	Percent    int     `json:"percent"`
}

// InstanceConfig — редаговані per-instance параметри збірки.
type InstanceConfig struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`

	MCVersion      string `json:"mcVersion,omitempty"`
	Loader         string `json:"loader,omitempty"`
	LoaderVersion  string `json:"loaderVersion,omitempty"`
	Color          string `json:"color,omitempty"`
	IconPath       string `json:"iconPath,omitempty"`
	BackgroundPath string `json:"backgroundPath,omitempty"`
	Source         string `json:"source,omitempty"`
	Description    string `json:"description,omitempty"`

	PlaytimeSeconds int64 `json:"playtimeSeconds,omitempty"`

	MaxRAMOverride   int    `json:"maxRamOverride"`
	MinRAMOverride   int    `json:"minRamOverride"`
	JavaArgsOverride string `json:"javaArgsOverride"`

	FullscreenOverride   *bool `json:"fullscreenOverride,omitempty"`
	WindowWidthOverride  int   `json:"windowWidthOverride"`
	WindowHeightOverride int   `json:"windowHeightOverride"`

	PreLaunchCommandOverride string `json:"preLaunchCommandOverride"`
	WrapperCommandOverride   string `json:"wrapperCommandOverride"`
	PostExitCommandOverride  string `json:"postExitCommandOverride"`
	EnvVarsOverride          string `json:"envVarsOverride"`
	UseCustomCommands        bool   `json:"useCustomCommands"`

	UseSeparateJava      bool   `json:"useSeparateJava"`
	JavaPathOverride     string `json:"javaPathOverride"`
	JavaProviderOverride string `json:"javaProviderOverride"`

	AccountIDOverride string `json:"accountIdOverride"`

	AutoJoinEnabled bool   `json:"autoJoinEnabled"`
	AutoJoinType    string `json:"autoJoinType"`
	AutoJoinWorld   string `json:"autoJoinWorld"`
	AutoJoinServer  string `json:"autoJoinServer"`

	SkinPresetID          string `json:"skinPresetId,omitempty"`
	SkinRestoreOnExit     *bool  `json:"skinRestoreOnExit,omitempty"`
	SkinSystemOverride    string `json:"skinSystemOverride,omitempty"`
	ContentInstallChannel string `json:"contentInstallChannel,omitempty"`

	SandboxModeOverride    string `json:"sandboxModeOverride,omitempty"`
	SandboxNetworkOverride *bool  `json:"sandboxNetworkOverride,omitempty"`
	SandboxFoldersOverride string `json:"sandboxFoldersOverride,omitempty"`

	PinnedServerIPs  []string `json:"pinnedServerIps,omitempty"`
	OfficialServerIP string   `json:"officialServerIp,omitempty"`

	TempServerIPs []string `json:"tempServerIps,omitempty"`

	RecommendedRamDismissed bool `json:"recommendedRamDismissed,omitempty"`
	LowRamDismissed         bool `json:"lowRamDismissed,omitempty"`
	ControllerPromptDismissed bool `json:"controllerPromptDismissed,omitempty"`

	MinecraftDefaultsApplied bool `json:"minecraftDefaultsApplied,omitempty"`

	Servers []InstanceServer `json:"servers,omitempty"`

	PlaytimeSessions []PlaytimeSessionRecord `json:"playtimeSessions,omitempty"`
}

type PlaytimeSessionRecord struct {
	AccountID   string    `json:"accountId,omitempty"`
	AccountName string    `json:"accountName,omitempty"`
	StartedAt   time.Time `json:"startedAt"`
	Seconds     int64     `json:"seconds"`
}

// InstanceServer — один сервер у списку "Сервери" на сторінці збірки.
type InstanceServer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Icon     string `json:"icon,omitempty"`
	Pinned   bool   `json:"pinned"`
	Official bool   `json:"official"`
	Temp     bool   `json:"temp,omitempty"`
}

// PinnedServerView — закріплений сервер разом із інформацією про збірку, з якої він походить.
type PinnedServerView struct {
	PackID      string `json:"packId"`
	PackName    string `json:"packName"`
	PackKind    string `json:"packKind"`
	PackColor   string `json:"packColor"`
	PackIconURL string `json:"packIconUrl"`
	PackIcon    string `json:"packIcon,omitempty"`
	Address     string `json:"address"`
	Name        string `json:"name"`
	Icon        string `json:"icon,omitempty"`
}

type ContentFileEntry struct {
	FileName string `json:"fileName"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	IsDir    bool   `json:"isDir"`
	FileSize int64  `json:"fileSize"`

	Sha1          string `json:"sha1,omitempty"`
	ProjectID     string `json:"projectId,omitempty"`
	Slug          string `json:"slug,omitempty"`
	Source        string `json:"source,omitempty"`
	Version       string `json:"version,omitempty"`
	LatestVersion string `json:"latestVersion,omitempty"`
	HasUpdate     bool   `json:"hasUpdate"`
	Author        string `json:"author,omitempty"`
	IconURL       string `json:"iconUrl,omitempty"`
}

// ModEntry — мод у папці модів збірки.
type ModEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Loader    string `json:"loader"`
	Enabled   bool   `json:"enabled"`
	HasUpdate bool   `json:"hasUpdate"`
	Source    string `json:"source"`
	FileName  string `json:"fileName"`

	Author         string   `json:"author,omitempty"`
	Description    string   `json:"description,omitempty"`
	IconURL        string   `json:"iconUrl,omitempty"`
	IconData       string   `json:"iconData,omitempty"`
	HasIcon        bool     `json:"hasIcon,omitempty"`
	FileSize       int64    `json:"fileSize"`
	InstalledDate  string   `json:"installedDate"`
	ProjectSlug    string   `json:"projectSlug,omitempty"`
	ProjectID      string   `json:"projectId,omitempty"`
	McVersion      string   `json:"mcVersion,omitempty"`
	LatestVersion  string   `json:"latestVersion,omitempty"`
	LatestURL      string   `json:"latestUrl,omitempty"`
	DependsOn      []string `json:"dependsOn,omitempty"`
	Provides       []string `json:"provides,omitempty"`
	HasMissingDeps bool     `json:"hasMissingDeps"`
	MissingDeps    []string `json:"missingDeps,omitempty"`
	Sha1           string   `json:"sha1,omitempty"`
	Hashed         bool     `json:"hashed,omitempty"`
	SourceKind     string   `json:"sourceKind,omitempty"`
	SourcePath     string   `json:"sourcePath,omitempty"`
	SourceMissing  bool     `json:"sourceMissing,omitempty"`
	PendingAction  string   `json:"pendingAction,omitempty"` // дія після зупинки гри: remove або disable
	InheritedFrom  string   `json:"inheritedFrom,omitempty"` // мод приходить від батьківського варіанта
	OriginPath     string   `json:"originPath,omitempty"`   // локальний файл, з якого походить успадкований мод
	OriginExact    bool     `json:"originExact,omitempty"`  // OriginPath — файл-джерело: клік одразу показує його
	Status         string   `json:"status,omitempty"`
	IsDuplicate    bool     `json:"isDuplicate"`
	Error          string   `json:"error,omitempty"`

	Incompatible       bool     `json:"incompatible"`
	IncompatibleReason string   `json:"incompatibleReason,omitempty"`
	ViaConnector       bool     `json:"viaConnector,omitempty"`
	Loaders            []string `json:"loaders,omitempty"`
	Environment        string   `json:"environment,omitempty"`
}

// ModVersionOption — варіант версії мода для модалки «Змінити версію».
type ModVersionOption struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	VersionNumber string `json:"versionNumber"`
	GameVersion   string `json:"gameVersion"`
	Loader        string `json:"loader"`
	URL           string `json:"url"`
	Filename      string `json:"filename"`
	Sha1          string `json:"sha1"`
	DatePublished string `json:"datePublished"`
	VersionType   string `json:"versionType,omitempty"`
	Changelog     string `json:"changelog,omitempty"`
	IsCurrent     bool   `json:"isCurrent"`
}

// ModDependency — знайдена залежність мода (для модалки встановлення).
type ModDependency struct {
	ModID       string `json:"modId"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	DownloadURL string `json:"downloadUrl"`
	Filename    string `json:"filename"`
	IconURL     string `json:"iconUrl"`
	Resolved    bool   `json:"resolved"`
	Error       string `json:"error,omitempty"`
}

// ModBackupEntry — запис резервної копії мода (mods-backup/manifest.json).
type ModBackupEntry struct {
	ID         string `json:"id"`
	ModID      string `json:"modId"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	FileName   string `json:"fileName"`
	BackupFile string `json:"backupFile"`
	Date       string `json:"date"`
	SourceURL  string `json:"sourceUrl,omitempty"`
}

// DuplicateModGroup — група дублікатів (однаковий sha1, різні файли).
type DuplicateModGroup struct {
	Sha1 string     `json:"sha1"`
	Mods []ModEntry `json:"mods"`
}

// ModUpdateResult — підсумок масового оновлення модів.
type ModUpdateResult struct {
	Updated  []string `json:"updated"`
	Failed   []string `json:"failed"`
	BackedUp bool     `json:"backedUp"`
}

// EmptyModUpdateResult повертає ненульовий результат щоб JSON не писав null у поля Updated/Failed.
func EmptyModUpdateResult() ModUpdateResult {
	return ModUpdateResult{Updated: []string{}, Failed: []string{}}
}

// MigrationPack — збірка для вибору як джерело/ціль міграції модів.
type MigrationPack struct {
	PackID    string `json:"packId"`
	Name      string `json:"name"`
	MCVersion string `json:"mcVersion"`
	Loader    string `json:"loader"`
	IconURL   string `json:"iconUrl"`
	Icon      string `json:"icon,omitempty"`
	Color     string `json:"color,omitempty"`
	ModCount  int    `json:"modCount"`
	Kind      string `json:"kind,omitempty"`
}

// MigrationItem — один мод зі звіту аналізу міграції.
type MigrationItem struct {
	SourceName     string `json:"sourceName"`
	SourceFileName string `json:"sourceFileName"`
	SourceSha1     string `json:"sourceSha1"`
	SourceModID    string `json:"sourceModId"`

	Status string `json:"status"`

	ProjectID        string `json:"projectId"`
	ProjectSlug      string `json:"projectSlug"`
	ResolvedName     string `json:"resolvedName"`
	ResolvedVersion  string `json:"resolvedVersion"`
	ResolvedFilename string `json:"resolvedFilename"`
	ResolvedURL      string `json:"resolvedUrl"`
	ResolvedSha1     string `json:"resolvedSha1"`
	Source           string `json:"source"`
	IconURL          string `json:"iconUrl"`
	WillReplace      bool   `json:"willReplace"`

	LocalCopy    bool   `json:"localCopy,omitempty"`
	SourcePackID string `json:"sourcePackId,omitempty"`
	Side         string `json:"side,omitempty"`
}

// ModMigrationReport — результат аналізу міграції (звіт для UI).
type ModMigrationReport struct {
	Items           []MigrationItem `json:"items"`
	Found           int             `json:"found"`
	NotFound        int             `json:"notFound"`
	Already         int             `json:"already"`
	NeedsUpdate     int             `json:"needsUpdate"`
	SourcePackName  string          `json:"sourcePackName"`
	TargetMCVersion string          `json:"targetMcVersion"`
	TargetLoader    string          `json:"targetLoader"`
	Cancelled       bool            `json:"cancelled"`
}

// ModMigrationResult — підсумок виконаної міграції модів.
type ModMigrationResult struct {
	Migrated []string `json:"migrated"`
	Failed   []string `json:"failed"`
	Skipped  int      `json:"skipped"`
}

// ModComparePack — картка збірки в шапці порівнювача (PackCompareChip).
type ModComparePack struct {
	PackID    string `json:"packId"`
	Name      string `json:"name"`
	MCVersion string `json:"mcVersion"`
	Loader    string `json:"loader"`
	IconURL   string `json:"iconUrl,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Color     string `json:"color,omitempty"`
}

// ModCompareSide — стан одного мода з одного боку порівняння.
type ModCompareSide struct {
	Status string `json:"status"`

	FileName string `json:"fileName,omitempty"`
	Version  string `json:"version,omitempty"`
	Enabled  bool   `json:"enabled,omitempty"`
	Sha1     string `json:"sha1,omitempty"`
	ModID    string `json:"modId,omitempty"`

	CanInstall      bool   `json:"canInstall,omitempty"`
	CompatNote      string `json:"compatNote,omitempty"`
	LocalCopy       bool   `json:"localCopy,omitempty"`
	Source          string `json:"source,omitempty"`
	ProjectID       string `json:"projectId,omitempty"`
	ProjectSlug     string `json:"projectSlug,omitempty"`
	ResolvedName    string `json:"resolvedName,omitempty"`
	ResolvedVersion string `json:"resolvedVersion,omitempty"`
	ResolvedFile    string `json:"resolvedFilename,omitempty"`
	ResolvedURL     string `json:"resolvedUrl,omitempty"`
	ResolvedSha1    string `json:"resolvedSha1,omitempty"`
	SourcePackID    string `json:"sourcePackId,omitempty"`
	SourceFileName  string `json:"sourceFileName,omitempty"`
}

// ModCompareRow — один мод у таблиці порівняння.
type ModCompareRow struct {
	Key         string         `json:"key"`
	Name        string         `json:"name"`
	Author      string         `json:"author,omitempty"`
	IconURL     string         `json:"iconUrl,omitempty"`
	Left        ModCompareSide `json:"left"`
	Right       ModCompareSide `json:"right"`
	SameVersion bool           `json:"sameVersion"`
}

// ModCompareReport — повний звіт порівняння двох збірок.
type ModCompareReport struct {
	Rows              []ModCompareRow `json:"rows"`
	BothSame          int             `json:"bothSame"`
	Diff              int             `json:"diff"`
	OnlyLeft          int             `json:"onlyLeft"`
	OnlyRight         int             `json:"onlyRight"`
	SameLoaderVersion bool            `json:"sameLoaderVersion"`
}

type CompareInstallRequest struct {
	TargetPackID string         `json:"targetPackId"`
	Side         ModCompareSide `json:"side"`
	SourceName   string         `json:"sourceName"`
	Replace      bool           `json:"replace"`
}

type PreLaunchModIssues struct {
	HasIssues   bool                `json:"hasIssues"`
	Duplicates  []DuplicateModGroup `json:"duplicates"`
	MissingDeps []string            `json:"missingDeps"`
	BlockedMods []string            `json:"blockedMods"`
}

// SuggestedMod — рекомендований мод на вкладці «Контент» збірки.
type SuggestedMod struct {
	DepID      string   `json:"depId"`
	ProjectID  string   `json:"projectId"`
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	IconURL    string   `json:"iconUrl"`
	RequiredBy []string `json:"requiredBy"`
}

type BrowserEntry struct {
	ID                       string   `json:"id"`
	Name                     string   `json:"name"`
	Type                     string   `json:"type"`
	Version                  string   `json:"version"`
	Loader                   string   `json:"loader"`
	MCVersion                string   `json:"mcVersion"`
	Description              string   `json:"description"`
	Downloads                int64    `json:"downloads"`
	Followers                int64    `json:"followers"`
	Likes                    int64    `json:"likes"`
	IconURL                  string   `json:"iconUrl"`
	BannerURL                string   `json:"bannerUrl,omitempty"`
	Source                   string   `json:"source"`
	ProjectID                string   `json:"projectId"`
	Author                   string   `json:"author"`
	Categories               []string `json:"categories"`
	Loaders                  []string `json:"loaders"`
	DateCreated              string   `json:"dateCreated"`
	DateModified             string   `json:"dateModified"`
	CompatibilityUnconfirmed bool     `json:"compatibilityUnconfirmed,omitempty"`
	CompatibilityChecking    bool     `json:"compatibilityChecking,omitempty"`
}

type SkinEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Variant string `json:"variant"`
	IsLocal bool   `json:"isLocal"`
}

// AnalyticsPoint — один стовпчик діаграми.
type AnalyticsPoint struct {
	Start   string `json:"start"`
	Seconds int64  `json:"seconds"`
}

// AnalyticsInstance — агрегат по одній збірці для топу «найбільше грав».
type AnalyticsInstance struct {
	InstanceID string `json:"instanceId"`
	Seconds    int64  `json:"seconds"`
	Sessions   int64  `json:"sessions"`
}

// AnalyticsSummary — повний знімок аналітики ігрового часу для розділу «Аналітика».
type AnalyticsSummary struct {
	TotalSeconds      int64               `json:"totalSeconds"`
	TotalSessions     int64               `json:"totalSessions"`
	PlayedInstances   int64               `json:"playedInstances"`
	AvgSessionSeconds int64               `json:"avgSessionSeconds"`
	Last7Days         []AnalyticsPoint    `json:"last7Days"`
	Weeks             []AnalyticsPoint    `json:"weeks"`
	Months            []AnalyticsPoint    `json:"months"`
	Years             []AnalyticsPoint    `json:"years"`
	TopInstances      []AnalyticsInstance `json:"topInstances"`
}

// DefaultServer — сервер за замовчуванням для нових збірок.
type DefaultServer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	// Versions — діапазон версій гри (internal/verrange): "" — усі, "1.21.1+", "1.20-1.20.6", "!1.21.4"…
	Versions string `json:"versions,omitempty"`
	Enabled  bool   `json:"enabled"`
}
