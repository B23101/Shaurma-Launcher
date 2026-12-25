package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/discordrpc"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/jvmargs"
	"shaurma-launcher-backend/internal/legacyproxy"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/neterr"
	"shaurma-launcher-backend/internal/netproxy"
	"shaurma-launcher-backend/internal/sessions"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/sysinfo"
	"strconv"
	"strings"
	"time"
)

// LaunchStage — стадія процесу запуску збірки.
type LaunchStage string

const (
	LaunchStageChecking     LaunchStage = "checking"
	LaunchStageModSources   LaunchStage = "mod_sources"
	LaunchStageWorkerUpdate LaunchStage = "worker_update"
	LaunchStageJava         LaunchStage = "java"
	LaunchStageLoader       LaunchStage = "loader"
	LaunchStageStarting     LaunchStage = "starting"
	LaunchStageDone         LaunchStage = "done"
)

// LaunchProgress — подія прогресу одного етапу запуску.
type LaunchProgress struct {
	InstanceID string      `json:"instanceId"`
	Stage      LaunchStage `json:"stage"`
	Message    string      `json:"message"`
	Percent    int         `json:"percent"`
	Done       bool        `json:"done"`
	Error      string      `json:"error,omitempty"`
	Warning    string      `json:"warning,omitempty"`
}

func (a *App) emitLaunchProgress(instanceID string, stage LaunchStage, msg string) {
	a.storeLaunch(instanceID, LaunchProgress{InstanceID: instanceID, Stage: stage, Message: msg, Percent: -1})
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Stage: stage, Message: msg, Percent: -1})
}

func (a *App) emitLaunchProgressPct(instanceID string, stage LaunchStage, msg string, pct int) {
	a.storeLaunch(instanceID, LaunchProgress{InstanceID: instanceID, Stage: stage, Message: msg, Percent: pct})
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Stage: stage, Message: msg, Percent: pct})
}

func (a *App) emitLaunchDone(instanceID string) {
	a.storeLaunch(instanceID, LaunchProgress{InstanceID: instanceID, Stage: LaunchStageDone, Done: true})
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Stage: LaunchStageDone, Done: true})
}

func (a *App) emitLaunchError(instanceID string, err error) {
	a.storeLaunch(instanceID, LaunchProgress{InstanceID: instanceID, Error: err.Error(), Done: true})
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Error: err.Error(), Done: true})
	a.shortcutWindowLaunchFailed(instanceID)
	a.repairOnLaunchError(instanceID, err)
}

var ErrLaunchCancelled = errors.New("launch cancelled by user")

// ErrBuildAlreadyRunning — ця збірка вже запущена на цьому акаунті.
var ErrBuildAlreadyRunning = errors.New("this build is already running on this account")

func isLaunchCancelled(err error) bool {
	return errors.Is(err, minecraft.ErrInstallCancelled) ||
		errors.Is(err, java.ErrInstallCancelled) ||
		errors.Is(err, ErrLaunchCancelled)
}

func (a *App) launchInstallErr(instanceID string, err error, wrap string) error {
	if isLaunchCancelled(err) {
		a.emitLaunchCancelled(instanceID)
		return ErrLaunchCancelled
	}
	wrapped := fmt.Errorf("%s: %w", wrap, err)
	a.emitLaunchError(instanceID, wrapped)
	return wrapped
}

// emitLaunchCancelled повідомляє фронтенд, що запуск збірки скасовано користувачем (не помилка!).
func (a *App) emitLaunchCancelled(instanceID string) {
	a.storeLaunch(instanceID, LaunchProgress{InstanceID: instanceID, Stage: LaunchStageDone, Done: true})
	a.emit("launch:cancelled", instanceID)
}

// emitLaunchWarning шле попередження, яке НЕ зупиняє запуск.
func (a *App) emitLaunchWarning(instanceID string, warning string) {
	a.emit("launch:progress", LaunchProgress{InstanceID: instanceID, Warning: warning})
}

// storeLaunch зберігає останню стадію запуску збірки.
func (a *App) storeLaunch(instanceID string, p LaunchProgress) {
	a.launchStateMu.Lock()
	a.launchState[instanceID] = p
	a.launchStateMu.Unlock()
}

// setLaunchTracked позначає збірку як таку, що зараз проходить LaunchInstance.
func (a *App) setLaunchTracked(packID string) {
	a.launchPacksMu.Lock()
	a.launchPacks[packID] = true
	a.launchPacksMu.Unlock()
}

func (a *App) unsetLaunchTracked(packID string) {
	a.launchPacksMu.Lock()
	delete(a.launchPacks, packID)
	a.launchPacksMu.Unlock()
}

func (a *App) isLaunchTracked(packID string) bool {
	a.launchPacksMu.Lock()
	defer a.launchPacksMu.Unlock()
	return a.launchPacks[packID]
}

func (a *App) markSyncFailure(packID string) {
	a.syncFailuresMu.Lock()
	a.syncFailures[packID] = true
	a.syncFailuresMu.Unlock()
	if a.syncMgr != nil {
		a.syncMgr.Wake()
	}
}

