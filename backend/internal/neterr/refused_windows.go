package neterr

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// isConnRefused перевіряє, що віддалений вузол відхилив TCP-з'єднання.
func isConnRefused(err error) bool {
	return errors.Is(err, windows.WSAECONNREFUSED) || errors.Is(err, syscall.ECONNREFUSED)
}
