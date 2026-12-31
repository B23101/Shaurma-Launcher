package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/autopacks"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/netproxy"
	"shaurma-launcher-backend/internal/newsbanner"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/ai"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/avatar"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/config"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/discordrpc"
	"shaurma-launcher-backend/internal/download"
	"shaurma-launcher-backend/internal/gallery"
	"shaurma-launcher-backend/internal/installlog"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/modtrust"
	"shaurma-launcher-backend/internal/packsync"
	"shaurma-launcher-backend/internal/p2p"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/sessions"
	"shaurma-launcher-backend/internal/store"
	syncengine "shaurma-launcher-backend/internal/sync"
	"shaurma-launcher-backend/internal/update"
	"shaurma-launcher-backend/internal/wardrobe"
	"shaurma-launcher-backend/internal/xbox"
)

// discordAppID — Application ID застосунку Shaurma Launcher у Discord Developer Portal.
const discordAppID = "1514026811733053500"

type PackProvider interface {
	GetPackIndex() ([]api.PackIndexEntry, error)
	DownloadPack(packID string, a *App)
	CancelDownload(packID string)
	PauseDownload(packID string)
	GetPackByID(id string) (*api.PackIndexEntry, error)
	AssetDataURL(assetURL string) (string, error)
	GetPackWhitelist(packID string) ([]syncengine.WhitelistEntry, error)
	GetPackWiki(packID string) (*syncengine.PackWikiDoc, error)
	InvalidatePackCache()
}

type App struct {
	ctx                context.Context
	cfg                *config.Manager
	dl                 *download.Engine
	modMgr             *mods.Manager
	msAuth             *auth.Authenticator
	pirate             *auth.PirateService
	modrinth           *api.ModrinthClient
	xbox               *xbox.Client
	updater            *update.Checker
	inst               *minecraft.Installer
	javaInst           *java.Installer
	srvAPI             *servers.API
	remoteInit         sync.Once
	remoteRT           *remoteRT
	p2pAPI             *p2p.API
	conn               connection
	activeInstallID    atomic.Value
	launchCancelReq    sync.Map
	rpc                *discordrpc.Manager
	avatars            *avatar.Service
	wardrobe           *wardrobe.Service
	skinRestoreTracker *skinRestoreTracker
	packs              PackProvider

	customPacks *custompack.Store

	gallery            *gallery.Store
	versionsProv       *custompack.VersionsProvider
	customImportMu     sync.Mutex
	customImportCancel map[string]context.CancelFunc
	customImportPaused map[string]bool
	customImportRuns   map[string]*customImportRun

	blockedWaiters map[string]chan custompack.BlockedModsDecision

	blockedCheckedMods map[string][]string

	customImportStateAt map[string]time.Time
	customImportStateMu sync.Mutex

	servicesMu sync.Mutex
	autoPacks  *autopacks.Store
	banners    *newsbanner.Service
	netCaches  *contentCaches
	installLog *installlog.Log
	trust      *modtrust.Store
	sharedPacks *packsync.Store

	migrateAnalyzeMu     sync.Mutex
	migrateAnalyzeCancel map[string]context.CancelFunc

	buildsReg *builds.Registry
	sessionsM *sessions.Manager

	syncMgr *syncengine.Manager

	repair        repairRuntime
	consoleBufs   map[consoleKey]*console.Buffer
	consoleBufMu  sync.Mutex
	consoleCurKey consoleKey
	dlTransient   map[string]*builds.Progress
	dlTransientMu sync.Mutex

	launchPacks   map[string]bool
	launchPacksMu sync.Mutex

	launchState   map[string]LaunchProgress
	launchStateMu sync.Mutex

	consoleDiag   map[string]model.AIDiagnosis
	consoleDiagAt map[string]time.Time
	consoleExit   map[string]int
	consoleDiagMu sync.Mutex

	runningGamesMu sync.Mutex

	syncFailures   map[string]bool
	syncFailuresMu sync.Mutex

	launchServerOverride   map[string]string
	launchServerOverrideMu sync.Mutex

	launchAccountOverride   map[string]string
	launchAccountOverrideMu sync.Mutex

	launchClickAccount   map[string]string
	launchClickAccountMu sync.Mutex

	consoleBuf   *console.Buffer
	ai           *ai.Client
	aiKey        string
	consoleBatch consoleBatchState

	modsBatch modsBatchState

	lastInstanceID string

	activeInstanceID string

	stoppedByUser atomic.Bool

	lastExitWasUserStop atomic.Bool
}

