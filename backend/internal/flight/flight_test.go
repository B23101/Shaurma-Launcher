package flight

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedRunAndProgress(t *testing.T) {
	var g Group[int, string]
	var runs atomic.Int32
	step := make(chan struct{})
	work := func(report func(int), _ func() bool) (string, error) {
		runs.Add(1)
		report(10)
		<-step
		report(90)
		return "ok", nil
	}
	var mu sync.Mutex
	got := map[string][]int{}
	var wg sync.WaitGroup
	join := func(name string) {
		joined := make(chan struct{})
		var once sync.Once
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := g.Do("k", func(p int) {
				mu.Lock()
				got[name] = append(got[name], p)
				mu.Unlock()
				once.Do(func() { close(joined) })
			}, nil, work)
			if res != "ok" || err != nil {
				t.Errorf("%s: %q %v", name, res, err)
			}
		}()
		<-joined
	}
	join("a")
	join("b")
	close(step)
	wg.Wait()
	if runs.Load() != 1 {
		t.Fatalf("runs = %d", runs.Load())
	}
	for _, n := range []string{"a", "b"} {
		if len(got[n]) != 2 || got[n][0] != 10 || got[n][1] != 90 {
			t.Fatalf("%s: %v", n, got[n])
		}
	}
}

func TestCancelOneKeepsJob(t *testing.T) {
	var g Group[int, int]
	release := make(chan struct{})
	var aborted atomic.Bool
	work := func(report func(int), ab func() bool) (int, error) {
		report(1)
		<-release
		aborted.Store(ab())
		return 7, nil
	}
	started := make(chan struct{})
	first := make(chan int)
	go func() {
		res, _ := g.Do("k", func(int) { close(started) }, nil, work)
		first <- res
	}()
	<-started
	var stop atomic.Bool
	_, err := g.Do("k", func(int) { stop.Store(true) }, stop.Load, work)
	if err != ErrCancelled {
		t.Fatal(err)
	}
	close(release)
	if res := <-first; res != 7 || aborted.Load() {
		t.Fatalf("res=%d aborted=%v", res, aborted.Load())
	}
}

func TestLastCancelAbortsAndNextWaits(t *testing.T) {
	var g Group[int, int]
	var active, overlap atomic.Int32
	work := func(report func(int), aborted func() bool) (int, error) {
		if active.Add(1) > 1 {
			overlap.Add(1)
		}
		defer active.Add(-1)
		report(1)
		for i := 0; i < 20 && !aborted(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if aborted() {
			time.Sleep(100 * time.Millisecond)
			return 0, ErrCancelled
		}
		return 5, nil
	}
	var stop atomic.Bool
	if _, err := g.Do("k", func(int) { stop.Store(true) }, stop.Load, work); err != ErrCancelled {
		t.Fatal(err)
	}
	res, err := g.Do("k", nil, nil, work)
	if res != 5 || err != nil || overlap.Load() != 0 {
		t.Fatalf("res=%d err=%v overlap=%d", res, err, overlap.Load())
	}
}
