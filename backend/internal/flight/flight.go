// Package flight — спільні завдання: однакові запити чекають одне виконання й бачать той самий прогрес.
package flight

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ErrCancelled — цей підписник перестав чекати. Інших підписників це не зачіпає.
var ErrCancelled = errors.New("flight: cancelled")

const poll = 50 * time.Millisecond

// Group тримає активні завдання за ключем. Нульове значення готове до роботи.
type Group[P, R any] struct {
	mu   sync.Mutex
	jobs map[string]*job[P, R]
}

type job[P, R any] struct {
	// deliver серіалізує виклики колбеків, підписку та відписку.
	deliver sync.Mutex
	subs    map[*func(P)]struct{}
	last    *P
	aborted atomic.Bool
	done    chan struct{}
	res     R
	err     error
}

// Do приєднується до завдання key або запускає work. Після повернення onProgress більше не викликається.
// work дізнається через aborted, що результат уже нікому не потрібен.
func (g *Group[P, R]) Do(key string, onProgress func(P), cancelled func() bool,
	work func(report func(P), aborted func() bool) (R, error)) (R, error) {
	var zero R
	if onProgress == nil {
		onProgress = func(P) {}
	}
	isCancelled := func() bool { return cancelled != nil && cancelled() }
	sub := &onProgress

	var j *job[P, R]
	for j == nil {
		if isCancelled() {
			return zero, ErrCancelled
		}
		g.mu.Lock()
		cur := g.jobs[key]
		switch {
		case cur == nil:
			j = &job[P, R]{subs: map[*func(P)]struct{}{sub: {}}, done: make(chan struct{})}
			if g.jobs == nil {
				g.jobs = map[string]*job[P, R]{}
			}
			g.jobs[key] = j
			g.mu.Unlock()
			go g.run(key, j, work)
		case cur.aborted.Load():
			// Скасоване завдання ще прибирає за собою: два записи в ту саму теку не допускаємо.
			g.mu.Unlock()
			select {
			case <-cur.done:
			case <-time.After(poll):
			}
		default:
			g.mu.Unlock()
			cur.deliver.Lock()
			// Поки чекали на deliver, завдання могли скасувати.
			if !cur.aborted.Load() {
				cur.subs[sub] = struct{}{}
				if cur.last != nil {
					onProgress(*cur.last)
				}
				j = cur
			}
			cur.deliver.Unlock()
		}
	}

	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		select {
		case <-j.done:
			j.leave(sub)
			return j.res, j.err
		case <-tick.C:
			if isCancelled() {
				j.leave(sub)
				return zero, ErrCancelled
			}
		}
	}
}

func (j *job[P, R]) leave(sub *func(P)) {
	j.deliver.Lock()
	defer j.deliver.Unlock()
	delete(j.subs, sub)
	if len(j.subs) == 0 {
		j.aborted.Store(true)
	}
}

func (g *Group[P, R]) run(key string, j *job[P, R], work func(func(P), func() bool) (R, error)) {
	defer func() {
		if r := recover(); r != nil {
			j.err = fmt.Errorf("внутрішня помилка встановлення: %v", r)
		}
		g.mu.Lock()
		delete(g.jobs, key)
		g.mu.Unlock()
		close(j.done)
	}()
	j.res, j.err = work(func(p P) {
		j.deliver.Lock()
		defer j.deliver.Unlock()
		j.last = &p
		for sub := range j.subs {
			(*sub)(p)
		}
	}, j.aborted.Load)
}
