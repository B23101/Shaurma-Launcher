package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"shaurma-gameprocess"
)

const startupGraceDelay = 700 * time.Millisecond

func installDirName() string {
	installName := "ShaurmLauncher"
	if exe, err := os.Executable(); err == nil {
		if base := filepath.Base(filepath.Dir(exe)); base != "." && base != string(filepath.Separator) && base != "" {
			installName = base
		}
	}
	return installName
}

// webviewUserDataPath — тека профілю WebView2 лаунчера.
func webviewUserDataPath() string {
	return filepath.Join(exeDir(), "webview2", "current")
}

var launchPackID string
var launchAccountID string
var launchAutoJoinServer string
var launchWorld string

var openPackFilePath string

// openFriendLink — посилання-запрошення в друзі.
var openFriendLink string

// openLaunchLink — посилання shaurma://launch/… (збірка, світ чи сервер). Запуск підтверджує гравець.
var openLaunchLink string

const launchLinkScheme = "shaurma://launch/"

func parseLaunchLinkArg(args []string) string {
	for i := 1; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if len(a) > len(launchLinkScheme) && len(a) <= 2048 && strings.EqualFold(a[:len(launchLinkScheme)], launchLinkScheme) {
			return a
		}
	}
	return ""
}

// friendLinkScheme — префікс схеми запрошення в друзі (порівняння без регістру).
const friendLinkScheme = "shaurma://friend/"

// parseFriendLinkArg шукає серед аргументів URL shaurma://friend/… і повертає його нормалізованим до https-форми лаунчера.
func parseFriendLinkArg(args []string) string {
	for i := 1; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if len(a) <= len(friendLinkScheme) || !strings.EqualFold(a[:len(friendLinkScheme)], friendLinkScheme) {
			continue
		}
		rest := strings.TrimRight(a[len(friendLinkScheme):], "/")
		if rest == "" {
			continue
		}
		rest = strings.Replace(rest, "/?", "?", 1)
		return "https://shaurma-launcher.org/friend/" + rest
	}
	return ""
}

// dispatchFriendLinkToBackend передає посилання shaurma:// у backend (події friend:open і launch:link).
func dispatchFriendLinkToBackend() {
	if openLaunchLink != "" {
		b, _ := json.Marshal(map[string]string{"url": openLaunchLink})
		openLaunchLink = ""
		backendDispatch("launch:link", string(b))
	}
	if openFriendLink == "" {
		return
	}
	payload := struct {
		URL string `json:"url"`
	}{URL: openFriendLink}
	openFriendLink = ""
	b, _ := json.Marshal(payload)
	backendDispatch("friend:open", string(b))
}

// revealFromSecondInstance — користувач запустив лаунчер ще раз, поки працює перший екземпляр («у фоні»/в трей).
func revealFromSecondInstance() {
	startBackground = false
	if getWindow("main") == nil && backendModule != nil && current == backendModule && !quitting.Load() {
		createMainWindow()
	}
	if getWindow("main") != nil {
		windowOp("main", "show")
		windowOp("main", "unminimise")
		windowOp("main", "focus")
		forceForeground(getWindow("main"))
		backendDispatch("window:reveal", "")
		return
	}
	for _, id := range []string{"fatal-error", splashWindowID} {
		if win := getWindow(id); win != nil {
			windowOp(id, "show")
			windowOp(id, "unminimise")
			forceForeground(win)
			break
		}
	}
	backendDispatch("window:reveal", "")
}

// startBackground — лаунчер стартував з --background).
var startBackground bool

// hasArg — чи є точний прапорець серед аргументів.
func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// joinLaunchID збирає ID збірки з кількох слів: ярлики старих версій писали його без лапок.
func joinLaunchID(args []string) []string {
	for i, a := range args {
		if a != "--launch" {
			continue
		}
		end := i + 1
		for end < len(args) && !strings.HasPrefix(args[end], "--") {
			end++
		}
		if end > i+2 {
			out := append([]string{}, args[:i+1]...)
			return append(append(out, strings.Join(args[i+1:end], " ")), args[end:]...)
		}
		break
	}
	return args
}

// parseLaunchArg витягує значення --launch / --account / --server з os.Args.
func parseLaunchArg(args []string) string {
	args = joinLaunchID(args)
	for i := 0; i < len(args)-1; i++ {
		switch args[i] {
		case "--launch":
			if args[i+1] != "" {
				launchPackID = args[i+1]
			}
		case "--account":
			if args[i+1] != "" {
				launchAccountID = args[i+1]
			}
		case "--server":
			if args[i+1] != "" {
				launchAutoJoinServer = args[i+1]
			}
		case "--world":
			launchWorld = args[i+1]
		}
	}
	return launchPackID
}

// packFileExts — розширення файлів збірок, які лаунчер розпізнає при запуску з файлу (Windows-асоціація).
var packFileExts = []string{".shaurmpack", ".shaurmbundle", ".mrpack"}

// isPackFileArg повертає true, якщо args[i].
func isPackFileArg(arg string) bool {
	if arg == "" || strings.HasPrefix(arg, "-") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(arg))
	for _, e := range packFileExts {
		if ext == e {
			if _, err := os.Stat(arg); err == nil {
				return true
			}
			return false
		}
	}
	return false
}

// parsePackFilePathArg витягує з os.Args (або з args другого інстансу) шлях до відкритого файлу збірки.
func parsePackFilePathArg(args []string) string {
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--launch", "--account", "--server", "--world", "--open", waitPIDFlag:
			i++
		default:
			if !isPackFileArg(args[i]) {
				continue
			}
			if abs, err := filepath.Abs(args[i]); err == nil {
				return abs
			}
			return args[i]
		}
	}
	return ""
}

