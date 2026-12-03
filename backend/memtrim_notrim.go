//go:build !windows

package main

func trimProcessWorkingSets() int { return 0 }

func logWorkingSetTrim(int, uint64) {}
