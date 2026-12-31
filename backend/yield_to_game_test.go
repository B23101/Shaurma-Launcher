package main

import "testing"

// Перевага — інтерфейсу, поки вікно активне; гра отримує процесор, щойно гравець повернувся в неї.
func TestLauncherPriority(t *testing.T) {
	got := cpuNormal
	p := &priorityState{apply: func(c cpuPriority) { got = c }}
	for i, s := range []struct {
		game, window bool
		want         cpuPriority
	}{{false, true, cpuInterface}, {true, true, cpuInterface}, {true, false, cpuLow}, {true, true, cpuInterface}, {true, false, cpuLow}, {false, false, cpuNormal}, {false, true, cpuInterface}} {
		p.setGame(s.game)
		p.setWindow(s.window)
		if got != s.want {
			t.Fatal("крок", i, "пріоритет:", got)
		}
	}
}
