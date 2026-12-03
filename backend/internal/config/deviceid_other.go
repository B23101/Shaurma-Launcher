//go:build !windows

package config

import "os"

// machineSeed на не-Windows платформах.
func machineSeed() []byte {
	if data, err := os.ReadFile("/etc/machine-id"); err == nil {
		return data
	}
	return nil
}
