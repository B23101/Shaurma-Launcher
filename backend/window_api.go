package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// HideToTray ховає вікно у системний трей.
func (a *App) HideToTray() {
	a.hideToTray("frontend")
}

// hideToTray — єдине місце, що ховає головне вікно в трей.
func (a *App) hideToTray(reason string) {
	logHideToTray(reason)
	bridgeWindowOp("main", "hide")
	a.ensureTray()
	setNotifyMainWindowActive(false)
	trimNowForHiddenWindow()
}

// RestoreWindowAfterGame викликається фронтендом на подію game:exit.
func (a *App) RestoreWindowAfterGame() {
	a.revealMainWindow()
}

// FocusMainWindow виводить головне вікно на передній план.
func (a *App) FocusMainWindow() {
	a.revealMainWindow()
	bridgeWindowOp("main", "focus")
}

var (
	pendingFriendLink   string
	pendingFriendLinkMu sync.Mutex
)

// setPendingFriendLink запам'ятовує посилання-запрошення.
func setPendingFriendLink(u string) {
	pendingFriendLinkMu.Lock()
	pendingFriendLink = u
	pendingFriendLinkMu.Unlock()
}

// TakePendingFriendLink повертає і очищає посилання-запрошення з shaurma://.
func (a *App) TakePendingFriendLink() string {
	pendingFriendLinkMu.Lock()
	defer pendingFriendLinkMu.Unlock()
	u := pendingFriendLink
	pendingFriendLink = ""
	return u
}

// OpenExternal відкриває URL у системному браузері користувача (а не у вбудованому вікні WebView2).
func (a *App) OpenExternal(url string) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return
	}
	bridgeBrowserOpenURL(url)
}

// OpenPackFolder відкриває теку встановленої збірки у системному файловому менеджері.
func (a *App) OpenPackFolder(packID string) error {
	if packID == "" {
		return nil
	}
	packRoot := a.packDir(packID, "")
	dir := filepath.Join(packRoot, ".minecraft")
	if _, err := os.Stat(dir); err != nil {
		dir = packRoot
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("теку збірки ще не створено — спершу завантажте збірку")
	}
	if runtime.GOOS == "windows" {
		return openPathInExplorer(dir)
	}
	return xdgOpen(dir)
}

// openPathInExplorer відкриває теку у системному файловому менеджері (Провідник Windows).
func openPathInExplorer(dir string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("explorer", dir).Start()
	}
	return xdgOpen(dir)
}

// OpenInstancesFolder відкриває теку ЗІ всіма збірками (installations/) у системному файловому менеджері.
func (a *App) OpenInstancesFolder() error {
	dir := a.cfg.InstancesDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return openPathInExplorer(dir)
}

// OpenCacheFolder / OpenLogsFolder відкривають відповідні теки лаунчера у системному файловому менеджері.
func (a *App) OpenCacheFolder() error {
	dir := a.cfg.FolderPaths().Cache
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return openPathInExplorer(dir)
}

func (a *App) OpenLogsFolder() error {
	dir := a.cfg.FolderPaths().Logs
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return openPathInExplorer(dir)
}

// OpenFolder відкриває довільну теку у системному файловому менеджері.
func (a *App) OpenFolder(path string) error {
	if path == "" {
		return errors.New("порожній шлях")
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		dir := filepath.Dir(path)
		return openPathInExplorer(dir)
	}
	return openPathInExplorer(path)
}

func (a *App) BrowseFolder() (string, error) {
	return bridgeDialogOpenFile("Виберіть теку для збірок", true, nil), nil
}