// clearSyncFailure знімає прапорець невдалого старту синхронізації.
func (a *App) clearSyncFailure(packID string) {
	a.syncFailuresMu.Lock()
	delete(a.syncFailures, packID)
	a.syncFailuresMu.Unlock()
}

// isSyncFailed — чи DownloadPack останнього разу впав ДО старту runner-а.
func (a *App) isSyncFailed(packID string) bool {
	a.syncFailuresMu.Lock()
	defer a.syncFailuresMu.Unlock()
	return a.syncFailures[packID]
}

// waitForSyncStartThenFinish чекає, доки DownloadPack запустить синхронізацію, і потім — її завершення.
// Виходить одразу, якщо DownloadPack упав до старту, або через 20 секунд, якщо старт так і не стався.
func (a *App) waitForSyncStartThenFinish(packID string) {
	if a.syncMgr == nil {
		return
	}
	if !a.syncMgr.WaitStarted(packID, 20*time.Second, func() bool { return a.isSyncFailed(packID) }) {
		return
	}
	a.clearSyncFailure(packID)
	a.syncMgr.WaitFor(packID)
}

// SelectActivePack позначає збірку, відкриту зараз у головному вікні (сторінка деталей), як активну для консолі.
func (a *App) SelectActivePack(packID string) {
	a.activeInstanceID = packID
	a.emit("console:focus", packID)
}

func (a *App) isLauncherManagedJava(javaPath string) bool {
	if javaPath == "" || javaPath == a.cfg.JavaDir() {
		return true
	}
	if strings.HasSuffix(strings.ToLower(javaPath), ".exe") {
		return false
	}
	_, err := os.Stat(a.cfg.ResolveJavaExe(javaPath))
	return os.IsNotExist(err)
}

// ensureJavaForLaunch ставить вбудовану Java потрібного мажора у теку.
func (a *App) ensureJavaForLaunch(instanceID, javaPath string, major int, component string) (string, error) {
	return a.ensureJavaFromProvider(instanceID, javaPath, major, component, a.javaProviderFor(instanceID))
}

// javaProviderFor — провайдер Java збірки: власний (налаштування збірки) або глобальний з налаштувань лаунчера.
func (a *App) javaProviderFor(instanceID string) string {
	if instanceID != "" {
		if p := a.cfg.GetInstanceConfig(instanceID).JavaProviderOverride; p != "" && java.ValidProvider(p) {
			return p
		}
	}
	if p := a.cfg.GetSettings().JavaProvider; java.ValidProvider(p) {
		return p
	}
	return java.ProviderMojang
}

func (a *App) ensureJavaFromProvider(instanceID, javaPath string, major int, component, provider string) (string, error) {
	inst := a.javaInst
	if javaPath != "" && javaPath != a.cfg.JavaDir() {
		inst = java.NewInstaller(javaPath)
		inst.ShareCancelFlagWith(a.javaInst)
	}
	onProgress := func(p java.Progress) {
		a.emit("java:progress", p)
		a.emitLaunchProgressPct(instanceID, LaunchStageJava, p.Message, p.Percent)
	}
	cancelled := a.launchCancelCheck(instanceID)
	installed, err := inst.EnsureShared(provider, major, component, onProgress, cancelled)
	if err != nil && provider != java.ProviderMojang && !errors.Is(err, java.ErrInstallCancelled) {
		a.emitLaunchProgress(instanceID, LaunchStageJava, fmt.Sprintf("%s недоступний (%v) — ставимо Java від Mojang", java.ProviderTitle(provider), err))
		installed, err = inst.EnsureShared(java.ProviderMojang, major, component, onProgress, cancelled)
	}
	if err != nil {
		return "", err
	}
	return installed, nil
}

