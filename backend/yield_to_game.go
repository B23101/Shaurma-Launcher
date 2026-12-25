package main

import "sync"

// yieldToGame поступається процесором грі: лаунчер отримує нижчий пріоритет, лише поки гра працює, а його вікно
// не активне. Коли гравець повертається в лаунчер, інтерфейс знову відповідає без затримок.
var yieldToGame = &priorityState{window: true, lower: guardGamePriority, restore: restoreGamePriority}

type priorityState struct {
	mu             sync.Mutex
	game, window   bool
	lowered        bool
	lower, restore func()
}

func (p *priorityState) setGame(running bool)  { p.update(func() { p.game = running }) }
func (p *priorityState) setWindow(active bool) { p.update(func() { p.window = active }) }

func (p *priorityState) update(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change()
	want := p.game && !p.window
	if want == p.lowered {
		return
	}
	p.lowered = want
	if want {
		p.lower()
	} else {
		p.restore()
	}
}
