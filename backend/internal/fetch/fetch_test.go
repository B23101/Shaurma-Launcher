package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestFileRetriesAndChecksHash(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a", "f.jar")
	var lastDone int64
	err := File(context.Background(), srv.URL, dest, Options{
		SHA1:     "aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d",
		Progress: func(done, _ int64) { lastDone = done },
	})
	if err != nil || hits.Load() != 2 || lastDone != 5 {
		t.Fatalf("err=%v hits=%d done=%d", err, hits.Load(), lastDone)
	}
	if b, _ := os.ReadFile(dest); string(b) != "hello" {
		t.Fatal(string(b))
	}
}

func TestFileRejectsWrongHashAndKeepsOldFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("evil")) }))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "f.jar")
	_ = os.WriteFile(dest, []byte("old"), 0o644)
	err := FirstOf(context.Background(), []string{srv.URL, srv.URL}, dest, Options{SHA1: "aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d"})
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "old" {
		t.Fatal("old file replaced")
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("part left")
	}
}

func TestFileNotFoundIsNotRetried(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(404) }))
	defer srv.Close()
	if err := File(context.Background(), srv.URL, filepath.Join(t.TempDir(), "f"), Options{}); err == nil || hits.Load() != 1 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
}
