package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const splashWindowID = "updater-splash"

var (
	current       *dllModule
	backendModule *dllModule
	updaterModule *dllModule
)

// shellOldSuffix — суфікс, під яким лишається старий активний exe під час self-update («~»).
const shellOldSuffix = "~"

// looksLikeExecutable — дешевий саніті-чек перед swap.
func looksLikeExecutable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() < 1024*1024 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [4]byte
	if _, err := f.Read(magic[:]); err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return magic[0] == 'M' && magic[1] == 'Z'
	}
	return magic[0] == 0x7F && magic[1] == 'E' && magic[2] == 'L' && magic[3] == 'F'
}

// applyShellSelfUpdate — застосовує <selfExe>.new до власного exe за схемою «~».
func applyShellSelfUpdate() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		return false, ""
	}
	dir := filepath.Dir(exe)
	base := filepath.Base(exe)
	newPath := filepath.Join(dir, base+".new")
	if _, err := os.Stat(newPath); err != nil {
		return false, ""
	}
	if err := verifyPendingComponent(dir, base); err != nil {
		println("shell self-update: rejected unverified component:", err.Error())
		return false, ""
	}
	if !looksLikeExecutable(newPath) {
		println("shell self-update: .new не схожий на exe, пропускаю")
		return false, ""
	}
	oldPath := filepath.Join(dir, base+shellOldSuffix)
	_ = os.Remove(oldPath)
	if err := os.Rename(exe, oldPath); err != nil {
		println("shell self-update: не вдалось перейменувати активний exe:", err.Error())
		return false, ""
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Rename(oldPath, exe)
		println("shell self-update: не вдалось поставити новий exe:", err.Error())
		return false, ""
	}
	println("shell self-update: новий exe на місці, потрібен рестарт")
	return true, exe
}

// applyPendingUpdates — довстановлення .new-компонентів, залишених апдейтером з минулого запуску.
func applyPendingUpdates() {
	dir := exeDir()
	for _, name := range []string{updaterLibraryName(), backendLibraryName()} {
		newPath := filepath.Join(dir, name+".new")
		if _, err := os.Stat(newPath); err != nil {
			continue
		}
		if err := verifyPendingComponent(dir, name); err != nil {
			println("pending update rejected:", name, err.Error())
			continue
		}
		dest := filepath.Join(dir, name)
		backup := dest + ".previous"
		_ = os.Remove(backup)
		hadOld := false
		if err := os.Rename(dest, backup); err == nil {
			hadOld = true
		} else if !os.IsNotExist(err) {
			continue
		}
		if err := os.Rename(newPath, dest); err != nil {
			if hadOld {
				_ = os.Rename(backup, dest)
			}
			println("не вдалось довстановити", name, ":", err.Error())
		} else {
			_ = os.Remove(newPath + ".proof")
		}
	}

	selfApplied, selfPath := applyShellSelfUpdate()
	if !selfApplied {
		if exe, err := os.Executable(); err == nil {
			os.Remove(filepath.Join(filepath.Dir(exe), filepath.Base(exe)+shellOldSuffix))
		}
		return
	}
	if err := relaunchExe(selfPath); err != nil {
		println("shell self-update: рестарт не вдався:", err.Error())
		return
	}
	os.Exit(0)
}

// launcherIncomplete повертає true, якщо на диску бракує одного з обов'язкових компонентів лаунчера.
func launcherIncomplete() bool {
	dir := exeDir()
	for _, name := range []string{updaterLibraryName(), backendLibraryName()} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return true
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "frontend", "index.html")); err != nil {
		return true
	}
	return false
}

// editionChannel — "shaurma" або "base" (яка редакція).
var editionChannel = ""

// updaterFinalize — ручне оновлення (кнопка «Оновити» в налаштуваннях backend'а).
var updaterFinalize = false

// setManualUpdaterFinalize ставить прапорець ручного оновлення і повертає попереднє значення.
func setManualUpdaterFinalize(on bool) bool {
	prev := updaterFinalize
	updaterFinalize = on
	return prev
}

func currentChannel() string {
	if editionChannel != "" {
		return editionChannel
	}
	if exe, err := os.Executable(); err == nil {
		if strings.Contains(strings.ToLower(filepath.Base(exe)), "base") {
			return "base"
		}
	}
	return "shaurma"
}

func moduleConfigJSON() string {
	cfg := map[string]any{
		"installDir":    exeDir(),
		"lang":          "uk",
		"channel":       currentChannel(),
		"finalize":      updaterFinalize,
		"background":    startBackground,
		"runtimeHelper": runtime.GOOS == "windows",
		"shortcut":      shortcutStart(),
	}
	b, _ := json.Marshal(cfg)
	return string(b)
}

