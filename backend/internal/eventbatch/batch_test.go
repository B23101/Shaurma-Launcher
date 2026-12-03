package eventbatch

import (
	"sync"
	"testing"
	"time"
)

func TestBatcherFlushesBySizeAndTimer(t *testing.T) {
	var mu sync.Mutex
	var got [][]any
	b := New(20*time.Millisecond, 3, func(batch []any) { mu.Lock(); got = append(got, batch); mu.Unlock() })
	b.Add(1)
	b.Add(2)
	b.Add(3)
	b.Add(4)
	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || len(got[0]) != 3 || len(got[1]) != 1 {
		t.Fatalf("batches: %v", got)
	}
}
