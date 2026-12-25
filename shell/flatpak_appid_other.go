//go:build !linux || !cgo || android

package main

// flatpakIDService потрібна лише Linux-збірці.
type flatpakIDService struct{}
