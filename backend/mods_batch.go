package main

import (
	"sync"
	"time"

	"shaurma-launcher-backend/internal/eventbatch"
)

// Події перевірки й оновлення модів ідуть в інтерфейс пачками, щоб вікно не підвисало.
const (
	modsBatchInterval = 40 * time.Millisecond
	modsBatchFlushAt  = 200
)

// modsBatchState — пачки подій прогресу перевірки модів і оновлення окремого мода.
type modsBatchState struct {
	once      sync.Once
	progressB *eventbatch.Batcher
	oneB      *eventbatch.Batcher
}

func (a *App) ensureModsBatchers() {
	a.modsBatch.once.Do(func() {
		a.modsBatch.progressB = eventbatch.New(modsBatchInterval, modsBatchFlushAt, func(batch []any) {
			a.emit("mods:update-progress:batch", batch)
		})
		a.modsBatch.oneB = eventbatch.New(modsBatchInterval, modsBatchFlushAt, func(batch []any) {
			a.emit("mods:update-one:batch", batch)
		})
	})
}

// emitModsUpdateProgress ставить подію прогресу перевірки модів у пачку.
func (a *App) emitModsUpdateProgress(payload map[string]any) {
	a.ensureModsBatchers()
	a.modsBatch.progressB.Add(payload)
}

// emitModsUpdateOne ставить подію оновлення одного мода в пачку.
func (a *App) emitModsUpdateOne(payload map[string]any) {
	a.ensureModsBatchers()
	a.modsBatch.oneB.Add(payload)
}
