package main

import (
	"sync"
	"testing"
	"time"
)

// Потік подій стискається до кількох, остання не губиться, а етап і завершення приходять одразу й по порядку.
func TestProgressGate(t *testing.T) {
	var g progressGate
	var mu sync.Mutex
	var got []int
	offer := func(n int, state string, final bool) {
		g.offer("job", state, final, func() { mu.Lock(); got = append(got, n); mu.Unlock() })
	}
	seen := func() []int { mu.Lock(); defer mu.Unlock(); return append([]int{}, got...) }
	for i := range 1000 {
		offer(i, "files", false)
	}
	if s := seen(); len(s) > 3 || s[0] != 0 {
		t.Fatal("перша подія або забагато подій:", s)
	}
	time.Sleep(progressGap + 100*time.Millisecond)
	if s := seen(); s[len(s)-1] != 999 {
		t.Fatal("останнє значення загублено:", s)
	}
	offer(1000, "files", false)
	offer(1001, "files", false)
	offer(1002, "unpack", false)
	if s := seen(); s[len(s)-1] != 1002 {
		t.Fatal("новий етап затримано:", s)
	}
	offer(1003, "unpack", false)
	offer(1004, "unpack", true)
	time.Sleep(progressGap + 100*time.Millisecond)
	if s := seen(); s[len(s)-1] != 1004 {
		t.Fatal("після завершення прийшла стара подія:", s)
	}
}

func TestProgressOf(t *testing.T) {
	for _, c := range []struct {
		name    string
		payload any
		gated   bool
		final   bool
	}{
		{"launch:progress", LaunchProgress{InstanceID: "x", Stage: LaunchStageJava}, true, false},
		{"launch:progress", LaunchProgress{InstanceID: "x", Done: true}, true, true},
		{"launch:progress", LaunchProgress{InstanceID: "x", Warning: "увага"}, false, false},
		{"sync:progress", customSyncProgressPayload{PackID: "x", Mode: "running"}, true, false},
		{"sync:progress", customSyncProgressPayload{PackID: "x", Mode: "paused"}, true, true},
		{"builds:changed", "x", false, false},
	} {
		key, _, final := progressOf(c.name, c.payload)
		if (key != "") != c.gated || final != c.final {
			t.Errorf("%s %+v: key=%q final=%v", c.name, c.payload, key, final)
		}
	}
}
