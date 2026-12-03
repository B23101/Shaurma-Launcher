package main

import (
	"fmt"
	"strings"

	"shaurma-launcher-backend/internal/sync"
)

// emitSyncReport друкує в консоль встановлення (подія "installer:log") компактний підсумок того.
func (a *App) emitSyncReport(report sync.SyncReport) {
	updated := len(report.UpdatedFiles) + len(report.UpdatedFolders)
	removed := len(report.RemovedFiles)
	skipped := len(report.SkippedFolders)

	if updated == 0 && removed == 0 && skipped == 0 {
		a.emit("installer:log", "Синхронізація: усі файли вже актуальні, змін немає.")
		return
	}

	var parts []string
	if len(report.UpdatedFiles) > 0 {
		parts = append(parts, fmt.Sprintf("файлів оновлено: %d", len(report.UpdatedFiles)))
	}
	if len(report.UpdatedFolders) > 0 {
		parts = append(parts, fmt.Sprintf("тек перезаписано: %d", len(report.UpdatedFolders)))
	}
	if removed > 0 {
		parts = append(parts, fmt.Sprintf("видалено як зайве: %d", removed))
	}
	a.emit("installer:log", "Синхронізація: "+strings.Join(parts, ", ")+".")

	if skipped > 0 {
		a.emit("installer:log", fmt.Sprintf(
			"Не чіпаю (правило «Оновити при старті», вже на диску): %s",
			strings.Join(report.SkippedFolders, ", ")))
	}
}

func (a *App) emitSkippedProtectedFiles(skipped []string) {
	if len(skipped) == 0 {
		return
	}
	a.emit("installer:log", fmt.Sprintf(
		"Не чіпаю (файли гравця, вже на диску): %s",
		strings.Join(skipped, ", ")))
}
