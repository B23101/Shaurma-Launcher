//go:build !windows

package main

// nativecrash_other.go — на решті платформ нативного запису збоїв немає.
func installNativeCrashReporter() {}

// nativeCrashHint — підказка для наглядача (Windows-реалізація пише про logs/crash-native.log).
func nativeCrashHint(installDir string) string { return "" }