// newUpdateChecker створює update.Checker і одразу виставляє канал (stable/beta) з наявного settings.json.
func newUpdateChecker(cfg *config.Manager) *update.Checker {
	c := update.NewChecker(readLauncherVersion(cfg.InstallDir()))
	c.SetChannel(cfg.GetSettings().UpdateChannel)
	return c
}

func NewApp() *App {
	cfg := config.NewManager(backendInitConfig.InstallDir)
	modMgr := mods.NewManager()
	modMgr.SetCacheDir(cfg.CacheDir())
	a := &App{
		cfg:                 cfg,
		dl:                  download.NewEngine(),
		modMgr:              modMgr,
		msAuth:              auth.NewAuthenticator(),
		pirate:              auth.NewPirateService(),
		xbox:                xbox.NewClient(),
		modrinth:            api.NewModrinthClient(),
		updater:             newUpdateChecker(cfg),
		inst:                minecraft.NewInstaller(filepath.Join(cfg.Dir(), "minecraft")),
		javaInst:            java.NewInstaller(cfg.JavaDir()),
		avatars:             avatar.NewService(filepath.Join(cfg.CacheDir(), "avatars")),
		buildsReg:           builds.NewRegistry(filepath.Join(cfg.Dir(), "builds.json")),
		sessionsM:           sessions.NewManager(),
		consoleBufs:         map[consoleKey]*console.Buffer{},
		dlTransient:         map[string]*builds.Progress{},
		consoleDiag:         map[string]model.AIDiagnosis{},
		consoleDiagAt:       map[string]time.Time{},
		consoleExit:         map[string]int{},
		launchPacks:         map[string]bool{},
		launchState:         map[string]LaunchProgress{},
		syncFailures:        map[string]bool{},
		consoleBuf:          console.NewBuffer(3000),
		customPacks:         custompack.NewStore(cfg.InstancesDir()),
		gallery:             gallery.NewStore(custompack.NewStore(cfg.InstancesDir())),
		versionsProv:        custompack.NewVersionsProvider(),
		customImportCancel:  map[string]context.CancelFunc{},
		customImportPaused:  map[string]bool{},
		customImportRuns:    map[string]*customImportRun{},
		blockedWaiters:      map[string]chan custompack.BlockedModsDecision{},
		customImportStateAt: map[string]time.Time{},
	}
	api.SetNewPacksBase(a.accessManager().ServerURL() + "/v1")
	a.packs = newPackProvider(a)
	a.wardrobe = wardrobe.NewService(filepath.Join(cfg.Dir(), "skins"), a.refreshAccountForWardrobe)
	a.skinRestoreTracker = newSkinRestoreTracker()
	a.customPacks.SetReservedIDs(a.shaurmaPackIDs)
	a.wireShaurmaAvatarResolver()

	a.sessionsM.OnRunningStateChange(func(running bool) {
		launcherPriority.setGame(running)
		if running {
			releaseMemoryNow()
		}
	})

	a.applyModrinthBlockedFallback(a.cfg.GetSettings().UseModrinthForBlocked)
	custompack.SetUserCurseForgeAPIKey(a.cfg.GetSettings().CurseForgeAPIKey)
	a.writeUIFlagsFile(a.cfg.GetSettings())
	return a
}

