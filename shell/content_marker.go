package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// contentMarkerFileName — ім'я файлу-маркера (лежить у webview2\ поруч з current).
const contentMarkerFileName = ".content-marker"

// webviewContentSources — контент-файли, зміна яких інвалідує WebView2-кеш.
func webviewContentSources() []string {
	dir := exeDir()
	return []string{
		filepath.Join(dir, "frontend", "index.html"),
		filepath.Join(dir, backendLibraryName()),
		filepath.Join(dir, "updater-frontend", "index.html"),
		filepath.Join(dir, updaterLibraryName()),
	}
}

// computeContentMarker — sha256 (hex) об'єднаного контенту всіх джерел.
func computeContentMarker() string {
	h := sha256.New()
	for _, p := range webviewContentSources() {
		b, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(h, "missing:%s\n", p)
			continue
		}
		sum := sha256.Sum256(b)
		fmt.Fprintf(h, "%s:%x\n", p, sum)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func migrateLegacyLocalAppDataProfile() {
	target := webviewUserDataPath()
	if _, err := os.Stat(target); err == nil {
		return
	}
	installName := installDirName()
	var legacy string
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		legacy = filepath.Join(local, installName, "webview2", "current")
	}
	if legacy == "" {
		return
	}
	if _, err := os.Stat(legacy); err != nil {
		return
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return
	}
	if err := os.Rename(legacy, target); err != nil {
		if err := copyTree(legacy, target); err != nil {
			return
		}
		_ = os.RemoveAll(legacy)
	}
}

// copyTree рекурсивно копіює теку.
func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		from := filepath.Join(src, e.Name())
		to := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTree(from, to); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// syncWebViewProfile — маркер-перевірка WebView2-профілю.
func syncWebViewProfile() {
	profile := webviewUserDataPath()
	markerPath := filepath.Join(filepath.Dir(profile), contentMarkerFileName)
	want := computeContentMarker()

	cleanupLegacyProfiles(filepath.Dir(profile))

	old := ""
	if b, err := os.ReadFile(markerPath); err == nil {
		old = string(b)
	}

	if old == want {
		if err := cleanupWebViewCaches(profile); err != nil {
			println("webview cache cleanup:", err.Error())
		}
		return
	}

	if err := os.RemoveAll(profile); err != nil {
		return
	}
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(markerPath, []byte(want), 0o644)
}

// cleanupLegacyProfiles видаляє webview2\v<...> теки (колишня версіонована схема профілю), лишаючи лише current.
func cleanupLegacyProfiles(webviewRoot string) {
	entries, err := os.ReadDir(webviewRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "current" {
			continue
		}
		if len(e.Name()) > 1 && e.Name()[0] == 'v' {
			_ = os.RemoveAll(filepath.Join(webviewRoot, e.Name()))
		}
	}
}