// dispatchPackFileOpenToBackend передає шлях відкритого файлу збірки у backend (подія packfile:open).
func dispatchPackFileOpenToBackend() {
	if openPackFilePath == "" {
		return
	}
	payload := struct {
		Path string `json:"path"`
	}{
		Path: openPackFilePath,
	}
	openPackFilePath = ""
	b, _ := json.Marshal(payload)
	backendDispatch("packfile:open", string(b))
}

// dispatchLaunchToBackend передає дані запуску з ярлика (packID + опції) у backend (подія shortcut:launch).
func dispatchLaunchToBackend() {
	if launchPackID == "" {
		return
	}
	if backendModule == nil || current != backendModule {
		return
	}
	payload := struct {
		PackID         string `json:"packId"`
		AccountID      string `json:"accountId,omitempty"`
		AutoJoinServer string `json:"autoJoinServer,omitempty"`
		World          string `json:"world,omitempty"`
	}{
		PackID: launchPackID, AccountID: launchAccountID, AutoJoinServer: launchAutoJoinServer, World: launchWorld,
	}
	launchPackID = ""
	launchAccountID = ""
	launchAutoJoinServer = ""
	launchWorld = ""
	b, _ := json.Marshal(payload)
	backendDispatch("shortcut:launch", string(b))
}

// main запускає службові режими або відкриває лаунчер.
func main() {
	gameprocess.HandleHelper()
	handleP2PFirewallCommand()
	handleSandboxSetupCommand()
	handleAIStartCommand()
	initCrashLog()

	if safeModeRequested() {
		bootstrapLog(exeDir(), "shell: БЕЗПЕЧНИЙ РЕЖИМ (SHAURMA_SAFE_MODE=1) — без GPU, "+
			"без автоперевірки буфера обміну, без Discord RPC і прогресу в таскбарі")
	}

	waitForPreviousInstance()

	allowAnyForeground()

	superviseIfParent()

	applyLinuxWebViewCompatEnv()

	defer func() {
		if r := recover(); r != nil {
			stack := fmt.Sprintf("%v", r)
			logShellPanic("main", r, debug.Stack())
			showStartupCrashDialog(stack)
			os.Exit(1)
		}
	}()

	defer recoverGPUStartupRecover()

	recoverGPUStartup()

	launchPackID = parseLaunchArg(os.Args)
	openPackFilePath = parsePackFilePathArg(os.Args)
	openFriendLink = parseFriendLinkArg(os.Args)
	openLaunchLink = parseLaunchLinkArg(os.Args)
	go ensureURLProtocol()
	startBackground = hasArg(os.Args[1:], "--background") && launchPackID == ""
	setWindowHiddenMarker(startBackground)

	applyPendingUpdates()

	migrateLegacyLocalAppDataProfile()

	syncWebViewProfile()

	installNativeCrashReporter()

	initCallbacks()
	bridgeSvc = newBridgeService()

	app := application.New(application.Options{
		Name:        appOptionsName(),
		Description: launcherDisplayName(),
		Linux: application.LinuxOptions{
			ProgramName: exeBaseName(),
		},
		Services: []application.Service{
			application.NewService(&flatpakIDService{}),
			application.NewService(bridgeSvc),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.shaurma.launcher.single-instance." + installDirName(),
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if queueRelaunchDuringQuit(data.Args) {
					return
				}
				pid := parseLaunchArg(data.Args)
				pfp := parsePackFilePathArg(data.Args)
				if pid != "" {
					launchPackID = pid
				}
				if pfp != "" {
					openPackFilePath = pfp
				}
				if fl := parseFriendLinkArg(data.Args); fl != "" {
					openFriendLink = fl
				}
				if ll := parseLaunchLinkArg(data.Args); ll != "" {
					openLaunchLink = ll
				}
				hasLink := openFriendLink != "" || openLaunchLink != ""
				if pid == "" && pfp == "" && !hasLink && !hasArg(data.Args, "--autostart") {
					application.InvokeAsync(revealFromSecondInstance)
				}
				if pid != "" && pfp == "" && !hasLink {
					application.InvokeAsync(dispatchLaunchToBackend)
					return
				}
				if pid != "" || pfp != "" || hasLink {
					application.InvokeAsync(func() {
						windowOp("main", "show")
						windowOp("main", "focus")
						forceForeground(getWindow("main"))
						dispatchLaunchToBackend()
						dispatchPackFileOpenToBackend()
						dispatchFriendLinkToBackend()
					})
				}
			},
		},
		Assets: application.AssetOptions{
			Handler: assetHandler(),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
					next.ServeHTTP(w, r)
				})
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath:   webviewUserDataPath(),
			AdditionalBrowserArgs: launcherBrowserArgs(),
		},
		OnShutdown: shutdownShell,
	})

	applyAppIcon(app)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				logShellPanic("startup goroutine", r, debug.Stack())
			}
		}()
		time.Sleep(startupGraceDelay)
		markMainThreadReady()
		application.InvokeAsync(func() {
			seedFromFlatpakIfNeeded()
			if !launcherIncomplete() {
				loadUpdaterAndShowSplash()
			} else {
				bootstrapAndLoadUpdater()
			}
		})
	}()

	if err := app.Run(); err != nil {
		println("Error:", err.Error())
	}

	removeGPUCrashMarker()
	finishExit()
}
