//go:build windows

package minecraft

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	argKernel32             = syscall.NewLazyDLL("kernel32.dll")
	argProcGetACP           = argKernel32.NewProc("GetACP")
	argProcWideCharToMultiB = argKernel32.NewProc("WideCharToMultiByte")
)

const (
	cpUTF8           = 65001
	wcNoBestFitChars = 0x00000400
)

// argFileNativeBytes кодує рядок так, як java.exe читає @argfile: у системній ANSI-кодовій сторінці
// (cp1251 на українській Windows), а не в UTF-8. Інакше «немає інвентаря» у --gameDir перетворюється на
// «РЅРµРјР°С” С–РЅРІРµРЅС‚Р°СЂСЏ», а кириличний нік стає сміттям.
// ok=false, якщо рядок не вміщається в кодову сторінку без втрат (емодзі, чужі алфавіти) або сторінка
// багатобайтова (другий байт може збігтися з '\' чи '"') — тоді аргументи йдуть напряму в командний рядок.
func argFileNativeBytes(s string) ([]byte, bool) {
	if isASCII(s) {
		return []byte(s), true
	}
	acp, _, _ := argProcGetACP.Call()
	if acp == cpUTF8 {
		return []byte(s), true
	}
	w := utf16.Encode([]rune(s))
	if len(w) == 0 {
		return nil, true
	}
	var used int32
	n, _, _ := argProcWideCharToMultiB.Call(acp, wcNoBestFitChars,
		uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)), 0, 0, 0, uintptr(unsafe.Pointer(&used)))
	if n == 0 {
		return nil, false
	}
	buf := make([]byte, n)
	n2, _, _ := argProcWideCharToMultiB.Call(acp, wcNoBestFitChars,
		uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)),
		uintptr(unsafe.Pointer(&buf[0])), n, 0, uintptr(unsafe.Pointer(&used)))
	if n2 == 0 || used != 0 || int(n2) != len(w) {
		return nil, false
	}
	return buf[:n2], true
}
