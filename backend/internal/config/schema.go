package config

import (
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/winbehavior"
)

func intPtr(v int) *int { return &v }

// notifyDurationRange — діапазон часу показу картки сповіщення (секунди).
var notifyDurationRange = struct{ min, max int }{min: 3, max: 60}

// SettingsSchema — архітектура налаштувань лаунчера.
func SettingsSchema() []model.SettingDef {
	return []model.SettingDef{
		{Key: "autoUpdate", Type: "bool", Group: "general", Label: "settings.autoUpdate", Desc: "settings.autoUpdateDesc", Default: true},
		{Key: "updateChannel", Type: "select", Group: "general", Label: "settings.updateChannel", Desc: "settings.updateChannelDesc", Default: "stable",
			Options: []model.SettingOption{
				{Value: "stable", Label: "settings.channel.stable"},
				{Value: "beta", Label: "settings.channel.beta"},
			}},
		{Key: "saveLogs", Type: "bool", Group: "general", Label: "settings.saveLogs", Desc: "settings.saveLogsDesc", Default: true},
		{Key: "autoDownloadAfterCreate", Type: "bool", Group: "general", Label: "settings.autoDownloadAfterCreate", Desc: "settings.autoDownloadAfterCreateDesc", Default: true},
		{Key: "disableSkins", Type: "bool", Group: "general", Label: "settings.disableSkins", Desc: "settings.disableSkinsDesc", Default: false},
		{Key: "disableMojangSkinFallback", Type: "bool", Group: "general", Label: "settings.disableMojangSkinFallback", Desc: "settings.disableMojangSkinFallbackDesc", Default: false},
		{Key: "disableP2P", Type: "bool", Group: "general", Label: "settings.disableP2P", Desc: "settings.disableP2PDesc", Default: false},
		{Key: "language", Type: "language", Group: "appearance", Label: "settings.language", Desc: "settings.languageDesc", Default: "uk",
			Options: []model.SettingOption{
				{Value: "uk", Label: "language.uk"},
				{Value: "en", Label: "language.en"},
				{Value: "auto", Label: "language.auto"},
			}},
		{Key: "accent", Type: "accent", Group: "appearance", Label: "settings.accent", Desc: "settings.accentDesc", Default: "orange",
			Options: []model.SettingOption{
				{Value: "orange", Label: "accent.orange"},
				{Value: "violet", Label: "accent.violet"},
				{Value: "green", Label: "accent.green"},
				{Value: "blue", Label: "accent.blue"},
				{Value: "red", Label: "accent.red"},
				{Value: "sunset", Label: "accent.sunset"},
				{Value: "ocean", Label: "accent.ocean"},
				{Value: "aurora", Label: "accent.aurora"},
				{Value: "custom", Label: "accent.custom"},
			}},
		{Key: "accentCustom", Type: "color", Group: "appearance", Label: "settings.accentCustom", Desc: "settings.accentCustomDesc", Default: "#ff8a00", Multiline: false},
		{Key: "accentCustom2", Type: "color", Group: "appearance", Label: "settings.accentCustom2", Desc: "settings.accentCustom2Desc", Default: "#ff5e00", Multiline: false},
		{Key: "accentCustomMode", Type: "select", Group: "appearance", Label: "settings.accentCustomMode", Desc: "settings.accentCustomModeDesc", Default: "flat",
			Options: []model.SettingOption{
				{Value: "flat", Label: "settings.accentCustomMode.flat"},
				{Value: "gradient", Label: "settings.accentCustomMode.gradient"},
			}},
		{Key: "uiScale", Type: "int", Group: "appearance", Label: "settings.uiScale", Desc: "settings.uiScaleDesc", Default: 100, Min: intPtr(70), Max: intPtr(150), Step: intPtr(5)},
		{Key: "theme", Type: "select", Group: "appearance", Label: "settings.theme", Desc: "settings.themeDesc", Default: "dark",
			Options: []model.SettingOption{
				{Value: "system", Label: "settings.theme.system"},
				{Value: "dark", Label: "settings.theme.dark"},
				{Value: "light", Label: "settings.theme.light"},
				{Value: "oled", Label: "settings.theme.oled"},
				{Value: "custom", Label: "settings.theme.custom"},
			}},
		{Key: "themeCustomBg", Type: "color", Group: "appearance", Label: "settings.themeCustomBg", Desc: "settings.themeCustomBgDesc", Default: "#0f0f0f", Multiline: false},
		{Key: "themeCustomCard", Type: "color", Group: "appearance", Label: "settings.themeCustomCard", Desc: "settings.themeCustomCardDesc", Default: "#161616", Multiline: false},
		{Key: "themeCustomText", Type: "color", Group: "appearance", Label: "settings.themeCustomText", Desc: "settings.themeCustomTextDesc", Default: "#ffffff", Multiline: false},
		{Key: "animationsEnabled", Type: "bool", Group: "appearance", Label: "settings.animationsEnabled", Desc: "settings.animationsEnabledDesc", Default: true},
		{Key: "sidebarAnimAlways", Type: "bool", Group: "appearance", Label: "settings.sidebarAnimAlways", Desc: "settings.sidebarAnimAlwaysDesc", Default: false},
		{Key: "pinnedServersCompact", Type: "bool", Group: "appearance", Label: "settings.pinnedServersCompact", Desc: "settings.pinnedServersCompactDesc", Default: false},
		{Key: "packBannerFull", Type: "bool", Group: "appearance", Label: "settings.packBannerFull", Desc: "settings.packBannerFullDesc", Default: false},
		{Key: "winterMode", Type: "bool", Group: "appearance", Label: "settings.winterMode", Desc: "settings.winterModeDesc", Default: true},
		{Key: "font", Type: "select", Group: "appearance", Label: "settings.font", Desc: "settings.fontDesc", Default: "inter",
			Options: []model.SettingOption{
				{Value: "inter", Label: "settings.font.inter"},
				{Value: "system", Label: "settings.font.system"},
				{Value: "jetbrains", Label: "settings.font.jetbrains"},
				{Value: "segoe", Label: "settings.font.segoe"},
				{Value: "roboto", Label: "settings.font.roboto"},
				{Value: "consolas", Label: "settings.font.consolas"},
				{Value: "verdana", Label: "settings.font.verdana"},
				{Value: "georgia", Label: "settings.font.georgia"},
				{Value: "custom", Label: "settings.font.custom"},
			}},
		{Key: "fontPath", Type: "string", Group: "appearance", Label: "settings.fontPath", Desc: "settings.fontPathDesc", Default: "", Action: "fontFile", Placeholder: "C:\\...\\MyFont.ttf"},

		{Key: "curseForgeApiKey", Type: "string", Group: "curseforge", Label: "settings.curseForgeApiKey", Desc: "settings.curseForgeApiKeyDesc", Default: "", Placeholder: "settings.curseForgeApiKeyPlaceholder", Multiline: false},
		{Key: "useModrinthForBlocked", Type: "bool", Group: "curseforge", Label: "settings.useModrinthForBlocked", Desc: "settings.useModrinthForBlockedDesc", Default: true},
		{Key: "disableModSuggestions", Type: "bool", Group: "curseforge", Label: "settings.disableModSuggestions", Desc: "settings.disableModSuggestionsDesc", Default: false},
		{Key: "allowAlphaBetaModUpdates", Type: "bool", Group: "curseforge", Label: "settings.allowAlphaBetaModUpdates", Desc: "settings.allowAlphaBetaModUpdatesDesc", Default: false},

		{Key: "maxRAM", Type: "ram", Group: "javaDefaults", Label: "settings.ram", Desc: "settings.ramDesc", Default: 4096, Min: intPtr(1024), Max: intPtr(16384), Step: intPtr(512)},
		{Key: "javaProvider", Type: "select", Group: "javaDefaults", Label: "settings.javaProvider", Desc: "settings.javaProviderDesc", Default: "mojang",
			Options: []model.SettingOption{
				{Value: "mojang", Label: "settings.javaProvider.mojang"},
				{Value: "adoptium", Label: "settings.javaProvider.adoptium"},
				{Value: "zulu", Label: "settings.javaProvider.zulu"},
			}},
		{Key: "javaArgs", Type: "jvmargs", Group: "javaDefaults", Label: "settings.javaArgs", Desc: "settings.javaArgsDesc", Default: ""},
		{Key: "useDedicatedGPU", Type: "bool", Group: "javaDefaults", Label: "settings.useDedicatedGPU", Desc: "settings.useDedicatedGPUDesc", Default: true},
		{Key: "useGameMode", Type: "bool", Group: "javaDefaults", Label: "settings.useGameMode", Desc: "settings.useGameModeDesc", Default: false},
		{Key: "useMangoHud", Type: "bool", Group: "javaDefaults", Label: "settings.useMangoHud", Desc: "settings.useMangoHudDesc", Default: false},
		{Key: "useZink", Type: "bool", Group: "javaDefaults", Label: "settings.useZink", Desc: "settings.useZinkDesc", Default: false},
		{Key: "useSystemGLFW", Type: "bool", Group: "javaDefaults", Label: "settings.useSystemGLFW", Desc: "settings.useSystemGLFWDesc", Default: false},
		{Key: "visualVMPath", Type: "string", Group: "javaDefaults", Label: "settings.visualVMPath", Desc: "", Default: "", Action: "browse"},
		{Key: "jprofilerPath", Type: "string", Group: "javaDefaults", Label: "settings.jprofilerPath", Desc: "", Default: "", Action: "browse"},
		{Key: "useSystemOpenAL", Type: "bool", Group: "javaDefaults", Label: "settings.useSystemOpenAL", Desc: "settings.useSystemOpenALDesc", Default: false},

		{Key: "performanceMode", Type: "bool", Group: "performance", Label: "settings.performanceMode", Desc: "settings.performanceModeDesc", Default: false},
		{Key: "inactiveWindowMode", Type: "select", Group: "performance", Label: "settings.inactiveWindowMode", Desc: "settings.inactiveWindowModeDesc", Default: "freeze",
			Options: []model.SettingOption{
				{Value: "freeze", Label: "settings.inactiveWindowMode.freeze"},
				{Value: "memory", Label: "settings.inactiveWindowMode.memory"},
				{Value: "off", Label: "settings.inactiveWindowMode.off"},
			}},
		{Key: "hardwareAcceleration", Type: "bool", Group: "performance", Label: "settings.hardwareAcceleration", Desc: "settings.hardwareAccelerationDesc", Default: true},
		{Key: "lowMemoryMode", Type: "bool", Group: "performance", Label: "settings.lowMemoryMode", Desc: "settings.lowMemoryModeDesc", Default: false},

		{Key: "consoleMaxLines", Type: "int", Group: "console", Label: "settings.consoleMaxLines", Desc: "settings.consoleMaxLinesDesc", Default: 10000, Min: intPtr(100), Max: intPtr(50000), Step: intPtr(100)},
		{Key: "consoleInfoColor", Type: "color", Group: "console", Label: "settings.consoleInfoColor", Desc: "settings.consoleInfoColorDesc", Default: "#8fd3ff", Multiline: false},
		{Key: "consoleWarnColor", Type: "color", Group: "console", Label: "settings.consoleWarnColor", Desc: "settings.consoleWarnColorDesc", Default: "#ffd166", Multiline: false},
		{Key: "consoleErrorColor", Type: "color", Group: "console", Label: "settings.consoleErrorColor", Desc: "settings.consoleErrorColorDesc", Default: "#ff6b6b", Multiline: false},
		{Key: "consoleWrap", Type: "bool", Group: "console", Label: "settings.consoleWrap", Desc: "settings.consoleWrapDesc", Default: false},
		{Key: "consoleFontSize", Type: "int", Group: "console", Label: "settings.consoleFontSize", Desc: "settings.consoleFontSizeDesc", Default: 12, Min: intPtr(9), Max: intPtr(24), Step: intPtr(1)},
		{Key: "consoleFontFamily", Type: "select", Group: "console", Label: "settings.consoleFontFamily", Desc: "settings.consoleFontFamilyDesc", Default: "mono",
			Options: []model.SettingOption{
				{Value: "mono", Label: "settings.consoleFont.mono"},
				{Value: "sans", Label: "settings.consoleFont.sans"},
				{Value: "custom", Label: "settings.consoleFont.custom"},
			}},
		{Key: "consoleFontPath", Type: "string", Group: "console", Label: "settings.consoleFontPath", Desc: "settings.consoleFontPathDesc", Default: "", Action: "fontFile", Placeholder: "C:\\...\\MyMono.ttf"},
		{Key: "consoleFontMode", Type: "select", Group: "console", Label: "settings.consoleFontMode", Desc: "settings.consoleFontModeDesc", Default: "all",
			Options: []model.SettingOption{
				{Value: "all", Label: "settings.consoleFontMode.all"},
				{Value: "perType", Label: "settings.consoleFontMode.perType"},
			}},
		{Key: "consoleInfoFont", Type: "select", Group: "console", Label: "settings.consoleInfoFont", Desc: "settings.consoleInfoFontDesc", Default: "mono",
			Options: []model.SettingOption{
				{Value: "mono", Label: "settings.consoleFont.mono"},
				{Value: "sans", Label: "settings.consoleFont.sans"},
				{Value: "custom", Label: "settings.consoleFont.custom"},
			}},
		{Key: "consoleWarnFont", Type: "select", Group: "console", Label: "settings.consoleWarnFont", Desc: "settings.consoleWarnFontDesc", Default: "mono",
			Options: []model.SettingOption{
				{Value: "mono", Label: "settings.consoleFont.mono"},
				{Value: "sans", Label: "settings.consoleFont.sans"},
				{Value: "custom", Label: "settings.consoleFont.custom"},
			}},
		{Key: "consoleErrorFont", Type: "select", Group: "console", Label: "settings.consoleErrorFont", Desc: "settings.consoleErrorFontDesc", Default: "mono",
			Options: []model.SettingOption{
				{Value: "mono", Label: "settings.consoleFont.mono"},
				{Value: "sans", Label: "settings.consoleFont.sans"},
				{Value: "custom", Label: "settings.consoleFont.custom"},
			}},
		{Key: "consoleAI", Type: "bool", Group: "console", Label: "settings.consoleAI", Desc: "settings.consoleAIDesc", Default: true},
		{Key: "consoleAIKey", Type: "string", Group: "console", Label: "settings.consoleAIKey", Desc: "settings.consoleAIKeyDesc", Default: "", Placeholder: "settings.consoleAIKeyPlaceholder"},
		{Key: "showConsoleOnLaunch", Type: "bool", Group: "console", Label: "settings.showConsoleOnLaunch", Desc: "settings.showConsoleOnLaunchDesc", Default: false},
		{Key: "showConsoleOnCrash", Type: "bool", Group: "console", Label: "settings.showConsoleOnCrash", Desc: "settings.showConsoleOnCrashDesc", Default: true},
		{Key: "showConsoleOnClose", Type: "bool", Group: "console", Label: "settings.showConsoleOnClose", Desc: "settings.showConsoleOnCloseDesc", Default: false},
		{Key: "disableAutoRepair", Type: "bool", Group: "console", Label: "settings.disableAutoRepair", Desc: "settings.disableAutoRepairDesc", Default: false},

		{Key: "maxConcurrentDownloads", Type: "int", Group: "tasks", Label: "settings.maxConcurrentDownloads", Desc: "settings.maxConcurrentDownloadsDesc", Default: 10, Min: intPtr(1), Max: intPtr(32), Step: intPtr(1)},
		{Key: "maxRetries", Type: "int", Group: "tasks", Label: "settings.maxRetries", Desc: "settings.maxRetriesDesc", Default: 6, Min: intPtr(1), Max: intPtr(20), Step: intPtr(1)},
		{Key: "proxyMode", Type: "select", Group: "tasks", Label: "settings.proxyMode", Desc: "settings.proxyModeDesc", Default: "system",
			Options: []model.SettingOption{
				{Value: "system", Label: "settings.proxyMode.system"},
				{Value: "none", Label: "settings.proxyMode.none"},
				{Value: "http", Label: "settings.proxyMode.http"},
				{Value: "socks5", Label: "settings.proxyMode.socks5"},
			}},
		{Key: "proxyHost", Type: "string", Group: "tasks", Label: "settings.proxyHost", Desc: "", Default: "", Placeholder: "proxy.example.com",
			ShowIf: []model.SettingCond{{Key: "proxyMode", In: []string{"http", "socks5"}}}},
		{Key: "proxyPort", Type: "int", Group: "tasks", Label: "settings.proxyPort", Desc: "", Default: 0, Min: intPtr(0), Max: intPtr(65535), Step: intPtr(1),
			ShowIf: []model.SettingCond{{Key: "proxyMode", In: []string{"http", "socks5"}}}},
		{Key: "proxyUser", Type: "string", Group: "tasks", Label: "settings.proxyUser", Desc: "", Default: "",
			ShowIf: []model.SettingCond{{Key: "proxyMode", In: []string{"http", "socks5"}}}},
		{Key: "proxyPassword", Type: "string", Group: "tasks", Label: "settings.proxyPassword", Desc: "", Default: "",
			ShowIf: []model.SettingCond{{Key: "proxyMode", In: []string{"http", "socks5"}}}},
		{Key: "httpTimeoutSec", Type: "int", Group: "tasks", Label: "settings.httpTimeout", Desc: "settings.httpTimeoutDesc", Default: 60, Min: intPtr(5), Max: intPtr(600), Step: intPtr(5)},

		{Key: "preLaunchCommand", Type: "string", Group: "commands", Label: "settings.preLaunchCommand", Desc: "settings.preLaunchCommandDesc", Default: "", Placeholder: "echo start", Multiline: true},
		{Key: "wrapperCommand", Type: "string", Group: "commands", Label: "settings.wrapperCommand", Desc: "settings.wrapperCommandDesc", Default: "", Placeholder: "optirun"},
		{Key: "postExitCommand", Type: "string", Group: "commands", Label: "settings.postExitCommand", Desc: "settings.postExitCommandDesc", Default: "", Placeholder: "echo exit", Multiline: true},
		{Key: "envVars", Type: "string", Group: "commands", Label: "settings.envVars", Desc: "settings.envVarsDesc", Default: "", Placeholder: "KEY=VALUE", Multiline: true},

		{Key: "fullscreen", Type: "bool", Group: "game", Label: "settings.fullscreen", Desc: "settings.fullscreenDesc", Default: false},
		{Key: "windowWidth", Type: "int", Group: "game", Label: "settings.windowWidth", Desc: "settings.windowWidthDesc", Default: 854, Min: intPtr(480), Max: intPtr(7680), Step: intPtr(10)},
		{Key: "windowHeight", Type: "int", Group: "game", Label: "settings.windowHeight", Desc: "settings.windowHeightDesc", Default: 480, Min: intPtr(360), Max: intPtr(4320), Step: intPtr(10)},

		{Key: "showRamWarnings", Type: "bool", Group: "warnings", Label: "settings.showRamWarnings", Desc: "settings.showRamWarningsDesc", Default: true},
		{Key: "showServerWarnings", Type: "bool", Group: "warnings", Label: "settings.showServerWarnings", Desc: "settings.showServerWarningsDesc", Default: true},
		{Key: "serverWarnIgnoreRam", Type: "bool", Group: "warnings", Label: "settings.serverWarnRam", Desc: "settings.serverWarnRamDesc", Default: false},
		{Key: "serverWarnIgnoreJava", Type: "bool", Group: "warnings", Label: "settings.serverWarnJava", Desc: "settings.serverWarnJavaDesc", Default: false},
		{Key: "serverWarnIgnoreDisk", Type: "bool", Group: "warnings", Label: "settings.serverWarnDisk", Desc: "settings.serverWarnDiskDesc", Default: false},
		{Key: "serverWarnIgnoreCrash", Type: "bool", Group: "warnings", Label: "settings.serverWarnCrash", Desc: "settings.serverWarnCrashDesc", Default: false},
		{Key: "confirmOnStop", Type: "bool", Group: "warnings", Label: "settings.confirmOnStop", Desc: "settings.confirmOnStopDesc", Default: true},
		{Key: "tempModsDeleteByDefault", Type: "bool", Group: "warnings", Label: "settings.tempModsDeleteByDefault", Desc: "settings.tempModsDeleteByDefaultDesc", Default: false},

		{Key: "showGameTime", Type: "bool", Group: "gameTime", Label: "settings.showGameTime", Desc: "settings.showGameTimeDesc", Default: false},
		{Key: "recordGameTime", Type: "bool", Group: "gameTime", Label: "settings.recordGameTime", Desc: "settings.recordGameTimeDesc", Default: true},
		{Key: "disableCloudPlaytime", Type: "bool", Group: "gameTime", Label: "settings.disableCloudPlaytime", Desc: "settings.disableCloudPlaytimeDesc", Default: false},
		{Key: "showTotalGameTime", Type: "bool", Group: "gameTime", Label: "settings.showTotalGameTime", Desc: "settings.showTotalGameTimeDesc", Default: false},
		{Key: "gameTimeInHours", Type: "bool", Group: "gameTime", Label: "settings.gameTimeInHours", Desc: "settings.gameTimeInHoursDesc", Default: false},
		{Key: "showSessionTime", Type: "bool", Group: "gameTime", Label: "settings.showSessionTime", Desc: "settings.showSessionTimeDesc", Default: true},
		{Key: "showGameTimeOnPage", Type: "bool", Group: "gameTime", Label: "settings.showGameTimeOnPage", Desc: "settings.showGameTimeOnPageDesc", Default: true},

		{Key: "discordRpcEnabled", Type: "bool", Group: "discord", Label: "settings.discordRPCEnabled", Desc: "settings.discordRPCEnabledDesc", Default: true},
		{Key: "discordRPCDetails", Type: "string", Group: "discord", Label: "settings.discordRPCDetails", Desc: "settings.discordRPCDetailsDesc", Default: "{pack}", Placeholder: "{pack}"},
		{Key: "discordRPCState", Type: "string", Group: "discord", Label: "settings.discordRPCState", Desc: "settings.discordRPCStateDesc", Default: "{list}", Placeholder: "{list}"},

		{Key: "cleanupAfterPackDelete", Type: "bool", Group: "storage", Label: "settings.storage.autoDeleteVersions", Desc: "settings.storage.autoDeleteVersionsDesc", Default: true},
		{Key: "hashOldPacks", Type: "bool", Group: "storage", Label: "settings.storage.hashOldPacks", Desc: "settings.storage.hashOldPacksDesc", Default: false},

		{Key: "startupMode", Type: "choice", Group: "startup", Label: "settings.startupMode", Desc: "settings.startupModeDesc", Default: winbehavior.StartupWindow,
			Options: []model.SettingOption{
				{Value: winbehavior.StartupBackground, Label: "settings.startupMode.background", Desc: "settings.startupMode.backgroundDesc", Icon: "ti-bell-ringing"},
				{Value: winbehavior.StartupWindow, Label: "settings.startupMode.window", Desc: "settings.startupMode.windowDesc", Icon: "ti-app-window"},
				{Value: winbehavior.StartupNever, Label: "settings.startupMode.never", Desc: "settings.startupMode.neverDesc", Icon: "ti-player-stop"},
			}},

		{Key: "closeAction", Type: "choice", Group: "windowClose", Label: "settings.closeAction", Desc: "settings.closeActionDesc", Default: winbehavior.CloseQuit,
			Options: []model.SettingOption{
				{Value: winbehavior.CloseQuit, Label: "settings.closeAction.quit", Desc: "settings.closeAction.quitDesc", Icon: "ti-door-exit"},
				{Value: winbehavior.CloseTray, Label: "settings.closeAction.tray", Desc: "settings.closeAction.trayDesc", Icon: "ti-arrow-bar-to-down"},
			}},
		{Key: "minimizeAction", Type: "choice", Group: "windowClose", Label: "settings.minimizeAction", Desc: "settings.minimizeActionDesc", Default: winbehavior.MinimizeTaskbar,
			Options: []model.SettingOption{
				{Value: winbehavior.MinimizeTaskbar, Label: "settings.minimizeAction.taskbar", Desc: "settings.minimizeAction.taskbarDesc", Icon: "ti-layout-bottombar"},
				{Value: winbehavior.MinimizeTray, Label: "settings.minimizeAction.tray", Desc: "settings.minimizeAction.trayDesc", Icon: "ti-arrow-bar-to-down"},
			}},

		{Key: "gameLaunchAction", Type: "choice", Group: "windowGame", Label: "settings.gameLaunchAction", Desc: "settings.gameLaunchActionDesc", Default: winbehavior.LaunchKeep,
			Options: []model.SettingOption{
				{Value: winbehavior.LaunchKeep, Label: "settings.gameLaunchAction.keep", Desc: "settings.gameLaunchAction.keepDesc", Icon: "ti-app-window"},
				{Value: winbehavior.LaunchMinimize, Label: "settings.gameLaunchAction.minimize", Desc: "settings.gameLaunchAction.minimizeDesc", Icon: "ti-layout-bottombar"},
				{Value: winbehavior.LaunchTray, Label: "settings.gameLaunchAction.tray", Desc: "settings.gameLaunchAction.trayDesc", Icon: "ti-arrow-bar-to-down"},
			}},
		{Key: "gameLaunchDelaySec", Type: "int", Group: "windowGame", Label: "settings.gameLaunchDelaySec", Desc: "settings.gameLaunchDelaySecDesc", Default: 0,
			Min: intPtr(0), Max: intPtr(winbehavior.MaxLaunchDelaySec), Step: intPtr(1),
			ShowIf: []model.SettingCond{{Key: "gameLaunchAction", In: []string{winbehavior.LaunchMinimize, winbehavior.LaunchTray}}}},
		{Key: "gameExitAction", Type: "choice", Group: "windowGame", Label: "settings.gameExitAction", Desc: "settings.gameExitActionDesc", Default: winbehavior.ExitRestore,
			Options: []model.SettingOption{
				{Value: winbehavior.ExitRestore, Label: "settings.gameExitAction.restore", Desc: "settings.gameExitAction.restoreDesc", Icon: "ti-arrow-back-up"},
				{Value: winbehavior.ExitStay, Label: "settings.gameExitAction.stay", Desc: "settings.gameExitAction.stayDesc", Icon: "ti-player-pause"},
				{Value: winbehavior.ExitQuit, Label: "settings.gameExitAction.quit", Desc: "settings.gameExitAction.quitDesc", Icon: "ti-door-exit"},
			}},
		{Key: "restoreOnCrash", Type: "bool", Group: "windowGame", Label: "settings.restoreOnCrash", Desc: "settings.restoreOnCrashDesc", Default: true,
			ShowIf: []model.SettingCond{{Key: "gameExitAction", In: []string{winbehavior.ExitStay, winbehavior.ExitQuit}}}},

		{Key: "notifyEnabled", Type: "bool", Group: "notifications", Label: "settings.notifyEnabled", Desc: "settings.notifyEnabledDesc", Default: true},
		{Key: "notifyDurationSec", Type: "int", Group: "notifications", Label: "settings.notifyDurationSec", Desc: "settings.notifyDurationSecDesc", Default: 7, Min: intPtr(notifyDurationRange.min), Max: intPtr(notifyDurationRange.max), Step: intPtr(1)},
		{Key: "notifyDnd", Type: "bool", Group: "notifications", Label: "settings.notifyDnd", Desc: "settings.notifyDndDesc", Default: false},
		{Key: "chatMuteAll", Type: "bool", Group: "notifications", Label: "settings.chatMuteAll", Desc: "settings.chatMuteAllDesc", Default: false},
		{Key: "chatMuteSound", Type: "bool", Group: "notifications", Label: "settings.chatMuteSound", Desc: "settings.chatMuteSoundDesc", Default: false},
		{Key: "notifyProfileActivity", Type: "bool", Group: "notifications", Label: "settings.notifyProfileActivity", Desc: "settings.notifyProfileActivityDesc", Default: true},
		{Key: "notifyFriendServers", Type: "bool", Group: "notifications", Label: "settings.notifyFriendServers", Desc: "settings.notifyFriendServersDesc", Default: true},
		{Key: "notifyRemoteControl", Type: "bool", Group: "notifications", Label: "settings.notifyRemoteControl", Desc: "settings.notifyRemoteControlDesc", Default: true},
	}
}