// shortcutStart — лаунчер стартує заради запуску збірки з ярлика (--launch <packID>).
func shortcutStart() bool {
	return launchPackID != ""
}

func loadBackendAndShowMain() {
	if backendModule == nil {
		mod, err := loadModule(filepath.Join(exeDir(), backendLibraryName()))
		if err != nil {
			println(backendLibraryName()+" load error:", err.Error())
			showFatalError(backendLibraryName(), err.Error())
			if getWindow(splashWindowID) != nil {
				windowOp(splashWindowID, "destroy")
			}
			return
		}
		backendModule = mod
	}
	bridgeSvc.swap(backendModule)
	if code := backendModule.initModule(moduleConfigJSON(), &bridgeCB); code != 0 {
		println("backend_init error, code:", code)
		showFatalError(backendLibraryName(), fmt.Sprintf("backend_init повернув код помилки %d — дивись логи лаунчера (%s)", code, logsDirHint()))
		if getWindow(splashWindowID) != nil {
			windowOp(splashWindowID, "destroy")
		}
		return
	}
	current = backendModule

	mainAlreadyExisted := getWindow("main") != nil
	shortcutHold := shortcutStart() && !mainAlreadyExisted
	createMainWindow()
	if shortcutHold {
		dispatchLaunchToBackend()
		onMainShown()
	} else if startBackground && !mainAlreadyExisted {
		onMainShown()
	} else if mainAlreadyExisted {
		windowOp("main", "show")
	} else {
		armMainReveal()
	}

	dispatchLaunchToBackend()
	dispatchPackFileOpenToBackend()
	dispatchFriendLinkToBackend()
}

func createMainWindow() {
	opts := winOptions{
		Title:      "Shaurma Launcher",
		Width:      1280,
		Height:     820,
		MinWidth:   winMinWidth,
		MinHeight:  winMinHeight,
		Frameless:  true,
		URL:        "index.html",
		Background: "transparent",
		Hidden:     true,
	}
	savedState, haveSaved := fetchSavedWindowState()
	if haveSaved {
		if w, h := sanitizeWindowSize(savedState.Width, savedState.Height); w > 0 {
			opts.Width, opts.Height = w, h
		}
	}
	b, _ := json.Marshal(opts)
	windowCreate("main", string(b))
	if haveSaved {
		if win := getWindow("main"); win != nil {
			applyWindowState(win, savedState, true)
		}
	}
}

const mainRevealFallback = 6 * time.Second

var mainShownOnce sync.Once

// armMainReveal запускає запасний таймер показу головного вікна.
func armMainReveal() {
	time.AfterFunc(mainRevealFallback, func() {
		application.InvokeAsync(func() { windowOp("main", "show") })
	})
}

// onMainShown — головне вікно показане: знімаємо splash апдейтера (один раз).
func onMainShown() {
	mainShownOnce.Do(func() {
		if getWindow(splashWindowID) != nil {
			windowOp(splashWindowID, "destroy")
		}
	})
}

func showUpdaterSplash() {
	opts := winOptions{
		Title:         "Shaurma Launcher — оновлення",
		Width:         280,
		Height:        340,
		MinWidth:      280,
		MinHeight:     340,
		MaxWidth:      280,
		MaxHeight:     340,
		DisableResize: true,
		Frameless:     true,
		Background:    "solid",
		BackgroundHex: "#0f0f0f",
		URL:           "updater-splash.html",
		Hidden:        startBackground || shortcutStart(),
	}
	b, _ := json.Marshal(opts)
	windowCreate(splashWindowID, string(b))
	if !startBackground && !shortcutStart() {
		windowOp(splashWindowID, "show")
	}
}

func loadUpdaterAndShowSplash() {
	if updaterModule == nil {
		mod, err := loadModule(filepath.Join(exeDir(), updaterLibraryName()))
		if err != nil {
			loadBackendAndShowMain()
			return
		}
		updaterModule = mod
	}
	bridgeSvc.swap(updaterModule)
	_ = updaterModule.initModule(moduleConfigJSON(), &bridgeCB)
	current = updaterModule

	showUpdaterSplash()
}

