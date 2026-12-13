package main

import (
	"testing"

	"shaurma-launcher-backend/internal/java"
)

func TestJava32BitRAMWarning(t *testing.T) {
	cases := []struct {
		info *java.Info
		ram  int
		warn bool
	}{
		{nil, 4096, false},
		{&java.Info{Bits: 64}, 8192, false},
		{&java.Info{Bits: 32}, 1024, false},
		{&java.Info{Bits: 32}, 2048, true},
		{&java.Info{Bits: 0}, 4096, false},
	}
	for _, c := range cases {
		if got := java32BitRAMWarning(c.info, c.ram) != ""; got != c.warn {
			t.Fatalf("info=%+v ram=%d: попередження=%v, очікували %v", c.info, c.ram, got, c.warn)
		}
	}
}
