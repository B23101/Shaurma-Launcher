package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

var (
	winMu  sync.Mutex
	winMap = map[string]*application.WebviewWindow{}

	mainWinActive = true

	mainStateMu      sync.Mutex
	mainStateApplied = false
	mainRestoring    = false

	forceClose = map[string]bool{}
)

func getWindow(id string) *application.WebviewWindow {
	winMu.Lock()
	defer winMu.Unlock()
	return winMap[id]
}

// winOptions — дзеркало options_json з bridge.h (window_create).
type winOptions struct {
	Title                       string `json:"title"`
	Width                       int    `json:"width"`
	Height                      int    `json:"height"`
	MinWidth                    int    `json:"minWidth"`
	MinHeight                   int    `json:"minHeight"`
	MaxWidth                    int    `json:"maxWidth"`
	MaxHeight                   int    `json:"maxHeight"`
	DisableResize               bool   `json:"disableResize"`
	Frameless                   bool   `json:"frameless"`
	URL                         string `json:"url"`
	Background                  string `json:"background,omitempty"`
	BackgroundHex               string `json:"backgroundHex,omitempty"`
	AlwaysOnTop                 bool   `json:"alwaysOnTop,omitempty"`
	HiddenOnTaskbar             bool   `json:"hiddenOnTaskbar,omitempty"`
	DisableFramelessDecorations bool   `json:"disableFramelessDecorations,omitempty"`
	Position                    string `json:"position,omitempty"`
	X                           int    `json:"x,omitempty"`
	Y                           int    `json:"y,omitempty"`
	MarginX                     int    `json:"marginX,omitempty"`
	MarginY                     int    `json:"marginY,omitempty"`
	Hidden                      bool   `json:"hidden,omitempty"`
}

// windowCreate створює вікно з ID (no-op, якщо вже існує).
func windowCreate(id, optsJSON string) {
	if id == "" {
		return
	}
	if getWindow(id) != nil {
		return
	}
	var o winOptions
	_ = json.Unmarshal([]byte(optsJSON), &o)
	if o.Width <= 0 {
		o.Width = 800
	}
	if o.Height <= 0 {
		o.Height = 600
	}
	url := o.URL
	if url == "" {
		url = "index.html"
	}

	app := application.Get()
	if app == nil {
		return
	}
	o.Background, o.BackgroundHex = resolveWindowBackground(o.Frameless, o.Background, o.BackgroundHex)
	prepareRoundedCorners()
	bgType := application.BackgroundTypeTransparent
	if o.Background == "solid" {
		bgType = application.BackgroundTypeSolid
	}
	var (
		posX, posY     = o.X, o.Y
		haveExplicitXY = false
	)
	if o.Position == "bottom-right" {
		if x, y, ok := computeBottomRightXY(o.Width, o.Height, o.MarginX, o.MarginY); ok {
			posX, posY, haveExplicitXY = x, y, true
		}
	}
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           o.Title,
		Width:           o.Width,
		Height:          o.Height,
		MinWidth:        o.MinWidth,
		MinHeight:       o.MinHeight,
		MaxWidth:        o.MaxWidth,
		MaxHeight:       o.MaxHeight,
		DisableResize:   o.DisableResize,
		Frameless:       o.Frameless,
		URL:             url,
		BackgroundType:  bgType,
		Hidden:          o.Hidden,
		AlwaysOnTop:     o.AlwaysOnTop,
		EnableFileDrop:  id == "main",
		InitialPosition: explicitPosition(haveExplicitXY),
		X:               posX,
		Y:               posY,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar:                   o.HiddenOnTaskbar,
			DisableFramelessWindowDecorations: o.DisableFramelessDecorations || o.Frameless && o.Background != "solid" && pageRoundsCorners(),
		},
		Linux: application.LinuxWindow{
			WebviewGpuPolicy: launcherWebviewGpuPolicy(),
		},
	})
	win.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		if winterIconOn {
			setLauncherWindowIconPNG(win, winterAppIconPNG)
		} else {
			setLauncherWindowIcon(win)
		}
		routeNewWindowsToBrowser(win)
	})
	if o.Background == "solid" && o.BackgroundHex != "" {
		if c, err := parseHexColor(o.BackgroundHex); err == nil {
			win.SetBackgroundColour(c)
		}
	}

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		winMu.Lock()
		fc := forceClose[id]
		delete(forceClose, id)
		winMu.Unlock()
		if fc {
			winMu.Lock()
			delete(winMap, id)
			winMu.Unlock()
			return
		}
		action := backendDispatch("window:closing:"+id, "")
		if shouldHideOnClose(action) {
			e.Cancel()
			win.Hide()
			if id == "main" {
				setWindowHiddenMarker(true)
			}
			return
		}
		winMu.Lock()
		delete(winMap, id)
		winMu.Unlock()
	})

	if id == "main" {
		win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
			target := e.Context().DropTargetDetails()
			if target == nil {
				return
			}
			app.Event.Emit("files:dropped", map[string]any{
				"target": target.Attributes["data-file-drop-target"],
				"paths":  e.Context().DroppedFiles(),
			})
		})
		win.RegisterHook(events.Common.WindowDidResize, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowDidMove, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowMaximise, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowUnMaximise, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowFullscreen, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowUnFullscreen, func(*application.WindowEvent) { sendWindowState(win) })
		win.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
			restoreWindowState(win)
			backendDispatch("window:active", fmt.Sprintf(`{"active":%v}`, mainWinActive))
		})
		win.RegisterHook(events.Common.WindowFocus, func(*application.WindowEvent) {
			mainWinActive = true
			setWebviewMemoryLevel(win, false)
			backendDispatch("window:active", `{"active":true}`)
		})
		win.RegisterHook(events.Common.WindowLostFocus, func(*application.WindowEvent) {
			mainWinActive = false
			backendDispatch("window:active", `{"active":false}`)
		})
	} else {
		win.RegisterHook(events.Common.WindowFocus, func(*application.WindowEvent) {
			app.Event.Emit("window:active:"+id, json.RawMessage(`{"active":true}`))
		})
		win.RegisterHook(events.Common.WindowLostFocus, func(*application.WindowEvent) {
			app.Event.Emit("window:active:"+id, json.RawMessage(`{"active":false}`))
		})
	}

	winMu.Lock()
	winMap[id] = win
	winMu.Unlock()
}

