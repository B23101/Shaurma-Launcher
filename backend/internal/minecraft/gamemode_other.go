//go:build !linux

package minecraft

func registerGameMode(int) error   { return nil }
func unregisterGameMode(int) error { return nil }
