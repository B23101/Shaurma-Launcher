package social

import (
	"sync"
	"time"
)

// DefaultDailyRequestBudget — стеля запитів до Worker на один клієнт за добу.
const DefaultDailyRequestBudget = 5000

// Budget — ковзне вікно запитів для одного клієнта.
type Budget struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	start  time.Time
	used   int
	now    func() time.Time
}

// NewBudget створює ліміт.
func NewBudget(limit int, window time.Duration) *Budget {
	if limit <= 0 {
		limit = DefaultDailyRequestBudget
	}
	if window <= 0 {
		window = 24 * time.Hour
	}
	return &Budget{limit: limit, window: window, now: time.Now}
}

// Allow споживає один запит і повідомляє, чи можна його робити.
func (b *Budget) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if b.start.IsZero() || now.Sub(b.start) >= b.window {
		b.start = now
		b.used = 0
	}
	if b.used >= b.limit {
		return false
	}
	b.used++
	return true
}

// Remaining — скільки запитів лишилось у поточному вікні (для діагностики).
func (b *Budget) Remaining() int {
	if b == nil {
		return DefaultDailyRequestBudget
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if b.start.IsZero() || now.Sub(b.start) >= b.window {
		return b.limit
	}
	if b.used >= b.limit {
		return 0
	}
	return b.limit - b.used
}