// writeUIFlagsFile зберігає кілька прапорців UI у ConfigDir/ui.json.
func (a *App) writeUIFlagsFile(s model.Settings) {
	data, err := json.Marshal(map[string]any{
		"hardwareAcceleration": s.HardwareAcceleration,
		"lowMemoryMode":        s.LowMemoryMode,
	})
	if err != nil {
		return
	}
	path := filepath.Join(a.cfg.ConfigDir(), "ui.json")
	if tmp := path + ".tmp"; os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, path)
	}
}

// applyModrinthBlockedFallback реєструє/вимикає fallback-резолвер sha1 → версія Modrinth для CF-модів.
func (a *App) applyModrinthBlockedFallback(enabled bool) {
	if !enabled {
		custompack.SetModrinthBlockedResolver(nil)
		return
	}
	custompack.SetModrinthBlockedResolver(func(ctx context.Context, sha1hex string) (*custompack.ModrinthMirror, error) {
		v, err := a.modrinth.GetVersionByHash(sha1hex)
		if err != nil || v == nil {
			return nil, err
		}
		fi := v.PrimaryFileIndex()
		if fi >= len(v.Files) || v.Files[fi].URL == "" {
			return nil, nil
		}
		return &custompack.ModrinthMirror{URL: v.Files[fi].URL, Filename: v.Files[fi].Filename}, nil
	})
}

