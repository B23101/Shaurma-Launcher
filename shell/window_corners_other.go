//go:build !linux || !cgo || android || server

package main

// prepareRoundedCorners — поза десктопним Linux кути заокруглює сама система.
func prepareRoundedCorners() {}