func (a *App) LaunchInstance(instanceID string) error {
	packCareMu.RLock()
	defer packCareMu.RUnlock()
	if err := a.shareLockErr("build", instanceID); err != nil {
		a.emitLaunchError(instanceID, err)
		return err
	}
	a.activeInstallID.Store(instanceID)
	a.launchCancelReq.Delete(instanceID)
	if a.autoPackStore().Refreshing(instanceID) {
		err := fmt.Errorf("оновлення збірки вже йде — дочекайтесь завершення завантаження нової версії")
		a.emitLaunchError(instanceID, err)
		return err
	}
	a.inst.ResetCancelInstall()
	a.javaInst.ResetCancelInstall()
	a.fixModFileNames(instanceID)
	a.emitLaunchProgress(instanceID, LaunchStageChecking, "Перевірка збірки...")
	a.ensureAutoVersionSync(instanceID)
	build, err := a.resolveLaunchBuild(instanceID)
	if err != nil {
		a.emitLaunchError(instanceID, err)
		return err
	}
	if a.launchAborted(instanceID) {
		return ErrLaunchCancelled
	}
	accounts := a.cfg.GetAccounts()
	if len(accounts) == 0 {
		err := fmt.Errorf("no account")
		a.emitLaunchError(instanceID, err)
		return err
	}
	account := a.cfg.ActiveAccount()
	a.launchClickAccountMu.Lock()
	clickAccID, hasClickAcc := a.launchClickAccount[instanceID]
	if hasClickAcc {
		delete(a.launchClickAccount, instanceID)
	}
	a.launchClickAccountMu.Unlock()
	if hasClickAcc && clickAccID != "" {
		for _, acc := range accounts {
			if acc.ID == clickAccID {
				account = acc
				break
			}
		}
	}
	if preCfg := a.launchConfig(instanceID, nil); preCfg.AccountIDOverride != "" {
		for _, acc := range accounts {
			if acc.ID == preCfg.AccountIDOverride {
				account = acc
				break
			}
		}
	}
	a.launchAccountOverrideMu.Lock()
	overrideAccID, hasAccOverride := a.launchAccountOverride[instanceID]
	if hasAccOverride {
		delete(a.launchAccountOverride, instanceID)
	}
	a.launchAccountOverrideMu.Unlock()
	if hasAccOverride && overrideAccID != "" {
		for _, acc := range accounts {
			if acc.ID == overrideAccID {
				account = acc
				break
			}
		}
	}
	if account.ID == "" {
		err := fmt.Errorf("no account")
		a.emitLaunchError(instanceID, err)
		return err
	}
	if a.sessionsM.IsRunning(account.ID, build.ID) {
		a.launchServerOverrideMu.Lock()
		_, viaServer := a.launchServerOverride[instanceID]
		a.launchServerOverrideMu.Unlock()
		if viaServer {
			return ErrBuildAlreadyRunning
		}
		a.emitLaunchError(instanceID, ErrBuildAlreadyRunning)
		return ErrBuildAlreadyRunning
	}

	if account.Type == "microsoft" {
		needRefresh := account.AccessToken == "" ||
			(account.ExpiresAt > 0 && time.Now().UnixMilli() > account.ExpiresAt-5*60*1000)
		if needRefresh && account.RefreshToken != "" {
			refreshed, err := a.msAuth.RefreshTokens(account.RefreshToken)
			if err != nil {
				if neterr.IsNetwork(err) && account.Username != "" && account.UUID != "" {
					a.emitLaunchWarning(instanceID, fmt.Sprintf(
						"Немає інтернету — не вдалося перевірити акаунт Microsoft. %s запуститься в офлайн-режимі: без мультиплеєра на офіційних серверах, поки з'єднання не відновиться.",
						build.Name,
					))
				} else {
					err = wrapRefreshErrFor("token refresh", account, err)
					a.emitLaunchError(instanceID, err)
					return err
				}
			} else {
				account = *refreshed
				_ = a.cfg.UpdateAccount(account)
			}
		}
	}

	if a.launchAborted(instanceID) {
		return ErrLaunchCancelled
	}
	if !build.IsShaurma {
		a.syncSourcesForLaunch(instanceID)
		if err := a.assembleForLaunch(instanceID); err != nil {
			a.emitLaunchError(instanceID, err)
			return err
		}
		if a.launchAborted(instanceID) {
			return ErrLaunchCancelled
		}
	}

	if build.IsShaurma {
		a.emitLaunchProgress(instanceID, LaunchStageWorkerUpdate, "Перевірка файлів збірки...")
		if entry, err := a.packs.GetPackByID(instanceID); err == nil {
			a.setLaunchTracked(instanceID)
			a.packs.DownloadPack(instanceID, a)
			a.waitForSyncStartThenFinish(instanceID)
			a.unsetLaunchTracked(instanceID)
			if a.launchAborted(instanceID) {
				return ErrLaunchCancelled
			}
			if nb, err := a.resolveLaunchBuild(instanceID); err == nil {
				build = nb
			}
			a.ensureOfficialServer(instanceID, build.Name, entry.ServerIP, entry.OfficialServerSync)
		}
	}

	settings := a.cfg.GetSettings()
	gameDir := a.gameDir(build.ID)
	icfg := a.launchConfig(build.ID, build)

	a.launchServerOverrideMu.Lock()
	overrideAddr, hasOverride := a.launchServerOverride[instanceID]
	a.launchServerOverrideMu.Unlock()
	if hasOverride && overrideAddr != "" {
		icfg.AutoJoinEnabled = true
		icfg.AutoJoinType = "server"
		icfg.AutoJoinServer = overrideAddr
	}
	if w := launchWorldOverride(instanceID); w != "" {
		icfg.AutoJoinEnabled, icfg.AutoJoinType, icfg.AutoJoinWorld = true, "world", w
	}
	a.startLinkedServers(build.ID, &icfg, hasOverride && overrideAddr != "")

	recommended := java.RecommendedMajor(build.MCVersion)

	rawJavaPath := settings.JavaPath
	if build.UseSeparateJava && build.JavaPath != "" {
		rawJavaPath = build.JavaPath
	} else if icfg.UseSeparateJava && icfg.JavaPathOverride != "" {
		rawJavaPath = icfg.JavaPathOverride
	}

	javaPath := rawJavaPath
	javaWarn := ""
	var customJava *java.Info
	managedJava := a.isLauncherManagedJava(javaPath)
	managedJavaDir := javaPath
	if a.launchAborted(instanceID) {
		return ErrLaunchCancelled
	}
	a.emitLaunchProgress(instanceID, LaunchStageJava, "Перевірка Java...")
	if managedJava {
		versionID := minecraft.LoaderVersionID(build.Loader, build.MCVersion, build.LoaderVersion)
		vjsonPath := filepath.Join(a.cfg.Dir(), "minecraft", "versions", versionID, versionID+".json")
		earlyComponent := ""
		if vjsonData, err := os.ReadFile(vjsonPath); err == nil {
			var earlyVjson minecraft.VersionJSON
			if json.Unmarshal(vjsonData, &earlyVjson) == nil && earlyVjson.JavaVersion.Component != "" {
				earlyComponent = earlyVjson.JavaVersion.Component
			}
		}
		installed, err := a.ensureJavaForLaunch(instanceID, managedJavaDir, recommended, earlyComponent)
		if err != nil {
			return a.launchInstallErr(instanceID, err, fmt.Sprintf("вбудована Java %d", recommended))
		}
		javaPath = installed
	} else {
		javaPath = a.cfg.ResolveJavaExe(javaPath)
		info, perr := java.Probe(javaPath)
		if perr != nil {
			err := fmt.Errorf("Обрана Java не запускається (%s): %v. Вкажіть робочу Java у Налаштуваннях → Теки та шляхи або використайте вбудовану Java лаунчера", javaPath, perr)
			a.emitLaunchError(instanceID, err)
			return err
		}
		customJava = &info
		if major := info.Major; major > 0 && major != recommended {
			if major < recommended {
				if l := strings.ToLower(build.Loader); l == "forge" || l == "neoforge" {
					err := fmt.Errorf("Java %d замало для %s %s: потрібна Java %d+ (Forge/NeoForge). Оберіть відповідну Java у Налаштуваннях → Теки та шляхи, або використайте вбудовану Java лаунчера", major, build.Loader, build.MCVersion, recommended)
					a.emitLaunchError(instanceID, err)
					return err
				}
				javaWarn = fmt.Sprintf("Попередження: Java %d НЕ підходить для Minecraft %s (потрібна Java %d+) — гра може не запуститись.", major, build.MCVersion, recommended)
			} else {
				javaWarn = fmt.Sprintf("Попередження: Java %d новіша за рекомендовану (%d) для Minecraft %s — на старих версіях можливі збої.", major, recommended, build.MCVersion)
			}
		}
	}

	if a.launchAborted(instanceID) {
		return ErrLaunchCancelled
	}
	a.emitLaunchProgress(instanceID, LaunchStageLoader, "Встановлення лоадера...")
	launchVersion, vjson, err := a.inst.EnsureGame(build.Loader, build.MCVersion, build.LoaderVersion, javaPath,
		func(p minecraft.InstallProgress) {
			a.emit("installer:progress", p)
			a.emitLaunchProgressPct(instanceID, LaunchStageLoader, p.Message, p.Percent)
			a.noteGameInstall(build, p)
		}, a.launchCancelCheck(instanceID))
	a.endGameInstall(build, err)
	if err != nil {
		return a.launchInstallErr(instanceID, err, "встановлення гри")
	}

	effective := minecraft.EffectiveJavaMajor(vjson, filepath.Join(a.cfg.Dir(), "minecraft"))
	component := minecraft.EffectiveJavaComponent(vjson, filepath.Join(a.cfg.Dir(), "minecraft"))
	if effective > 0 && effective != recommended {
		recommended = effective
		if managedJava {
			installed, err := a.ensureJavaForLaunch(instanceID, managedJavaDir, recommended, component)
			if err != nil {
				return a.launchInstallErr(instanceID, err, fmt.Sprintf("вбудована Java %d (за version.json)", recommended))
			}
			javaPath = installed
		} else {
			if customJava != nil && customJava.Major > 0 && customJava.Major != recommended {
				major := customJava.Major
				javaWarn = fmt.Sprintf("Попередження: version.json цієї збірки вказує Java %d, а обрана Java — %d. Гра може не запуститись.", recommended, major)
			}
		}
	}

	if a.launchAborted(instanceID) {
		return ErrLaunchCancelled
	}
	a.emitLaunchProgress(instanceID, LaunchStageStarting, "Запуск гри...")
	inst := model.Instance{
		ID:            build.ID,
		Name:          build.Name,
		MCVersion:     launchVersion,
		Loader:        build.Loader,
		LoaderVersion: build.LoaderVersion,
		IsShaurma:     build.IsShaurma,
	}

	maxRAM := launchMaxRAM(build, settings.MaxRAM, icfg.MaxRAMOverride)
	minRAM := 0
	if build.UseCustomRAM && build.MinRAMMB > 0 {
		minRAM = intOverride(build.MinRAMMB, icfg.MinRAMOverride)
	} else {
		minRAM = intOverride(0, icfg.MinRAMOverride)
	}
	javaArgs := strOverride(settings.JavaArgs, icfg.JavaArgsOverride)
	fullscreen := boolPtrOverride(settings.Fullscreen, icfg.FullscreenOverride)
	windowWidth := intOverride(settings.WindowWidth, icfg.WindowWidthOverride)
	windowHeight := intOverride(settings.WindowHeight, icfg.WindowHeightOverride)
	preLaunch := strOverride(settings.PreLaunchCommand, icfg.PreLaunchCommandOverride)
	wrapper := strOverride(settings.WrapperCommand, icfg.WrapperCommandOverride)
	postExit := strOverride(settings.PostExitCommand, icfg.PostExitCommandOverride)
	envVars := strOverride(settings.EnvVars, icfg.EnvVarsOverride)

	buf := a.consoleBufFor(account.ID, build.ID)
	buf.Clear()
	a.emit("console:cleared", build.ID)
	for _, line := range []string{
		" ████  █   █   ███   █   █  ████   █   █   ███",
		"█      █   █  █   █  █   █  █   █  ██ ██  █   █",
		" ███   █████  █████  █   █  ████   █ █ █  █████",
		"    █  █   █  █   █  █   █  █  █   █   █  █   █",
		"████   █   █  █   █   ███   █   █  █   █  █   █",
		"               L A U N C H E R",
	} {
		buf.AppendLevel(console.LevelBanner, line)
	}
	buf.AppendLevel(console.LevelSystem, fmt.Sprintf("Запуск збірки \"%s\" (%s %s)...", build.Name, build.Loader, build.MCVersion))
	if javaWarn != "" {
		buf.AppendLevel(console.LevelWarn, javaWarn)
	}
	if w := java32BitRAMWarning(customJava, maxRAM); w != "" {
		buf.AppendLevel(console.LevelWarn, w)
	}

	keptJava, rejJava := jvmargs.SanitizeUser(javaArgs)
	javaArgs = strings.Join(keptJava, " ")
	packArgs, rejPack := jvmargs.FilterPack(build.LaunchArgs)
	for _, r := range rejJava {
		buf.AppendLevel(console.LevelWarn, fmt.Sprintf("JVM-аргумент відхилено: %s — %s", r.Arg, r.Reason))
	}
	for _, r := range rejPack {
		buf.AppendLevel(console.LevelWarn, fmt.Sprintf("Аргумент збірки відхилено: %s — %s", r.Arg, r.Reason))
	}

	launcher := minecraft.NewLauncher()
	a.applyMinecraftDefaultsBeforeLaunch(build.ID)
	a.syncPackBeforeLaunch(build.ID, buf)
	a.applyPackRulesBeforeLaunch(build.ID, buf)
	a.backupPackWorlds(build.ID, worldbackup.TriggerStart, buf)
	if err := a.applyBuildSkinBeforeLaunch(build.ID, account, icfg); err != nil {
		buf.AppendLevel(console.LevelWarn, err.Error())
	}
	extraJVMArgs := a.prepareOfflineAccount(account, build.ID, gameDir)
	extraJVMArgs = append(extraJVMArgs, a.aiGameJVMArgs(build.ID, account)...)
	extraJVMArgs = append(extraJVMArgs, offlineMultiplayerJVMArgs(account, build.MCVersion, extraJVMArgs)...)
	legacyPort := 0
	if minecraft.IsLegacyOnlineVersion(build.MCVersion) {
		if port, err := legacyproxy.Ensure(); err == nil {
			legacyPort = port
			extraJVMArgs = append(extraJVMArgs, "-Dhttp.proxyHost=127.0.0.1", "-Dhttp.proxyPort="+strconv.Itoa(port))
		} else {
			buf.AppendLevel(console.LevelWarn, "Не вдалося запустити проксі для старої версії: "+err.Error())
		}
	}
	for _, a := range netproxy.JVMArgs() {
		// HTTP старих версій уже йде через legacyproxy, а той — через проксі лаунчера.
		if legacyPort > 0 && strings.HasPrefix(a, "-Dhttp.") {
			continue
		}
		extraJVMArgs = append(extraJVMArgs, a)
	}
	box, releaseBox, err := a.prepareSandbox(build, icfg, &account, gameDir, wrapper, extraJVMArgs, buf)
	if err != nil {
		buf.AppendLevel(console.LevelError, err.Error())
		a.emitLaunchError(instanceID, err)
		return err
	}
	a.wireSessionLauncher(launcher, account, build, buf, nil)
	launcher.OnFinish(releaseBox)
	if err := a.sessionsM.Start(&sessions.Session{
		AccountID:   account.ID,
		BuildID:     build.ID,
		AccountName: account.Username,
		BuildName:   build.Name,
		Launcher:    launcher,
	}); err != nil {
		releaseBox()
		a.emitLaunchError(instanceID, err)
		return err
	}
	err = launcher.Launch(minecraft.LaunchConfig{
		Instance:     inst,
		JavaPath:     javaPath,
		MaxRAM:       maxRAM,
		MinRAM:       minRAM,
		JavaArgs:     javaArgs,
		ExtraJVMArgs: extraJVMArgs,
		PackArgs:     packArgs,
		Account:      account,
		GameDir:      gameDir,
		MinecraftDir: filepath.Join(a.cfg.Dir(), "minecraft"),
		VersionJSON:  vjson,
		SaveLogs:     settings.SaveLogs,

		Fullscreen:   fullscreen,
		WindowWidth:  windowWidth,
		WindowHeight: windowHeight,

		DedicatedGPU:    settings.UseDedicatedGPU,
		LegacyProxyPort: legacyPort,
		Sandbox:         box,
		LinuxPerf: minecraft.LinuxPerf{
			GameMode:     settings.UseGameMode,
			MangoHud:     settings.UseMangoHud,
			Zink:         settings.UseZink,
			SystemGLFW:   settings.UseSystemGLFW,
			SystemOpenAL: settings.UseSystemOpenAL,
		},

		PreLaunchCommand: preLaunch,
		WrapperCommand:   wrapper,
		PostExitCommand:  postExit,
		EnvVars:          envVars,

		AutoJoinType:   autoJoinType(icfg),
		AutoJoinWorld:  icfg.AutoJoinWorld,
		AutoJoinServer: icfg.AutoJoinServer,
	})
	if err != nil {
		releaseBox()
		a.sessionsM.Remove(account.ID, build.ID)
		{
			_f, _a0, _a1 := a.restoreBuildSkinAfterExit, build.ID, account.ID
			go func() {
				defer crashguard.Recover("a.restoreBuildSkinAfterExit")
				_f(_a0, _a1)
			}()
		}
		a.emitLaunchError(instanceID, err)
		return err
	}
	a.emitLaunchDone(instanceID)
	a.sessionsM.Recheck()
	a.saveRunningGame(build.ID, account.ID, launcher.PID())
	a.startGameMetrics(build.ID, launcher.PID())
	a.lastInstanceID = build.ID
	a.activeInstanceID = build.ID
	a.consoleDiagMu.Lock()
	delete(a.consoleExit, build.ID)
	delete(a.consoleDiag, build.ID)
	delete(a.consoleDiagAt, build.ID)
	a.consoleDiagMu.Unlock()
	a.emit("game:started", build.ID)
	a.emit("build:started", model.BuildStartEvent{
		BuildID:     build.ID,
		AccountID:   account.ID,
		AccountName: account.Username,
		StartedAt:   time.Now().UnixMilli(),
	})
	if a.rpc != nil {
		a.rpc.AddBuild(discordrpc.BuildInfo{
			ID:        build.ID,
			Name:      build.Name,
			Loader:    build.Loader,
			MCVersion: build.MCVersion,
			StartTS:   time.Now().Unix(),
		})
	}
	a.socialGameStarted(build.ID, build.Name, a.cfg.GetInstanceConfig(build.ID).Color)
	a.maybeAutoShowConsole("launch", build.ID)
	if !a.shortcutWindowGameStarted(build.ID) {
		a.applyGameLaunchWindow()
	}
	return nil
}