// serviceStartup один раз ініціалізує App після backend_init.
func (a *App) serviceStartup() error {
	a.ctx = context.Background()

	if state := a.checkPendingMigration(); state != nil {
		log.Printf("Відновлення міграції %s → %s (зупинка на %s)", state.OldDir, state.NewDir, state.CurrentSub)
		if err := a.resumeMigration(); err != nil {
			log.Printf("Помилка відновлення міграції: %v", err)
		}
	}

	a.cfg.Load()
	netproxy.Install()
	a.applyProxy()
	if err := a.applyInstallerSkinPreference(); err != nil {
		log.Printf("installer skin preference: %v", err)
	}
	_ = launchlog.Init(a.cfg.LogsDir(), launchlog.LevelDebug)
	crashguard.OnPanic = appendError
	crashguard.Init(a.cfg.LogsDir())

	appLog := launchlog.Component("App")
	appLog.Info("Starting (pid %d)", os.Getpid())
	appLog.Info("App version: %s", readLauncherVersion(a.cfg.InstallDir()))
	go markUpdateHealthy(a.cfg.InstallDir(), readLauncherVersion(a.cfg.InstallDir()))
	a.startAccess()
	a.startAIAgentIfEnabled()
	a.startModHashJob()
	a.startPackSyncCleanup()
	go func() {
		defer crashguard.Recover("FinishLegacyPending")
		exe, _ := os.Executable()
		res, err := update.FinishLegacyPending(a.cfg.InstallDir(), exe)
		if err != nil {
			appLog.Warn("legacy pending update: %v", err)
			return
		}
		if len(res.Applied) > 0 {
			appLog.Info("legacy pending update applied: %v (active after restart)", res.Applied)
		}
		for name, why := range res.Rejected {
			appLog.Warn("legacy pending update rejected: %s: %s", name, why)
		}
	}()

	appLog.Info("Platform: %s %s (%s)", runtime.GOOS, osVersion(), runtime.GOARCH)
	appLog.Info("CPUs: %d logical", runtime.NumCPU())
	if mem := totalMemoryMiB(); mem > 0 {
		appLog.Info("Memory: %.1f GiB", float64(mem)/1024)
	}
	if h, err := os.Hostname(); err == nil {
		appLog.Info("Hostname: %s", h)
	}
	appLog.Info("Data directory: %s", a.cfg.Dir())
	appLog.Info("Logs directory: %s", a.cfg.LogsDir())

	a.emitDBHealth()
	a.runFilesMigration()
	a.buildsReg = a.newBuildsRegistry()
	a.buildsReg.Load()
	a.migrateShaurmaPacksToSubdir()
	a.migrateVariantDirs()
	go func() {
		defer crashguard.Recover("a.syncOrphanedToCustomPacks")
		a.syncOrphanedToCustomPacks()
	}()
	a.syncAutostart()
	a.updater.SetChannel(a.cfg.GetSettings().UpdateChannel)
	a.startLauncherUpdates()

	a.rpc = discordrpc.New(discordAppID, uint32(os.Getpid()), false, "", "")
	a.rpc.SetConfig(
		a.cfg.GetSettings().DiscordRPCEnabled,
		a.cfg.GetSettings().DiscordRPCDetails,
		a.cfg.GetSettings().DiscordRPCState,
	)
	if !safeModeActive() {
		a.rpc.Start()
	}

	a.startModsCachePruner()

	go func() {
		defer crashguard.Recover("a.compactPlaytime")
		time.Sleep(20 * time.Second)
		if n, err := a.cfg.CompactPlaytime(); err != nil {
			log.Printf("playtime: compact: %v", err)
		} else if n > 0 {
			log.Printf("playtime: згорнуто %d старих сесій у місячні підсумки", n)
		}
		a.scheduleCloudPlaytimeSync(10 * time.Second)
	}()

	go func() {
		defer crashguard.Recover("a.startSocialIfLoggedIn")
		a.startSocialIfLoggedIn()
	}()

	a.applyMemoryProfile(a.cfg.GetSettings().LowMemoryMode)
	a.startMemoryTrimmer()
	a.startPerfWatch()
	a.startSocialIdleWatcher()

	if a.consoleBuf != nil {
		a.consoleBuf.SetMaxLines(a.cfg.GetSettings().ConsoleMaxLines)
	}

	a.restoreRunningGame()
	a.stopLostTwins()

	go func() {
		defer crashguard.Recover("bringWindowToFront")
		bringWindowToFront()
	}()

	if !a.sessionsM.AnyRunning() {
		a.reconcileLegacyFolders()
	}
	a.rewireComponents()
	if err := a.EnsureP2PGuestService(); err != nil {
		log.Printf("p2p guest service: %v", err)
	}
	go a.purgeTempP2PAddresses(8 * time.Second)
	if !a.cfg.IsFirstRun() {
		if err := a.syncFolderSettings(); err != nil {
			log.Printf("ServiceStartup: syncFolderSettings: %v", err)
		}
	}
	a.importLegacyCustomPacks()
	a.applyDownloadLimits()
	go func() {
		defer crashguard.Recover("a.restoreStaleBuildSkins")
		a.restoreStaleBuildSkins()
	}()
	a.startQuitFlagWatcher()
	a.startScreenshotWatcher()
	a.startMaintenance()
	a.startCloudWatch()
	a.ensureAutoVersionsAtStartup()
	a.ensureNewsBannerAtStartup()
	a.startNetworkStatusLoop()
	go func() {
		defer crashguard.Recover("a.postStartupTrim")
		time.Sleep(12 * time.Second)
		releaseMemoryNow()
	}()
	return nil
}

// emit шле подію на фронтенд через bridge (shell.exe реалізує emit-колбек як Wails Event.Emit).
func (a *App) emit(name string, data ...any) {
	var payload any
	if len(data) == 1 {
		payload = data[0]
	} else if len(data) > 1 {
		payload = data
	}
	if key, state, final := progressOf(name, payload); key != "" {
		progressEvents.offer(key, state, final, func() { a.emitNow(name, payload) })
		return
	}
	a.emitNow(name, payload)
}

func (a *App) emitNow(name string, payload any) {
	a.observeActivity(name, payload)
	b, err := json.Marshal(payload)
	if err != nil {
		bridgeEmit(name, "null")
		return
	}
	a.observeInstall(name, b)
	bridgeEmit(name, string(b))
}

