//go:build !windows

// Package authenticode — поза Windows підпису PE немає.
package authenticode

import "shaurma-trust"

func Verify(path string, signers []trust.AuthenticodeSigner) error { return nil }
