//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// setWebviewMemoryLevel — лише Windows (WebView2).
func setWebviewMemoryLevel(*application.WebviewWindow, bool) {}