// wireSessionLauncher підвішує на окремий Launcher сесії хендлери виводу, виходу та ігрового часу.
func (a *App) wireSessionLauncher(l *minecraft.Launcher, account model.Account, build *launchBuild, buf *console.Buffer, restored *runningGameEntry) {
	repairSessionStart := time.Now()
	if restored != nil && restored.SavedAt > 0 {
		repairSessionStart = time.Unix(restored.SavedAt, 0)
	}
	l.SetOutputHandler(func(line string) {
		if buf != nil {
			buf.Append(line)
		}
	})
	l.SetExitHandler(func(code int) {
		wasUserStop := a.stoppedByUser.Swap(false)
		a.lastExitWasUserStop.Store(wasUserStop)
		if buf != nil {
			lvl := console.LevelSystem
			if code != 0 && !wasUserStop {
				lvl = console.LevelError
			}
			buf.AppendLevel(lvl, fmt.Sprintf("Процес гри завершено з кодом виходу %d", code))
		}
		a.consoleDiagMu.Lock()
		a.consoleExit[build.ID] = code
		a.consoleDiagMu.Unlock()
		if restored != nil && a.cfg.GetSettings().RecordGameTime {
			started := time.Unix(restored.SavedAt, 0)
			if restored.SavedAt <= 0 {
				started = time.Now()
			}
			if secs := int64(time.Since(started).Seconds()); secs > 0 {
				_ = a.cfg.AddPlaytime(restored.BuildID, secs)
				_ = a.cfg.AddPlaytimeSession(restored.BuildID, restored.AccountID, restored.AccountName, secs, started)
				a.scheduleCloudPlaytimeSync(15 * time.Second)
			}
		}
		a.stopGameMetrics(build.ID)
		a.onGameExitRepair(build, account, buf, code, wasUserStop, repairSessionStart)
		a.emit("game:exit", code)
		a.emit("build:exit", model.BuildExitEvent{
			BuildID:     build.ID,
			AccountID:   account.ID,
			Code:        code,
			WasUserStop: wasUserStop,
		})
		if a.rpc != nil {
			a.rpc.RemoveBuild(build.ID)
		}
		a.socialGameExited(build.ID)
		a.sessionsM.Remove(account.ID, build.ID)
		a.backupPackWorldsAfterExit(build.ID)
		a.multiAfterExit(build.ID)
		a.syncPackAfterExit(build.ID)
		a.stopLinkedServers(build.ID)
		a.clearRunningGame(build.ID, account.ID)
		{
			_f, _a0, _a1 := a.restoreBuildSkinAfterExit, build.ID, account.ID
			go func() {
				defer crashguard.Recover("a.restoreBuildSkinAfterExit")
				_f(_a0, _a1)
			}()
		}
		if !a.shortcutWindowGameExited(build.ID, code, wasUserStop) {
			a.applyGameExitWindow(code, wasUserStop)
		}
		if code != 0 && !wasUserStop {
			a.maybeAutoShowConsole("crash", build.ID)
		} else if code == 0 {
			a.maybeAutoShowConsole("close", build.ID)
		}
	})
	l.SetPlaytimeHandler(func(instanceID string, seconds int64, startedAt time.Time) {
		if a.cfg.GetSettings().RecordGameTime && seconds > 0 {
			_ = a.cfg.AddPlaytime(instanceID, seconds)
			acc := a.cfg.ActiveAccount()
			_ = a.cfg.AddPlaytimeSession(instanceID, acc.ID, acc.Username, seconds, startedAt)
			a.scheduleCloudPlaytimeSync(15 * time.Second)
		}
	})
}

