//go:build !windows

package sandbox

import (
	"os"
	"syscall"
)

func links(path string) uint32 {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint32(st.Nlink)
	}
	return 0
}
