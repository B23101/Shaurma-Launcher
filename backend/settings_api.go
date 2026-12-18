package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/config"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/sysinfo"
	"shaurma-launcher-backend/internal/update"
	"time"
)

func (a *App) GetSettings() model.Settings { return a.cfg.GetSettings() }

// SaveSettings зберігає налаштування і одразу застосовує ті, що впливають на поточні компоненти.
func (a *App) SaveSettings(s model.Settings) error {
	prevSettings := a.cfg.GetSettings()
	prevAllowAlphaBeta := prevSettings.AllowAlphaBetaModUpdates
	s.PresenceMode = prevSettings.PresenceMode
	s.NotifyDnd = prevSettings.NotifyDnd
	s.DefaultServers = prevSettings.DefaultServers // змінюється лише SetDefaultServers (інакше застарілий стан сторінки затре)
	if err := a.cfg.UpdateSettings(s); err != nil {
		return err
	}
	if s.AllowAlphaBetaModUpdates != prevAllowAlphaBeta {
		a.invalidateModResolveCache()
	}
	a.applyDownloadLimits()
	a.applyProxy()
	setWebviewInactiveTrim(s.InactiveWindowMode != "off")
	a.applyP2PToggle()
	a.notifyHideIfDisabled()
	if a.consoleBuf != nil {
		a.consoleBuf.SetMaxLines(s.ConsoleMaxLines)
	}
	if a.rpc != nil {
		a.rpc.SetConfig(s.DiscordRPCEnabled, s.DiscordRPCDetails, s.DiscordRPCState)
	}
	a.updater.SetChannel(s.UpdateChannel)
	custompack.SetUserCurseForgeAPIKey(s.CurseForgeAPIKey)
	a.applyModrinthBlockedFallback(s.UseModrinthForBlocked)
	a.syncAutostart()
	a.writeUIFlagsFile(s)
	a.applyMemoryProfile(s.LowMemoryMode)
	a.applyWinterLook()
	a.emit("settings:saved")
	return nil
}

func (a *App) GetAppDir() string { return a.cfg.Dir() }

// SaveFolderPaths — залишено для сумісності зі старим wizard-флоу.
func (a *App) SaveFolderPaths(installations, javaPath string) error {
	return nil
}

// GetFolderPaths повертає поточні шляхи всіх тек лаунчера для вкладки «Теки та шляхи».
func (a *App) GetFolderPaths() model.FolderPaths {
	return a.cfg.FolderPaths()
}

// SetFolderPath змінює одну теку лаунчера за іменем (kind).
func (a *App) SetFolderPath(kind, path string) error {
	if err := a.assertFoldersChangeable(); err != nil {
		return err
	}
	if kind == "baseDir" {
		if err := a.SetAppDir(path); err != nil {
			return err
		}
		return a.syncFolderSettings()
	}
	return a.cfg.SetFolderPath(kind, path)
}

