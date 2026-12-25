//go:build !windows

package newupdate

import (
	"os"
	"syscall"
)

// openLock відкриває lock-файл ексклюзивно. Ядро знімає замок разом із процесом, тож після збою він не лишається.
func openLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrBusy
	}
	return f, nil
}