func (a *App) CancelGameInstall(instanceID string) {
	if instanceID == "" {
		return
	}
	a.launchCancelReq.Store(instanceID, struct{}{})
	if a.isLaunchTracked(instanceID) {
		a.PauseDownload(instanceID)
	}
	active, _ := a.activeInstallID.Load().(string)
	if active != instanceID {
		return
	}
	a.inst.RequestCancelInstall()
}

// launchCancelCheck — чи скасовано запуск саме цієї збірки (спільні завдання відписують лише її).
func (a *App) launchCancelCheck(instanceID string) func() bool {
	return func() bool {
		_, ok := a.launchCancelReq.Load(instanceID)
		return ok
	}
}

// launchAborted — чи гравець скасував запуск цієї збірки.
func (a *App) launchAborted(instanceID string) bool {
	if _, ok := a.launchCancelReq.LoadAndDelete(instanceID); !ok {
		return false
	}
	a.emitLaunchCancelled(instanceID)
	return true
}

// StopGame зупиняє "останню запущену" збірку на активному акаунті.
func (a *App) StopGame() error {
	a.stoppedByUser.Store(true)
	acc := a.cfg.ActiveAccount()
	if acc.ID == "" {
		return nil
	}
	if a.lastInstanceID != "" && a.sessionsM.IsRunning(acc.ID, a.lastInstanceID) {
		if err := a.sessionsM.Stop(acc.ID, a.lastInstanceID); err != nil {
			a.stoppedByUser.Store(false)
			return err
		}
		return nil
	}
	for _, s := range a.sessionsM.Snapshot() {
		if s.AccountID == acc.ID {
			if err := a.sessionsM.Stop(s.AccountID, s.BuildID); err != nil {
				a.stoppedByUser.Store(false)
				return err
			}
			return nil
		}
	}
	return nil
}

