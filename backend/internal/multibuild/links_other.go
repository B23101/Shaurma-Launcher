//go:build !windows

package multibuild

import (
	"os"
	"syscall"
)

func linkCount(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Nlink)
	}
	return 0
}
