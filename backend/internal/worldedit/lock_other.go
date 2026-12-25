//go:build !windows

package worldedit

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// InUse — чи тримає світ відкритим якась гра: вона блокує session.lock.
func InUse(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, "session.lock"), os.O_RDWR, 0)
	if err != nil {
		return !os.IsNotExist(err)
	}
	defer f.Close()
	lk := unix.Flock_t{Type: unix.F_WRLCK, Whence: 0, Start: 0, Len: 0}
	if err := unix.FcntlFlock(f.Fd(), unix.F_GETLK, &lk); err != nil {
		return false
	}
	return lk.Type != unix.F_UNLCK
}
