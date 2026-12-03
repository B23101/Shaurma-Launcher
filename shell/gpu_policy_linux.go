//go:build linux

package main

// noWorkingGpu — чи треба вимикати апаратне прискорення webview.
func noWorkingGpu() bool {
	return !hasWorkingGPU()
}