// rewireComponents перестворює компоненти.
func (a *App) rewireComponents() {
	a.dl = download.NewEngine()
	a.inst = minecraft.NewInstaller(filepath.Join(a.cfg.Dir(), "minecraft"))
	a.inst.SetForgeCacheDir(filepath.Join(a.cfg.CacheDir(), "forge"))
	a.javaInst = java.NewInstaller(a.cfg.JavaDir())
	servers.SetLauncherJavaDir(a.cfg.JavaDir())
	servers.SetCoreCacheDir(filepath.Join(a.cfg.CacheDir(), "server-cores"))
	a.srvAPI = servers.NewAPI(a.cfg.Dir(), a.javaInst, a.versionsProv)
	safedel.SetResolver(func() []string {
		return []string{
			a.cfg.Dir(), a.cfg.InstancesDir(), a.cfg.ShaurmaPacksDir(),
			filepath.Join(a.cfg.Dir(), "servers"), filepath.Join(a.cfg.Dir(), "minecraft"),
			a.cfg.JavaDir(), a.multiStore().Root,
		}
	})
	a.p2pAPI = p2p.NewAPI(a.cfg.Dir(), update.Token, p2pLobbyBase)
	a.p2pAPI.SetAuth(a.p2pAuth)
	a.p2pAPI.VoiceLimit = a.p2pVoiceLimit
	a.wireP2PEvents()
	a.srvAPI.Manager().SetCallbacks(
		func(serverID string, line model.ConsoleLine) {
			a.remoteOnLine(serverID, line)
			if quitStopping.Load() {
				a.emit("app:quit-line", map[string]any{"serverId": serverID, "level": line.Level, "text": line.Text})
			}
		},
		func(serverID string, status servers.ServerStatus) {
			a.emit("server:status", map[string]any{
				"serverId":  serverID,
				"status":    status.Status,
				"pid":       status.PID,
				"uptimeSec": status.UptimeSec,
				"exitCode":  status.ExitCode,
				"lastError": status.LastError,
				"recovered": status.Recovered,
			})
			a.remoteOnStatus(serverID, status)
			switch status.Status {
			case "running", "stopped", "crashed", "error":
				a.P2PEnsureAuto(serverID)
			}
		},
	)
	a.startServerWakeLoop() // таймер вимкнення без гравців і «запуск при вході» (server_wake.go)
	a.srvAPI.Manager().SetInstallProgressCallback(func(serverID string, p servers.ServerInstallProgress) {
		a.emit("server:install-progress", map[string]any{
			"serverId": serverID,
			"stage":    p.Stage,
			"percent":  p.Percent,
			"message":  p.Message,
		})
	})
	a.srvAPI.Manager().SetPlayerCallback(func(serverID string, ev servers.PlayerEvent) {
		a.emit("server:player", map[string]any{
			"serverId": serverID,
			"name":     ev.Name,
			"action":   ev.Action,
			"at":       ev.At,
			"count":    ev.Count,
			"reason":   ev.Reason,
			"list":     ev.List,
		})
	})
	a.srvAPI.SetNetworkNotifyCallback(func(proxyID, serverID, message string) {
		a.emit("server:network-event", map[string]any{"proxyId": proxyID, "serverId": serverID, "message": message})
	})
	a.srvAPI.SetBackupDefaults(func() (string, string) { return a.worldBackupBase(), worldDeviceName() })
	a.srvAPI.AfterWorldCopy(func(id, world string) { a.cloudWorldCopied(worldKindServer, id, world) })
	a.srvAPI.SetBackupProgressCallback(func(serverID string, p servers.BackupProgress) {
		a.emit("server:backup-progress", map[string]any{
			"serverId": serverID,
			"world":    p.World,
			"stage":    p.Stage,
			"files":    p.Files,
			"done":     p.Done,
			"percent":  p.Percent,
			"message":  p.Message,
			"path":     p.Path,
			"error":    p.Error,
			"auto":     p.Auto,
		})
	})
	a.srvAPI.SetWorldImportProgressCallback(func(serverID string, p servers.WorldImportProgress) {
		a.emit("server:world-import-progress", map[string]any{
			"serverId": serverID,
			"world":    p.World,
			"stage":    p.Stage,
			"files":    p.Files,
			"done":     p.Done,
			"percent":  p.Percent,
			"message":  p.Message,
			"error":    p.Error,
		})
	})
	if ids := a.srvAPI.RecoverOrphanedServers(); len(ids) > 0 {
		log.Printf("recover: відновлено керування %d сервером(ами): %v", len(ids), ids)
	}
	a.avatars = avatar.NewService(filepath.Join(a.cfg.CacheDir(), "avatars"))
	a.avatars.OnChange(func(uuid, username, head string) {
		a.emit("avatar:head", map[string]any{"uuid": uuid, "username": username, "head": head})
	})
	a.modMgr.SetCacheDir(a.cfg.CacheDir())
	a.wireShaurmaAvatarResolver()
	a.buildsReg = a.newBuildsRegistry()
	a.buildsReg.Load()
	a.customPacks = a.newCustomPacksStore()
	for _, id := range custompack.RecoverInterruptedUpdates(a.customPacks, a.cfg.InstancesDir()) {
		a.installs().MarkRolledBack(id)
	}
	a.gallery = a.newGalleryStore()
	a.wardrobe = a.newWardrobeService()

	a.inst.SetProgressHandler(func(msg string) {
		a.emit("installer:log", msg)
	})
	a.javaInst.SetStatusHandler(func(msg string) {
		a.emit("java:status", msg)
	})

	a.syncMgr = syncengine.NewManager(func(p syncengine.RunnerProgress) {
		a.recordSyncProgress(p)
		a.emit("sync:progress", p)
	})
}

