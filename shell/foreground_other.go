//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func allowAnyForeground() {}

func forceForeground(_ *application.WebviewWindow) {}
