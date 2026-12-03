//go:build !windows

package main

import "time"

// systemIdleDuration — лише Windows.
func systemIdleDuration() (time.Duration, bool) { return 0, false }
