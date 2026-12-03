//go:build !linux

package main

func recoverGPUStartup()        {}
func recoverGPUStartupRecover() {}
func removeGPUCrashMarker()     {}

func gpuSafeModeRequested() bool { return false }