// bootstrapAndLoadUpdater — перший запуск після чистого встановлення.
func bootstrapAndLoadUpdater() {
	bootstrapLog(exeDir(), "bootstrapAndLoadUpdater: старт (компоненти неповні)")
	showUpdaterSplash()
	if shortcutStart() && !startBackground {
		windowOp(splashWindowID, "show")
	}
	go func() {
		bootstrapLog(exeDir(), "горутина bootstrap: запущена, чекаю 700мс")
		time.Sleep(700 * time.Millisecond)
		bootstrapLog(exeDir(), "горутина bootstrap: викликаю bootstrapUpdater")
		if err := bootstrapUpdater(); err != nil {
			bootstrapLog(exeDir(), "ПОМИЛКА bootstrapUpdater: %v", err)
			println("bootstrap updater.dll:", err.Error())
			safeInvokeAsync(func() {
				bootstrapLog(exeDir(), "InvokeAsync: показую помилку/UI")
				if app := application.Get(); app == nil {
					bootstrapLog(exeDir(), "application.Get() == nil — InvokeAsync не має UI!")
				}
				if _, statErr := os.Stat(filepath.Join(exeDir(), backendLibraryName())); statErr == nil {
					loadBackendAndShowMain()
				} else {
					showFatalError(updaterLibraryName(), err.Error())
				}
				if getWindow(splashWindowID) != nil {
					windowOp(splashWindowID, "destroy")
				}
			})
			return
		}
		safeInvokeAsync(func() {
			if getWindow(splashWindowID) != nil {
				windowOp(splashWindowID, "destroy")
			}
			if err := relaunchSelf(); err != nil {
				println("рестарт після bootstrap не вдався, продовжую в цьому процесі:", err.Error())
				loadUpdaterAndShowSplash()
				return
			}
			if app := application.Get(); app != nil {
				app.Quit()
			} else {
				os.Exit(0)
			}
		})
	}()
}

// relaunchExe запускає новий процес з вказаного шляху (той самий набір аргументів) і повертає nil за успіху.
func relaunchExe(exe string) error {
	args := relaunchArgs(os.Args[1:], windowHiddenMarkerSet(), os.Getpid())
	cmd := exec.Command(exe, args...)
	cmd.Dir = exeDir()
	cmd.Env = withoutEnv(os.Environ(), supEnv)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

// relaunchSelf запускає новий процес цього ж exe (той самий набір аргументів).
func relaunchSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return relaunchExe(exe)
}

var preUpdateManifestHash string

// localManifestHash повертає SHA256 installDir/launcher-version.json.
func localManifestHash() string {
	return manifestHashOf(exeDir())
}

// manifestHashOf — чиста версія localManifestHash для тестів.
func manifestHashOf(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "launcher-version.json"))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// showFatalError — показує просте вікно помилки.
func showFatalError(component, detail string) {
	q := url.Values{}
	q.Set("component", component)
	q.Set("detail", detail)
	q.Set("installer", installerName())
	opts := winOptions{
		Title:         "Shaurma Launcher — помилка",
		Width:         520,
		Height:        300,
		Frameless:     false,
		Background:    "solid",
		BackgroundHex: "#14181d",
		URL:           "fatal-error.html?" + q.Encode(),
	}
	b, _ := json.Marshal(opts)
	windowCreate("fatal-error", string(b))
	windowOp("fatal-error", "show")
	println("fatal:", component, detail)
}

// transitionToBackend — колбек phase_complete: апдейтер завершив роботу, переходимо на backend.dll.
func transitionToBackend() {
	if backendModule != nil && current == backendModule {
		return
	}

	if selfApplied, selfPath := applyShellSelfUpdate(); selfApplied {
		if err := relaunchExe(selfPath); err == nil {
			bridgeSvc.swap(nil)
			if app := application.Get(); app != nil {
				app.Quit()
			} else {
				os.Exit(0)
			}
			return
		}
		println("shell self-update: рестарт після оновлення не вдався, продовжую в цьому процесі")
	}

	if backendModule != nil && localManifestHash() != preUpdateManifestHash {
		if err := relaunchSelf(); err == nil {
			bridgeSvc.swap(nil)
			if app := application.Get(); app != nil {
				app.Quit()
			} else {
				os.Exit(0)
			}
			return
		}
		println("оновлення: рестарт для застосування нової версії не вдався, продовжую в цьому процесі")
	}

	if updaterModule != nil {
		bridgeSvc.swap(nil)
		updaterModule.shutdownModule()
	}
	loadBackendAndShowMain()
}

// transitionToUpdater — колбек run_updater: backend просить оновитись, переходимо на updater.dll.
func transitionToUpdater() {
	if updaterModule != nil && current == updaterModule {
		return
	}
	setManualUpdaterFinalize(true)
	defer setManualUpdaterFinalize(false)
	if backendModule != nil {
		bridgeSvc.swap(nil)
		backendModule.shutdownModule()
	}
	if getWindow("main") != nil {
		wasHidden := windowHiddenMarkerSet()
		windowOp("main", "hide")
		if !wasHidden {
			setWindowHiddenMarker(false)
		}
	}
	preUpdateManifestHash = localManifestHash()
	loadUpdaterAndShowSplash()
}
