//go:build !windows

package minecraft

// argFileNativeBytes: поза Windows java читає @argfile в кодуванні локалі, яка зазвичай UTF-8.
func argFileNativeBytes(s string) ([]byte, bool) {
	return []byte(s), true
}
