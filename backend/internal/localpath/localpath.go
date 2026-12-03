// Package localpath перевіряє шляхи, що приходять з інтерфейсу: лише звичайні абсолютні шляхи на цьому комп'ютері.
package localpath

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrNotLocal — шлях мережевий, пристроєвий або відносний.
var ErrNotLocal = errors.New("дозволено лише шлях на цьому комп'ютері")

// Check відкидає мережеві теки (\\server\share, //server), пристроєві шляхи (\\?\, \\.\) і відносні шляхи.
// На Windows шлях має починатися з літери диска. Порожній шлях дозволено: його значення вирішує сам метод.
func Check(p string) error {
	if p == "" {
		return nil
	}
	if strings.ContainsRune(p, 0) || strings.HasPrefix(strings.ReplaceAll(p, "\\", "/"), "//") {
		return ErrNotLocal
	}
	if !filepath.IsAbs(p) {
		return ErrNotLocal
	}
	return nil
}