// syncFolderSettings підтягує актуальні шляхи збірок/Java у settings.json.
func (a *App) syncFolderSettings() error {
	s := a.cfg.GetSettings()
	if s.InstanceDir == a.cfg.InstancesDir() && s.JavaPath == a.cfg.JavaDir() {
		return nil
	}
	s.InstanceDir = a.cfg.InstancesDir()
	s.JavaPath = a.cfg.JavaDir()
	return a.cfg.UpdateSettings(s)
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// reconcileLegacyFolders — одноразова консолідація легасі-тек у папці даних .shaurm.
func (a *App) reconcileLegacyFolders() {
	defInst := filepath.Join(a.cfg.Dir(), "installations")
	if inst := a.cfg.CustomInstancesDir(); inst != "" && !samePath(inst, defInst) && pathExists(inst) {
		if err := moveTree(inst, defInst); err != nil {
			log.Printf("reconcileLegacyFolders: перенесення збірок %s → %s: %v (лишаємо легасі-шлях)", inst, defInst, err)
		} else {
			s := a.cfg.GetSettings()
			s.InstanceDir = defInst
			_ = a.cfg.UpdateSettings(s)
		}
	}
	defJava := filepath.Join(a.cfg.Dir(), "java")
	if j := a.cfg.CustomJavaDir(); j != "" && !samePath(j, defJava) && pathExists(j) {
		if err := moveTree(j, defJava); err != nil {
			log.Printf("reconcileLegacyFolders: перенесення Java %s → %s: %v (лишаємо легасі-шлях)", j, defJava, err)
		} else {
			s := a.cfg.GetSettings()
			s.JavaPath = defJava
			_ = a.cfg.UpdateSettings(s)
		}
	}
	if !pathExists(a.cfg.CustomInstancesDir()) && !pathExists(a.cfg.CustomJavaDir()) {
		_ = a.cfg.ClearCustomDirs()
	}
}

// GetSettingsSchema повертає декларативну схему налаштувань.
func (a *App) GetSettingsSchema() []model.SettingDef {
	schema := config.SettingsSchema()
	fonts := a.ListFonts()
	if len(fonts) > 0 {
		fontKeys := map[string]bool{
			"font": true, "consoleFontFamily": true,
			"consoleInfoFont": true, "consoleWarnFont": true, "consoleErrorFont": true,
		}
		for i := range schema {
			if schema[i].Type != "select" || !fontKeys[schema[i].Key] {
				continue
			}
			for _, f := range fonts {
				schema[i].Options = append(schema[i].Options, model.SettingOption{
					Value: "file:" + f.Path,
					Label: f.Name,
				})
			}
		}
	}
	return schema
}

// GetSystemInfo повертає інформацію про систему.
func (a *App) GetSystemInfo() model.SystemInfo {
	return sysinfo.Collect(a.cfg.Dir())
}

// GetVersion повертає поточну версію лаунчера для вкладки «Про лаунчер».
func (a *App) GetVersion() string {
	if a.updater != nil {
		return a.updater.CurrentVersion()
	}
	return appVersion
}

// GetPlatform повертає runtime.GOOS ("windows"/"linux"/"darwin") для фронтенду.
func (a *App) GetPlatform() string {
	return runtime.GOOS
}

func (a *App) CheckUpdate() (*update.UpdateInfo, error) {
	a.updater.SetChannel(a.cfg.GetSettings().UpdateChannel)
	info, err := a.updater.Check()
	if err != nil {
		return nil, err
	}
	s := a.cfg.GetSettings()
	s.LastUpdateCheck = time.Now().Format(time.RFC3339)
	_ = a.cfg.UpdateSettings(s)
	return info, nil
}

// UpdateNow — ручне оновлення лаунчера (кнопка «Оновити» в налаштуваннях).
func (a *App) UpdateNow() error {
	if a.srvAPI != nil && a.srvAPI.HasRunningServers() {
		return fmt.Errorf("зупиніть запущені сервери перед оновленням лаунчера")
	}
	return bridgeRunUpdater()
}

func (a *App) IsFirstRun() bool { return a.cfg.IsFirstRun() }

func (a *App) CompleteSetup(s model.Settings) error {
	if err := a.cfg.SetupComplete(s); err != nil {
		return err
	}
	if a.rpc != nil {
		a.rpc.SetConfig(s.DiscordRPCEnabled, s.DiscordRPCDetails, s.DiscordRPCState)
	}
	return nil
}

// GetWizardDefaults повертає дефолтні значення майстра першого запуску.
func (a *App) GetWizardDefaults() model.SetupProgress {
	si := sysinfo.Collect(a.cfg.Dir())
	ram := autoGameRAM(si.TotalRAMMB)
	return model.SetupProgress{
		Step:        1,
		InstanceDir: a.cfg.InstancesDir(),
		JavaPath:    a.cfg.JavaDir(),
		Language:    "uk",
		Accent:      "orange",
		MaxRAM:      ram,
		JavaArgs:    "",
	}
}

func (a *App) GetSetupProgress() model.SetupProgress {
	p, _ := a.cfg.LoadSetupProgress()
	return p
}

// SaveSetupProgress фронтенд викликає при кожній зміні кроку.
func (a *App) SaveSetupProgress(p model.SetupProgress) error {
	return a.cfg.SaveSetupProgress(p)
}

// DetectJava шукає придатну Java і повертає папку Java.
func (a *App) DetectJava() string {
	bundled := a.cfg.JavaDir()
	if _, err := os.Stat(a.cfg.JavaExePath()); err == nil {
		return bundled
	}
	candidates := []string{
		`C:\Program Files\Java\jdk-21\bin\javaw.exe`,
		`C:\Program Files\Java\jdk-17\bin\javaw.exe`,
		`C:\Program Files\Java\jdk-8\bin\javaw.exe`,
		`C:\Program Files\Eclipse Adoptium\jdk-21\bin\javaw.exe`,
		`C:\Program Files\Eclipse Adoptium\jdk-17\bin\javaw.exe`,
		`C:\Program Files\Microsoft\jdk-21\bin\javaw.exe`,
		`C:\Program Files\Microsoft\jdk-17\bin\javaw.exe`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return filepath.Dir(filepath.Dir(p))
		}
	}
	return bundled
}

// GetJavaStatus повертає стан вбудованої Java лаунчера: чи вона вже встановлена у теку лаунчера та шлях до неї.
func (a *App) GetJavaStatus() model.JavaStatus {
	return model.JavaStatus{
		Installed: a.javaInst.IsInstalled(),
		Dir:       a.cfg.JavaDir(),
		ExePath:   a.javaInst.ExePath(),
		Version:   a.javaInst.Version(),
	}
}

// ensureJava встановлює вбудовану Java лаунчера, якщо її ще немає (лаунчер сам ставить Java у свою теку).
func (a *App) ensureJava() error {
	_, err := a.javaInst.EnsureInstalled()
	servers.InvalidateJavaPathCache()
	return err
}

// GetPlaytime повертає записаний ігровий час (секунди на збірку) для вкладки «Ігровий час».
func (a *App) GetPlaytime() map[string]int64 {
	return a.cfg.GetPlaytime()
}

// GetAnalytics повертає повний знімок аналітики ігрового часу для розділу «Аналітика» у «Моїх збірках».
func (a *App) GetAnalytics(accountName string) model.AnalyticsSummary {
	s, err := a.cfg.GetAnalytics(accountName)
	if err != nil {
		return model.AnalyticsSummary{}
	}
	return s
}
