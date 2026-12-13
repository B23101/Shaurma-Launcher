//go:build windows

package minecraft

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var procMultiByteToWideChar = syscall.NewLazyDLL("kernel32.dll").NewProc("MultiByteToWideChar")

// decodeNativeConsole перекодовує рядок із системної ANSI-кодової сторінки (CP_ACP) в UTF-8.
func decodeNativeConsole(s string) string {
	if s == "" {
		return s
	}
	b := []byte(s)
	n, _, _ := procMultiByteToWideChar.Call(0, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if n == 0 {
		return s
	}
	w := make([]uint16, n)
	n2, _, _ := procMultiByteToWideChar.Call(0, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&w[0])), n)
	if n2 == 0 {
		return s
	}
	return string(utf16.Decode(w[:n2]))
}
