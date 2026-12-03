package main

import "unsafe"

// cstrPtr повертає NUL-завершену копію рядка для передачі через C ABI.
func cstrPtr(s string) (unsafe.Pointer, []byte) {
	if s == "" {
		return nil, nil
	}
	b := make([]byte, len(s)+1)
	copy(b, s)
	return unsafe.Pointer(&b[0]), b
}

// foreignPtr перетворює адресу памʼяті поза купою Go (DLL, VirtualAlloc) на вказівник.
func foreignPtr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

// goStr читає NUL-завершений C-рядок за адресою p.
//
//go:nocheckptr
func goStr(p uintptr) string {
	if p == 0 {
		return ""
	}
	const maxReadBytes = 1 << 26
	b := make([]byte, 0, 256)
	defer func() { _ = recover() }()
	for i := 0; i < maxReadBytes; i++ {
		c := *(*byte)(foreignPtr(p + uintptr(i)))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
	return string(b)
}
