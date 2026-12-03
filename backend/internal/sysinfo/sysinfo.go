// Package sysinfo збирає інформацію про систему.
package sysinfo

import "shaurma-launcher-backend/internal/model"

// Collect повертає інформацію про систему.
func Collect(dir string) model.SystemInfo {
	return collect(dir)
}
