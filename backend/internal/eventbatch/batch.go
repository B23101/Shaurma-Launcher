// Package eventbatch збирає часті події в пачки, щоб інтерфейс не отримував їх по одній.
package eventbatch

import (
	"sync"
	"time"
)

// Batcher накопичує елементи й віддає їх пачкою через interval після першого елемента
// або одразу, коли їх набралося maxSize.
type Batcher struct {
	interval time.Duration
	maxSize  int
	flush    func(batch []any)

	mu      sync.Mutex
	pending []any
	timer   *time.Timer
}

// New створює Batcher, який передає пачки у flush.
func New(interval time.Duration, maxSize int, flush func(batch []any)) *Batcher {
	return &Batcher{interval: interval, maxSize: maxSize, flush: flush}
}

// Add додає елемент у пачку.
func (b *Batcher) Add(item any) {
	b.mu.Lock()
	b.pending = append(b.pending, item)
	var batch []any
	switch {
	case len(b.pending) >= b.maxSize:
		batch = b.pending
		b.pending = nil
		if b.timer != nil {
			b.timer.Stop()
			b.timer = nil
		}
	case len(b.pending) == 1:
		b.timer = time.AfterFunc(b.interval, b.Flush)
	}
	b.mu.Unlock()
	if batch != nil {
		b.flush(batch)
	}
}

// Flush віддає накопичене одразу.
func (b *Batcher) Flush() {
	b.mu.Lock()
	batch := b.pending
	b.pending = nil
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.mu.Unlock()
	if len(batch) > 0 {
		b.flush(batch)
	}
}
