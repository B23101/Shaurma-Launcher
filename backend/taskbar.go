package main

// taskbarState — стан прогрес-бара в таскбарі.
type taskbarState int

const (
	taskbarNormal taskbarState = iota
	taskbarIndeterminate
	taskbarPaused
	taskbarError
	taskbarNone
)
