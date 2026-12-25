package main

import "testing"

// Пріоритет знижено лише під час гри з неактивним вікном лаунчера.
func TestYieldToGame(t *testing.T) {
	low := false
	p := &priorityState{window: true, lower: func() { low = true }, restore: func() { low = false }}
	for i, s := range []struct {
		game, window, want bool
	}{{true, true, false}, {true, false, true}, {true, true, false}, {true, false, true}, {false, false, false}, {false, true, false}} {
		p.setGame(s.game)
		p.setWindow(s.window)
		if low != s.want {
			t.Fatal("крок", i, "знижено:", low)
		}
	}
}
