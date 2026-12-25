//go:build windows

package multibuild

import (
	"os"
	"syscall"
)

// linkCount — скільки імен має файл.
func linkCount(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var info syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info) != nil {
		return 0
	}
	return int(info.NumberOfLinks)
}