// StopInstance зупиняє гру конкретної збірки на активному акаунті.
func (a *App) StopInstance(instanceID string) error {
	if instanceID == "" {
		return fmt.Errorf("порожній instanceID")
	}
	a.stoppedByUser.Store(true)
	acc := a.cfg.ActiveAccount()
	if acc.ID == "" {
		a.stoppedByUser.Store(false)
		return fmt.Errorf("немає активного акаунта")
	}
	if err := a.sessionsM.Stop(acc.ID, instanceID); err != nil {
		a.stoppedByUser.Store(false)
		return err
	}
	return nil
}

// IsGameRunning — чи запущена будь-яка гра (на будь-якому акаунті).
func (a *App) IsGameRunning() bool { return a.sessionsM.AnyRunning() }

func (a *App) WasLastExitUserStop() bool { return a.lastExitWasUserStop.Load() }

// LaunchInstanceOnServer запускає збірку і одразу приєднує гравця до вказаного сервера через --quickPlayMultiplayer.
func (a *App) LaunchInstanceOnServer(instanceID, address string) error {
	if err := a.shareLockErr("build", instanceID); err != nil {
		a.emitLaunchError(instanceID, err)
		return err
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("порожня адреса сервера")
	}
	a.launchServerOverrideMu.Lock()
	if a.launchServerOverride == nil {
		a.launchServerOverride = map[string]string{}
	}
	a.launchServerOverride[instanceID] = address
	a.launchServerOverrideMu.Unlock()
	defer func() {
		a.launchServerOverrideMu.Lock()
		delete(a.launchServerOverride, instanceID)
		a.launchServerOverrideMu.Unlock()
	}()
	return a.LaunchInstance(instanceID)
}

