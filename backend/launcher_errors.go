package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxErrorEntries = 500

// LauncherErrorEntry — один запис у журналі помилок.
type LauncherErrorEntry struct {
	Time    string `json:"time"`
	Source  string `json:"source"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

var (
	errBufMu sync.Mutex
	errBuf   = make([]LauncherErrorEntry, 0, maxErrorEntries)
)

// logError — внутрішній хелпер для бекенду: тихо пише помилку в буфер.
func (a *App) logError(source string, err error) {
	if err == nil {
		return
	}
	appendError(source, err.Error(), "")
}

// logErrorDetail — як logError, але з додатковим детальним текстом.
func (a *App) logErrorDetail(source, message, detail string) {
	appendError(source, message, detail)
}

func appendError(source, message, detail string) {
	e := LauncherErrorEntry{
		Time:    time.Now().UTC().Format(time.RFC3339),
		Source:  source,
		Message: message,
		Detail:  detail,
	}
	errBufMu.Lock()
	defer errBufMu.Unlock()
	if len(errBuf) >= maxErrorEntries {
		copy(errBuf, errBuf[1:])
		errBuf[len(errBuf)-1] = e
	} else {
		errBuf = append(errBuf, e)
	}
}

// AppendLauncherError — публічний метод для фронтенду.
func (a *App) AppendLauncherError(source, message, detail string) {
	appendError(source, message, detail)
}

// GetLauncherErrors повертає всі накопичені помилки.
func (a *App) GetLauncherErrors() []LauncherErrorEntry {
	errBufMu.Lock()
	defer errBufMu.Unlock()
	out := make([]LauncherErrorEntry, len(errBuf))
	copy(out, errBuf)
	return out
}

// GetLauncherErrorCount повертає кількість записаних помилок.
func (a *App) GetLauncherErrorCount() int {
	errBufMu.Lock()
	defer errBufMu.Unlock()
	return len(errBuf)
}

// ExportLauncherErrors відкриває діалог «Зберегти файл» і записує JSON з усіма помилками.
func (a *App) ExportLauncherErrors() (string, error) {
	errBufMu.Lock()
	snapshot := make([]LauncherErrorEntry, len(errBuf))
	copy(snapshot, errBuf)
	errBufMu.Unlock()

	defaultName := fmt.Sprintf("shaurma-errors-%s.json", time.Now().Format("2006-01-02_15-04-05"))

	path := bridgeDialogSaveFile("Зберегти журнал помилок лаунчера", defaultName, map[string][]string{
		"JSON (*.json)": {"json"},
	})
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", fmt.Errorf("серіалізація: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return "", err
	}
	return path, nil
}

// autoSaveLauncherErrorLog автоматично зберігає журнал помилок у теку логів при закритті лаунчера.
func (a *App) autoSaveLauncherErrorLog() {
	errBufMu.Lock()
	if len(errBuf) == 0 {
		errBufMu.Unlock()
		return
	}
	snapshot := make([]LauncherErrorEntry, len(errBuf))
	copy(snapshot, errBuf)
	errBufMu.Unlock()

	logsDir := a.cfg.LogsDir()
	_ = os.MkdirAll(logsDir, 0755)
	path := filepath.Join(logsDir, "launcher-errors.json")

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0644)
}