// windowOp виконує generic-операцію над вікном ("show"|"hide"|"close"|...).
func windowOp(id, op string) {
	win := getWindow(id)
	if win == nil {
		return
	}
	if strings.HasPrefix(op, "anchor-bottom-right") {
		anchorWindowBottomRight(win, strings.TrimPrefix(op, "anchor-bottom-right:"))
		return
	}
	switch op {
	case "show":
		win.Show()
		if id == "main" {
			setWindowHiddenMarker(false)
			onMainShown()
		}
	case "show-inactive":
		showWindowInactive(win)
	case "hide":
		win.Hide()
		if id == "main" {
			setWindowHiddenMarker(true)
		}
	case "minimise":
		win.Minimise()
	case "unminimise":
		win.UnMinimise()
	case "maximise":
		win.Maximise()
	case "unmaximise":
		win.UnMaximise()
	case "focus":
		win.Focus()
	case "memory-low", "memory-normal":
		if id == "main" {
			setWebviewMemoryLevel(win, op == "memory-low")
		}
	case "icon:winter", "icon:default":
		setWinterIcon(win, op == "icon:winter")
	case "close":
		win.Close()
	case "destroy":
		winMu.Lock()
		forceClose[id] = true
		delete(winMap, id)
		winMu.Unlock()
		win.Close()
	}
}

func shouldHideOnClose(reply string) bool {
	if reply == "hide" {
		return true
	}
	var result struct {
		Action string `json:"action"`
	}
	return json.Unmarshal([]byte(reply), &result) == nil && result.Action == "hide"
}

func windowSetSize(id string, w, h int) {
	if win := getWindow(id); win != nil {
		win.SetSize(w, h)
	}
}

func windowSetMinSize(id string, w, h int) {
	if win := getWindow(id); win != nil {
		win.SetMinSize(w, h)
	}
}

// parseHexColor розбирає "#rrggbb" (необов'язковий #) у application.RGBA з повною непрозорістю.
func parseHexColor(s string) (application.RGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return application.RGBA{}, fmt.Errorf("invalid hex color: %s", s)
	}
	var out [3]uint8
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseUint(s[i*2:i*2+2], 16, 8)
		if err != nil {
			return application.RGBA{}, err
		}
		out[i] = uint8(v)
	}
	return application.NewRGBA(out[0], out[1], out[2], 255), nil
}

// sendWindowState — зміна стану головного вікна -> backend (windowstate.go).
func sendWindowState(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	mainStateMu.Lock()
	restoring := mainRestoring
	mainStateMu.Unlock()
	if restoring {
		return
	}
	// Згорнуте вікно Windows звітує крихітним розміром: його не зберігаємо, інакше наступний запуск скидає розмір.
	if win.IsMinimised() {
		return
	}

	w, h := win.Size()
	x, y := win.Position()
	hasPos := windowPositioningSupported() && isSanePosition(x, y)
	st, _ := json.Marshal(map[string]any{
		"width":      w,
		"height":     h,
		"x":          x,
		"y":          y,
		"hasPos":     hasPos,
		"maximised":  win.IsMaximised(),
		"fullscreen": win.IsFullscreen(),
	})
	backendDispatch("window:state", string(st))
}

