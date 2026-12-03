package core

import (
	"testing"
	"time"
)

func TestHoldSplash_AlreadyElapsed(t *testing.T) {
	start := time.Now().Add(-2 * minSplashShow)
	began := time.Now()
	holdSplash(start, minSplashShow)
	if d := time.Since(began); d > 100*time.Millisecond {
		t.Fatalf("holdSplash спав надто довго (%v) при вже пройденому мінімумі", d)
	}
}

func TestHoldSplash_HoldsMinimum(t *testing.T) {
	start := time.Now()
	began := time.Now()
	holdSplash(start, minSplashShow)
	elapsed := time.Since(began)
	if elapsed < minSplashShow-150*time.Millisecond {
		t.Fatalf("holdSplash протримав екран лише %v, очікувалось ≥ %v", elapsed, minSplashShow)
	}
	if elapsed > minSplashShow+500*time.Millisecond {
		t.Fatalf("holdSplash протримав екран занадто довго: %v", elapsed)
	}
}

// TestHold_QuickSkipsPause — запуск з ярлика (Quick).
func TestHold_QuickSkipsPause(t *testing.T) {
	cb := Callbacks{Quick: true}
	began := time.Now()
	cb.hold(time.Now())
	if d := time.Since(began); d > 100*time.Millisecond {
		t.Fatalf("швидкий режим не має чекати, але hold спав %v", d)
	}
}

// TestHold_NormalKeepsPause — звичайний старт (без ярлика) поводиться як раніше.
func TestHold_NormalKeepsPause(t *testing.T) {
	cb := Callbacks{}
	began := time.Now()
	cb.hold(time.Now())
	if d := time.Since(began); d < minSplashShow-150*time.Millisecond {
		t.Fatalf("звичайний режим мав триматись ~%v, але hold спав %v", minSplashShow, d)
	}
}
