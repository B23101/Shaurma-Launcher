// Package fsutil — дрібні спільні операції з файлами.
package fsutil

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"strings"
)

// HashFile рахує хеш вмісту файлу і повертає його у hex.
func HashFile(path string, h hash.Hash) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SHA1File повертає SHA-1 файлу у hex.
func SHA1File(path string) (string, error) { return HashFile(path, sha1.New()) }

// SHA256File повертає SHA-256 файлу у hex.
func SHA256File(path string) (string, error) { return HashFile(path, sha256.New()) }

// FileMatches перевіряє, що хеш файлу дорівнює want (без урахування регістру).
func FileMatches(path, want string, h hash.Hash) bool {
	got, err := HashFile(path, h)
	return err == nil && strings.EqualFold(got, want)
}