// isSanePosition відсіює координати, які точно не є реальним місцем вікна.
func isSanePosition(x, y int) bool {
	if x == 0 && y == 0 {
		return false
	}
	return x > -32000 && y > -32000 && x < 32000 && y < 32000
}

// savedWindowState — стан головного вікна, збережений backend'ом (window-state.json).
type savedWindowState struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	X          int  `json:"x"`
	Y          int  `json:"y"`
	HasPos     bool `json:"hasPos"`
	Maximised  bool `json:"maximised"`
	Fullscreen bool `json:"fullscreen"`
}

// fetchSavedWindowState просить backend віддати збережений стан вікна.
func fetchSavedWindowState() (savedWindowState, bool) {
	var st savedWindowState
	stJSON := backendDispatch("window:ready:main", "")
	if stJSON == "" {
		return st, false
	}
	if err := json.Unmarshal([]byte(stJSON), &st); err != nil {
		return st, false
	}
	return st, true
}

// restoreWindowState — головне вікно готове (WindowRuntimeReady).
func restoreWindowState(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	mainStateMu.Lock()
	already := mainStateApplied
	mainStateMu.Unlock()

	st, ok := fetchSavedWindowState()
	if !ok {
		return
	}
	applyWindowState(win, st, !already)
}

// applyWindowState застосовує стан до вікна.
func applyWindowState(win *application.WebviewWindow, st savedWindowState, withGeometry bool) {
	if win == nil {
		return
	}
	mainStateMu.Lock()
	mainRestoring = true
	mainStateApplied = true
	mainStateMu.Unlock()
	defer func() {
		mainStateMu.Lock()
		mainRestoring = false
		mainStateMu.Unlock()
	}()

	if withGeometry {
		if w, h := sanitizeWindowSize(st.Width, st.Height); w > 0 {
			win.SetSize(w, h)
		}
		if st.HasPos && windowPositioningSupported() && isSanePosition(st.X, st.Y) {
			win.SetPosition(st.X, st.Y)
		}
	}
	if st.Maximised {
		win.Maximise()
	}
	if st.Fullscreen {
		win.Fullscreen()
	}
}

// sanitizeWindowSize перевіряє збережений розмір на осмисленість.
func sanitizeWindowSize(w, h int) (int, int) {
	if w < winMinWidth || h < winMinHeight {
		return 0, 0
	}
	if w > 16000 || h > 16000 {
		return 0, 0
	}
	return w, h
}

// winMinWidth/winMinHeight мають збігатися з MinWidth/MinHeight головного вікна.
const (
	winMinWidth  = 960
	winMinHeight = 640
)

// defaultAnchorMargin — відступ від країв робочої області, якщо backend не вказав власний MarginX/MarginY.
const defaultAnchorMargin = 18

// wsExNoActivate — розширений стиль Windows: вікно НЕ активізується при показі/кліку.
const wsExNoActivate = 0x08000000

// explicitPosition переводить «є власні координати» в стартовий режим позиціонування Wails.
func explicitPosition(has bool) application.WindowStartPosition {
	if has {
		return application.WindowXY
	}
	return application.WindowCentered
}

// computeBottomRightXY рахує координати правого нижнього кута вікна в робочій області основного монітора.
func computeBottomRightXY(w, h, marginX, marginY int) (int, int, bool) {
	sc := primaryScreen()
	if sc == nil {
		return 0, 0, false
	}
	if marginX <= 0 {
		marginX = defaultAnchorMargin
	}
	if marginY <= 0 {
		marginY = defaultAnchorMargin
	}
	wa := sc.WorkArea
	return wa.X + wa.Width - w - marginX, wa.Y + wa.Height - h - marginY, true
}

// primaryScreen — робоча область основного монітора або nil.
func primaryScreen() *application.Screen {
	app := application.Get()
	if app == nil || app.Screen == nil {
		return nil
	}
	return app.Screen.GetPrimary()
}

// anchorWindowBottomRight переставляє вікно у правий нижній кут робочої області основного монітора.
func anchorWindowBottomRight(win *application.WebviewWindow, args string) {
	if win == nil {
		return
	}
	marginX, marginY := 0, 0
	if parts := strings.Split(strings.TrimPrefix(args, ":"), ":"); len(parts) >= 2 {
		marginX, _ = strconv.Atoi(parts[0])
		marginY, _ = strconv.Atoi(parts[1])
	}
	w, h := win.Size()
	x, y, ok := computeBottomRightXY(w, h, marginX, marginY)
	if !ok {
		return
	}
	win.SetPosition(x, y)
}
