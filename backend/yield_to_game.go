package main

import "sync"

type cpuPriority int

const (
	cpuNormal cpuPriority = iota
	cpuLow
	cpuInterface
)

// launcherPriority ділить процесор між грою та лаунчером. Поки гра працює, а вікно лаунчера неактивне, лаунчер
// поступається їй. Поки гравець у лаунчері, інтерфейс має перевагу над фоновими програмами й відповідає
// навіть на завантаженому ПК; фонова робота самого лаунчера переваги не отримує.
var launcherPriority = &priorityState{window: true, apply: applyCPUPriority}

type priorityState struct {
	mu           sync.Mutex
	game, window bool
	current      cpuPriority
	apply        func(cpuPriority)
}

func (p *priorityState) setGame(running bool)  { p.update(func() { p.game = running }) }
func (p *priorityState) setWindow(active bool) { p.update(func() { p.window = active }) }

func (p *priorityState) update(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change()
	want := cpuNormal
	switch {
	case p.window:
		want = cpuInterface
	case p.game:
		want = cpuLow
	}
	if want == p.current {
		return
	}
	p.current = want
	p.apply(want)
}
