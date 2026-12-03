//go:build !windows

package neterr

import (
	"errors"
	"syscall"
)

// isConnRefused перевіряє, що віддалений вузол відхилив TCP-з'єднання.
func isConnRefused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED)
}
