package download

import (
	"shaurma-launcher-backend/internal/crashguard"
	"sync"
)

const (
	defaultMaxConcurrent = 10
)

// pool — спільний на весь Engine пул воркерів.
type pool struct {
	mu      sync.Mutex
	max     int
	workers int
	ch      chan func()
}

func newPool(max int) *pool {
	return &pool{max: max, ch: make(chan func(), 256)}
}

// setCeiling оновлює верхню межу пулу в рантаймі, коли користувач змінює maxConcurrentDownloads у налаштуваннях.
func (p *pool) setCeiling(max int) {
	p.mu.Lock()
	p.max = max
	p.mu.Unlock()
}

func (p *pool) submit(fn func()) {
	p.mu.Lock()
	if p.workers < p.max {
		p.workers++
		{
			_f := p.worker
			go func() {
				defer crashguard.Recover("p.worker")
				_f()
			}()
		}
	}
	p.mu.Unlock()
	p.ch <- fn
}

func (p *pool) worker() {
	for fn := range p.ch {
		fn()
	}
}

// Engine — спільний пул воркерів завантажень лаунчера.
type Engine struct {
	mu   sync.Mutex
	pool *pool
}

func NewEngine() *Engine {
	return &Engine{pool: newPool(defaultMaxConcurrent)}
}

// SetLimits оновлює ліміт одночасних завантажень (вкладка «Завдання»).
func (e *Engine) SetLimits(maxConcurrent int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if maxConcurrent > 0 {
		e.pool.setCeiling(maxConcurrent)
	}
}

// Submit віддає функцію в спільний пул Engine.
func (e *Engine) Submit(fn func()) { e.pool.submit(fn) }