// SetLaunchClickAccount фіксує акаунт, активний на боці фронтенду саме В момент кліку «Грати».
func (a *App) SetLaunchClickAccount(instanceID, accountID string) {
	if instanceID == "" || accountID == "" {
		return
	}
	a.launchClickAccountMu.Lock()
	if a.launchClickAccount == nil {
		a.launchClickAccount = map[string]string{}
	}
	a.launchClickAccount[instanceID] = accountID
	a.launchClickAccountMu.Unlock()
}

// LaunchInstanceShortcut запускає збірку з ярлика з персональними опціями ярлика.
func (a *App) LaunchInstanceShortcut(instanceID, accountID, autoJoinServer string) error {
	if err := a.shareLockErr("build", instanceID); err != nil {
		a.emitLaunchError(instanceID, err)
		return err
	}
	if accountID != "" {
		a.launchAccountOverrideMu.Lock()
		if a.launchAccountOverride == nil {
			a.launchAccountOverride = map[string]string{}
		}
		a.launchAccountOverride[instanceID] = accountID
		a.launchAccountOverrideMu.Unlock()
		defer func() {
			a.launchAccountOverrideMu.Lock()
			delete(a.launchAccountOverride, instanceID)
			a.launchAccountOverrideMu.Unlock()
		}()
	}
	if autoJoinServer != "" {
		a.launchServerOverrideMu.Lock()
		if a.launchServerOverride == nil {
			a.launchServerOverride = map[string]string{}
		}
		a.launchServerOverride[instanceID] = autoJoinServer
		a.launchServerOverrideMu.Unlock()
		defer func() {
			a.launchServerOverrideMu.Lock()
			delete(a.launchServerOverride, instanceID)
			a.launchServerOverrideMu.Unlock()
		}()
	}
	return a.LaunchInstance(instanceID)
}

