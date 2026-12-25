package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/shortcuts"
)

// Запуск збірки одразу у світ: кнопка «Грати» біля світу, ярлик і посилання shaurma://launch/<збірка>?world=<тека>.

const launchLinkPrefix = "shaurma://launch/"

// worldShortcutSep відділяє світ у ключі реєстру ярликів: у збірки може бути свій ярлик і по одному на світ.
const worldShortcutSep = "@world:"

var mcRelease = regexp.MustCompile(`^(\d+)\.(\d+)`)

// supportsWorldJoin — чи вміє версія гри відкривати світ під час запуску (--quickPlaySingleplayer, з 1.20).
// Снапшоти й невідомі формати не блокуємо.
func supportsWorldJoin(mc string) bool {
	m := mcRelease.FindStringSubmatch(strings.TrimSpace(mc))
	if m == nil {
		return true
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major > 1 || minor >= 20
}

func validWorldName(w string) bool {
	return w != "" && w != "." && w != ".." && len(w) <= 255 && utf8.ValidString(w) && !strings.ContainsAny(w, "/\\\x00\r\n\"")
}

func encodeWorldArg(w string) string { return base64.RawURLEncoding.EncodeToString([]byte(w)) }

func decodeWorldArg(s string) string {
	b, err := base64.RawURLEncoding.DecodeString(strings.Trim(s, `"`))
	if err != nil || !validWorldName(string(b)) {
		return ""
	}
	return string(b)
}

func shortcutKey(packID, world string) string {
	if world == "" {
		return packID
	}
	return packID + worldShortcutSep + encodeWorldArg(world)
}

func splitShortcutKey(key string) (packID, world string) {
	if i := strings.Index(key, worldShortcutSep); i >= 0 {
		return key[:i], decodeWorldArg(key[i+len(worldShortcutSep):])
	}
	return key, ""
}

func (a *App) checkWorldLaunch(packID, world string) error {
	info, ok := a.findPack(packID)
	if !ok {
		return fmt.Errorf("збірку не знайдено: %s", packID)
	}
	if !validWorldName(world) || !dirExists(filepath.Join(a.gameDir(packID), "saves", world)) {
		return fmt.Errorf("світу «%s» у збірці «%s» немає", world, info.Name)
	}
	if !supportsWorldJoin(info.MCVersion) {
		return fmt.Errorf("Minecraft %s не вміє відкривати світ під час запуску, потрібна 1.20 або новіша", info.MCVersion)
	}
	return nil
}

var launchWorlds = struct {
	sync.Mutex
	m map[string]string
}{m: map[string]string{}}

func launchWorldOverride(packID string) string {
	launchWorlds.Lock()
	defer launchWorlds.Unlock()
	return launchWorlds.m[packID]
}

// LaunchInstanceInWorld запускає збірку й одразу відкриває світ. accountID може бути порожнім.
func (a *App) LaunchInstanceInWorld(packID, world, accountID string) error {
	if err := a.checkWorldLaunch(packID, world); err != nil {
		a.emitLaunchError(packID, err)
		return err
	}
	launchWorlds.Lock()
	launchWorlds.m[packID] = world
	launchWorlds.Unlock()
	defer func() {
		launchWorlds.Lock()
		delete(launchWorlds.m, packID)
		launchWorlds.Unlock()
	}()
	return a.LaunchInstanceShortcut(packID, accountID, "")
}

// GetWorldLaunchLink — посилання, яке відкриває цей світ на цьому ПК.
func (a *App) GetWorldLaunchLink(packID, world string) (string, error) {
	if err := a.checkWorldLaunch(packID, world); err != nil {
		return "", err
	}
	return launchLinkPrefix + url.PathEscape(packID) + "?world=" + url.QueryEscape(world), nil
}

// CreateWorldShortcut створює або змінює ярлик, який запускає збірку одразу у світ, з іконкою світу.
func (a *App) CreateWorldShortcut(packID, world string, opts ShortcutOptions) (DesktopShortcut, error) {
	if err := a.checkWorldLaunch(packID, world); err != nil {
		return DesktopShortcut{}, err
	}
	opts.Name, opts.AutoJoinServer = firstNonEmpty(strings.TrimSpace(opts.Name), world), ""
	return a.CreateShortcut(shortcutKey(packID, world), opts)
}

// GetWorldShortcut — ярлик світу; Exists=false, якщо його немає.
func (a *App) GetWorldShortcut(packID, world string) DesktopShortcut {
	return a.GetDesktopShortcut(shortcutKey(packID, world))
}

// RemoveWorldShortcut прибирає ярлик світу.
func (a *App) RemoveWorldShortcut(packID, world string) error {
	return a.RemoveDesktopShortcut(shortcutKey(packID, world))
}

// freeShortcutPath — шлях для ярлика key, не зайнятий чужим файлом: світи часто мають однакові назви.
func (a *App) freeShortcutPath(reg shortcutRegistry, key, path string) string {
	own := ""
	if v, ok := reg[key]; ok {
		own = filepath.Clean(a.resolveShortcutPath(v))
	}
	base := strings.TrimSuffix(path, shortcutFileExt)
	for n := 2; ; n++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || filepath.Clean(path) == own {
			return path
		}
		path = fmt.Sprintf("%s (%d)%s", base, n, shortcutFileExt)
	}
}

