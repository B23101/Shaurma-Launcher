package newupdate

import (
	"os"
	"syscall"
)

// openLock відкриває lock-файл без спільного доступу. Система закриває його разом із процесом, тож після
// збою він не заважає наступному оновленню.
func openLock(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, ErrBusy
	}
	return os.NewFile(uintptr(h), path), nil
}