// GetLaunchWarnings аналізує збірку перед запуском і вирішує, чи показувати попередження: 1.
func (a *App) GetLaunchWarnings(packID string) model.LaunchWarnings {
	w := model.LaunchWarnings{PackID: packID}
	settings := a.cfg.GetSettings()
	w.WarningsEnabled = settings.ShowRamWarnings

	build, _ := a.resolveLaunchBuild(packID)
	icfg := a.cfg.GetInstanceConfig(packID)
	if build != nil {
		eff := a.launchConfig(packID, build)
		icfg.MaxRAMOverride = eff.MaxRAMOverride
	}
	w.EffectiveRAMMB = launchMaxRAM(build, settings.MaxRAM, icfg.MaxRAMOverride)
	if build != nil {
		w.RecommendedRAMMB = build.RecommendedRAMMB
	}
	w.RecommendedDismissed = icfg.RecommendedRamDismissed
	w.LowRamDismissed = icfg.LowRamDismissed

	si := sysinfo.Collect("")
	w.TotalRAMMB = si.TotalRAMMB
	w.AvailableRAMMB = si.FreeRAMMB
	w.ShowRecommended = w.WarningsEnabled && w.EffectiveRAMMB < w.RecommendedRAMMB && !w.RecommendedDismissed
	w.ShowLowRam = w.WarningsEnabled && w.TotalRAMMB > 0 && int64(w.EffectiveRAMMB) > w.AvailableRAMMB && !w.LowRamDismissed
	return w
}

// DismissPackWarning зберігає «не показувати знову» для попередження.
func (a *App) DismissPackWarning(packID, kind string) error {
	icfg := a.cfg.GetInstanceConfig(packID)
	icfg.ID = packID
	switch kind {
	case "recommended":
		icfg.RecommendedRamDismissed = true
	case "lowram":
		icfg.LowRamDismissed = true
	case "controller":
		icfg.ControllerPromptDismissed = true
	default:
		return fmt.Errorf("невідомий тип попередження: %s", kind)
	}
	return a.cfg.SaveInstanceConfig(icfg)
}

// autoJoinType повертає AutoJoinType для запуску.
func autoJoinType(icfg model.InstanceConfig) string {
	if !icfg.AutoJoinEnabled {
		return ""
	}
	switch icfg.AutoJoinType {
	case "world":
		if strings.TrimSpace(icfg.AutoJoinWorld) != "" {
			return "world"
		}
	case "server":
		if strings.TrimSpace(icfg.AutoJoinServer) != "" {
			return "server"
		}
	}
	return ""
}