// worldShortcutIcon готує іконку світу; без icon.png береться іконка збірки.
func (a *App) worldShortcutIcon(key string) string {
	packID, world := splitShortcutKey(key)
	img, err := os.ReadFile(filepath.Join(a.gameDir(packID), "saves", world, "icon.png"))
	if err != nil || world == "" {
		return a.ensureShortcutIcon(packID)
	}
	if shortcutIconExt == ".ico" {
		if img, err = shortcuts.PNGToICO(img); err != nil {
			return a.ensureShortcutIcon(packID)
		}
	}
	path := a.shortcutIconPath(key)
	if os.MkdirAll(a.shortcutIconsDir(), 0o755) != nil || atomicfile.WriteFile(path, img, 0o644) != nil {
		return a.ensureShortcutIcon(packID)
	}
	return path
}

// LaunchLink — розібране посилання shaurma://launch/…, яке гравець ще має підтвердити.
type LaunchLink struct {
	PackID   string `json:"packId"`
	PackName string `json:"packName"`
	World    string `json:"world,omitempty"`
	Server   string `json:"server,omitempty"`
	Error    string `json:"error,omitempty"`
}

var serverAddrRe = regexp.MustCompile(`^[\p{L}\p{N}.\-_\[\]:]{1,255}$`)

// parseLaunchLink розбирає посилання. Воно могло прийти з будь-якого сайту, тому приймаються лише відомі поля.
func parseLaunchLink(raw string) (LaunchLink, error) {
	bad := errors.New("посилання на запуск пошкоджене")
	if len(raw) > 2048 || len(raw) < len(launchLinkPrefix) || !strings.EqualFold(raw[:len(launchLinkPrefix)], launchLinkPrefix) {
		return LaunchLink{}, bad
	}
	rest, query, _ := strings.Cut(raw[len(launchLinkPrefix):], "?")
	id, err := url.PathUnescape(strings.Trim(rest, "/"))
	if err != nil || id == "" || strings.ContainsAny(id, `/\ "`) || strings.HasPrefix(id, "-") {
		return LaunchLink{}, bad
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return LaunchLink{}, bad
	}
	l := LaunchLink{PackID: id, World: q.Get("world"), Server: strings.TrimSpace(q.Get("server"))}
	if l.World != "" && l.Server != "" || l.World != "" && !validWorldName(l.World) || l.Server != "" && (!serverAddrRe.MatchString(l.Server) || l.Server[0] == '-') {
		return LaunchLink{}, bad
	}
	return l, nil
}

var (
	pendingLaunchLink   string
	pendingLaunchLinkMu sync.Mutex
)

func setPendingLaunchLink(u string) {
	pendingLaunchLinkMu.Lock()
	pendingLaunchLink = u
	pendingLaunchLinkMu.Unlock()
}

// TakeLaunchLink повертає й очищає посилання на запуск, з яким відкрили лаунчер (nil — не було).
func (a *App) TakeLaunchLink() *LaunchLink {
	pendingLaunchLinkMu.Lock()
	raw := pendingLaunchLink
	pendingLaunchLink = ""
	pendingLaunchLinkMu.Unlock()
	if raw == "" {
		return nil
	}
	l, err := parseLaunchLink(raw)
	if err == nil {
		if info, ok := a.findPack(l.PackID); !ok {
			err = fmt.Errorf("збірки «%s» на цьому ПК немає", l.PackID)
		} else {
			l.PackName = info.Name
			if l.World != "" {
				err = a.checkWorldLaunch(l.PackID, l.World)
			}
		}
	}
	if err != nil {
		l.Error = err.Error()
	}
	return &l
}
