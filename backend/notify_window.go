package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	notifyWindowID = "notify-toast"
	notifyMaxStack = 3
	notifyWidth    = 360
	notifyInitialH = 96
	notifyMarginX  = 18
	notifyMarginY  = 18
)

// NotifyPayload — одна картка сповіщення.
type NotifyPayload struct {
	GroupIcon  string `json:"groupIcon,omitempty"`
	GroupColor string `json:"groupColor,omitempty"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	AccountID  string `json:"accountId"`
	TS         int64  `json:"ts"`
	DurationMs int    `json:"durationMs,omitempty"`

	Event    string   `json:"event,omitempty"`
	Sub      string   `json:"sub,omitempty"`
	Chips    []string `json:"chips,omitempty"`
	Icon     string   `json:"icon,omitempty"`
	IconName string   `json:"iconName,omitempty"`
	Color    string   `json:"color,omitempty"`
	PackID   string   `json:"packId,omitempty"`
	Ref      string   `json:"ref,omitempty"`
	// MessageID — повідомлення, на яке картка дає відповісти чи відреагувати.
	MessageID int64 `json:"messageId,omitempty"`
}

// notifyDurationBounds — межі часу показу картки (мс).
const (
	notifyDurationMinMs = 3000
	notifyDurationMaxMs = 60000
	notifyDurationDefMs = 7000
)

var (
	notifyWinMu   sync.Mutex
	notifyPending []NotifyPayload
	notifyCreated bool

	notifyMainActive atomic.Bool
)

func init() {
	notifyMainActive.Store(true)
}

// notificationsAllowed — чи взагалі показувати тости зараз.
func (a *App) notificationsAllowed() bool {
	s := a.cfg.GetSettings()
	return s.NotifyEnabled && !s.NotifyDnd
}

// notifyDurationMs — час показу однієї картки в мілісекундах.
func (a *App) notifyDurationMs() int {
	sec := a.cfg.GetSettings().NotifyDurationSec
	if sec <= 0 {
		sec = notifyDurationDefMs / 1000
	}
	ms := sec * 1000
	if ms < notifyDurationMinMs {
		ms = notifyDurationMinMs
	}
	if ms > notifyDurationMaxMs {
		ms = notifyDurationMaxMs
	}
	return ms
}

// notifyWindowURL — URL сторінки віджета (аналог consoleWindowURL).
func notifyWindowURL() string {
	if dev := os.Getenv("FRONTEND_DEVSERVER_URL"); dev != "" {
		return strings.TrimSuffix(dev, "/") + "/notify.html"
	}
	return "/notify.html"
}

// setNotifyMainWindowActive викликається з onWindowActive (windowstate.go).
func setNotifyMainWindowActive(active bool) {
	notifyMainActive.Store(active)
}

// notifyHideIfDisabled — викликається після збереження налаштувань.
func (a *App) notifyHideIfDisabled() {
	if !a.notificationsAllowed() {
		a.hideNotifyPopup()
	}
}

// pushNotify додає сповіщення в чергу, створює вікно (одного разу) і шле подію "notify:push" усім вікнам.
func (a *App) pushNotify(p NotifyPayload) {
	if p.Kind == "" {
		p.Kind = "chat"
	}
	if p.AccountID == "" && p.Title == "" {
		return
	}
	if p.TS == 0 {
		p.TS = time.Now().UnixMilli()
	}
	p.DurationMs = a.notifyDurationMs()
	if p.ID == "" {
		p.ID = fmt.Sprintf("%s-%s-%d", p.Kind, p.AccountID, p.TS)
	}
	p.Body = truncateNotifyRunes(p.Body, 140)
	p.Title = truncateNotifyRunes(p.Title, 32)
	sanitizeNotifyRich(&p)

	notifyWinMu.Lock()
	for _, q := range notifyPending {
		if q.ID == p.ID {
			notifyWinMu.Unlock()
			return
		}
	}
	notifyPending = append(notifyPending, p)
	if len(notifyPending) > notifyMaxStack {
		notifyPending = notifyPending[len(notifyPending)-notifyMaxStack:]
	}
	created := notifyCreated
	notifyWinMu.Unlock()

	if !created {
		a.ensureNotifyWindow()
	}
	a.emit("notify:push", p)
}

// ensureNotifyWindow створює вікно віджета одного разу (no-op, якщо вже існує).
func (a *App) ensureNotifyWindow() {
	notifyWinMu.Lock()
	if notifyCreated {
		notifyWinMu.Unlock()
		return
	}
	notifyCreated = true
	notifyWinMu.Unlock()

	opts := windowOptions{
		Title:                       "Shaurma Launcher",
		Width:                       notifyWidth,
		Height:                      notifyInitialH,
		Frameless:                   true,
		URL:                         notifyWindowURL(),
		Hidden:                      true,
		HiddenOnTaskbar:             true,
		DisableFramelessDecorations: true,
		AlwaysOnTop:                 true,
		Position:                    "bottom-right",
		MarginX:                     notifyMarginX,
		MarginY:                     notifyMarginY,
	}
	if b, err := json.Marshal(opts); err == nil {
		bridgeWindowCreate(notifyWindowID, string(b))
	}
}

// SetNotifyPopupSize викликається вікном сповіщень після кожної зміни стосу карток.
func (a *App) SetNotifyPopupSize(w, h int) {
	if w <= 0 {
		w = notifyWidth
	}
	if h > 1200 {
		h = 1200
	}
	if h <= 0 {
		bridgeWindowOp(notifyWindowID, "hide")
		return
	}
	bridgeWindowSetSize(notifyWindowID, w, h)
	bridgeWindowOp(notifyWindowID, "anchor-bottom-right")
	bridgeWindowOp(notifyWindowID, "show-inactive")
}

// FocusNotifyPopup дає вікну сповіщень клавіатуру: саме воно фокус не забирає, а для відповіді треба друкувати.
func (a *App) FocusNotifyPopup() {
	bridgeWindowOp(notifyWindowID, "focus")
}

// TakeNotifyPopup віддає накопичені сповіщення вікну при його монтуванні і чистить чергу.
func (a *App) TakeNotifyPopup() []NotifyPayload {
	notifyWinMu.Lock()
	out := notifyPending
	notifyPending = nil
	notifyWinMu.Unlock()
	if len(out) == 0 {
		return []NotifyPayload{}
	}
	return out
}

// hideNotifyPopup — сховати вікно (викликається після дії користувача).
func (a *App) hideNotifyPopup() {
	bridgeWindowOp(notifyWindowID, "hide")
}

// OpenChatFromNotification — клік по картці сповіщення.
func (a *App) OpenChatFromNotification(peerAccountID string) error {
	a.revealMainWindow()
	bridgeWindowOp("main", "focus")
	setNotifyMainWindowActive(true)
	a.emit("social:open-chat", peerAccountID)
	a.hideNotifyPopup()
	return nil
}

// closeNotifyWindow — програмне знищення вікна.
func (a *App) closeNotifyWindow() {
	notifyWinMu.Lock()
	notifyCreated = false
	notifyPending = nil
	notifyWinMu.Unlock()
	bridgeWindowOp(notifyWindowID, "destroy")
}

// truncateNotifyRunes обрізає рядок до n рун і додає «…», якщо зрізався.
func truncateNotifyRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
