//go:build !windows

package main

func elevateSandboxSetup([]string) error { return errSandboxDeclined }
