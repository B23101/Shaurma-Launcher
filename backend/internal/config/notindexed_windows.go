//go:build windows

package config

import (
	"golang.org/x/sys/windows"
)

// MarkNotIndexed ставить на теці атрибут FILE_ATTRIBUTE_NOT_CONTENT_INDEXED (0x2000).
func MarkNotIndexed(dir string) {
	if dir == "" {
		return
	}
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return
	}
	if attrs&windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED != 0 {
		return
	}
	_ = windows.SetFileAttributes(p, attrs|windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED)
}
