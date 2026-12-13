// Package netstate визначає, чи є в користувача інтернет, не покладаючись на один сайт.
package netstate

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// DefaultProbes — незалежні сайти: «офлайн» означає, що не відповів жоден, а не що один із них
// заблокований провайдером або тимчасово лежить.
var DefaultProbes = []string{
	"https://api.modrinth.com/v2",
	"https://piston-meta.mojang.com",
	"https://github.com",
	"https://www.cloudflare.com/cdn-cgi/trace",
}

// Online повертає true, щойно відповів будь-який із urls (підходить будь-який HTTP-статус: канал працює).
func Online(ctx context.Context, urls []string, timeout time.Duration) bool {
	if len(urls) == 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{Timeout: timeout}
	ok := make(chan bool, len(urls))
	for _, u := range urls {
		go func(u string) {
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
			if err != nil {
				ok <- false
				return
			}
			req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+netcheck)")
			resp, err := client.Do(req)
			if err != nil {
				ok <- false
				return
			}
			_ = resp.Body.Close()
			ok <- true
		}(u)
	}
	for range urls {
		if <-ok {
			return true
		}
	}
	return false
}

// Tracker згладжує стан: «офлайн» оголошується лише після кількох невдалих перевірок поспіль,
// щоб разовий збій не мигав банером «немає мережі» і не вимикав онлайн-функції.
type Tracker struct {
	// FailuresToOffline — скільки невдач поспіль потрібно (за замовчуванням 2).
	FailuresToOffline int

	mu       sync.Mutex
	state    bool
	known    bool
	failures int
}

// Update приймає результат чергової перевірки; changed=true, коли показаний стан змінився.
func (t *Tracker) Update(online bool) (state, changed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	need := t.FailuresToOffline
	if need <= 0 {
		need = 2
	}
	if online {
		t.failures = 0
	} else {
		t.failures++
		// Невідомий стан (старт) і досить невдач — офлайн; відомий «онлайн» тримаємо до порогу.
		if t.known && t.state && t.failures < need {
			return t.state, false
		}
	}
	prev, wasKnown := t.state, t.known
	t.state, t.known = online, true
	return t.state, !wasKnown || prev != online
}
