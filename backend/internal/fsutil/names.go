package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidateFileName обрізає пробіли й відкидає назви, які Windows не дозволяє.
func ValidateFileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("порожня назва")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("неприпустима назва")
	}
	if strings.ContainsAny(name, `<>:\"/\\|?*`) || strings.IndexByte(name, 0) >= 0 {
		return "", fmt.Errorf("назва містить неприпустимі символи: < > : \" / \\ | ? *")
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", fmt.Errorf("назва не може закінчуватись крапкою або пробілом")
	}
	base := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	for _, r := range []string{"CON", "PRN", "AUX", "NUL"} {
		if base == r {
			return "", fmt.Errorf("назва зарезервована системою Windows")
		}
	}
	for i := 1; i <= 9; i++ {
		if base == fmt.Sprintf("COM%d", i) || base == fmt.Sprintf("LPT%d", i) {
			return "", fmt.Errorf("назва зарезервована системою Windows")
		}
	}
	return name, nil
}

// NameExistsIn каже, чи є в теці файл з такою назвою (без урахування регістру).
func NameExistsIn(dir, name string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return true
		}
	}
	return false
}
