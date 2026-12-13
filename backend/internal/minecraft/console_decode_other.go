//go:build !windows

package minecraft

import "strings"

// decodeNativeConsole: поза Windows кодування виводу не відоме, тому лише прибираємо невалідні байти.
func decodeNativeConsole(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}
