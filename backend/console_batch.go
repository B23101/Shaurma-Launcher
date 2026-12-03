package main

import (
	"sync"
	"time"

	"shaurma-launcher-backend/internal/eventbatch"
	"shaurma-launcher-backend/internal/model"
)

// Рядки логу гри йдуть в інтерфейс пачками, а не по одному.
const (
	consoleBatchInterval = 40 * time.Millisecond
	consoleBatchFlushAt  = 500
)

// consoleBatchState — пачки рядків консолі для живого потоку й для консолі збірки.
type consoleBatchState struct {
	once     sync.Once
	consoleB *eventbatch.Batcher
	buildB   *eventbatch.Batcher
}

func (a *App) ensureConsoleBatchers() {
	a.consoleBatch.once.Do(func() {
		a.consoleBatch.consoleB = eventbatch.New(consoleBatchInterval, consoleBatchFlushAt, func(batch []any) {
			a.emit("console:lines", batch)
		})
		a.consoleBatch.buildB = eventbatch.New(consoleBatchInterval, consoleBatchFlushAt, func(batch []any) {
			a.emit("buildConsole:lines", batch)
		})
	})
}

// emitConsoleLine ставить рядок живого потоку консолі.
func (a *App) emitConsoleLine(line string) {
	a.ensureConsoleBatchers()
	a.consoleBatch.consoleB.Add(line)
}

// emitBuildConsoleLine ставить рядок консолі конкретної збірки й акаунта.
func (a *App) emitBuildConsoleLine(l model.BuildConsoleLine) {
	a.ensureConsoleBatchers()
	a.consoleBatch.buildB.Add(l)
}
