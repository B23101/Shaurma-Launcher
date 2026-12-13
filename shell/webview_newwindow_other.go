//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// routeNewWindowsToBrowser is only needed for WebView2 (see webview_newwindow_windows.go).
func routeNewWindowsToBrowser(*application.WebviewWindow) {}