func (a *App) newBuildsRegistry() *builds.Registry {
	if st := a.cfg.Store(); st != nil {
		r := builds.NewRegistry("")
		r.SetDBHooks(
			func() ([]builds.Entry, error) {
				rows, err := st.LoadBuildsRegistry()
				if err != nil {
					return nil, err
				}
				out := make([]builds.Entry, 0, len(rows))
				for _, e := range rows {
					out = append(out, builds.Entry{
						ID:               e.ID,
						Kind:             builds.Kind(e.Kind),
						InstalledVersion: e.InstalledVersion,
						InstalledAt:      time.Unix(e.InstalledAt, 0),
					})
				}
				return out, nil
			},
			func(list []builds.Entry) error {
				rows := make([]store.RegistryEntry, 0, len(list))
				for _, e := range list {
					rows = append(rows, store.RegistryEntry{
						ID:               e.ID,
						Kind:             string(e.Kind),
						InstalledVersion: e.InstalledVersion,
						InstalledAt:      e.InstalledAt.Unix(),
					})
				}
				return st.SaveBuildsRegistry(rows)
			},
			func(id string) error { return st.RemoveBuildRegistryEntry(id) },
		)
		return r
	}
	return builds.NewRegistry(filepath.Join(a.cfg.Dir(), "builds.json"))
}

func (a *App) newCustomPacksStore() *custompack.Store {
	store := custompack.NewStore(a.cfg.InstancesDir())
	store.SetReservedIDs(a.shaurmaPackIDs)
	return store
}

func (a *App) newGalleryStore() *gallery.Store {
	if a.customPacks != nil {
		return gallery.NewStore(a.customPacks)
	}
	return gallery.NewStore(custompack.NewStore(a.cfg.InstancesDir()))
}

func (a *App) newWardrobeService() *wardrobe.Service {
	if st := a.cfg.Store(); st != nil {
		return wardrobe.NewServiceDB(st, filepath.Join(a.cfg.Dir(), "skins"), a.refreshAccountForWardrobe)
	}
	return wardrobe.NewService(filepath.Join(a.cfg.Dir(), "skins"), a.refreshAccountForWardrobe)
}
