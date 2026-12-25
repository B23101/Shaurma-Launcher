package custompack

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// helperServer — test HTTP server serving `content`; supports Range (206) for resume testing.
type helperServer struct {
	srv     *httptest.Server
	reqs    atomic.Int64
	stall   chan struct{}
	mu      sync.Mutex
	doStall bool
	started bool
}

func newHelperServer(content []byte, stallFirst bool) *helperServer {
	h := &helperServer{doStall: stallFirst, stall: make(chan struct{})}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.reqs.Add(1)
		if r.Header.Get("Range") == "" {
			h.mu.Lock()
			first := !h.started
			h.started = true
			stall := h.doStall && first
			h.mu.Unlock()
			if stall {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.WriteHeader(http.StatusOK)
				w.Write(content[:len(content)/2])
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				<-h.stall
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			w.Write(content)
			return
		}
		rangeVal := r.Header.Get("Range")
		parts := strings.Split(strings.TrimPrefix(rangeVal, "bytes="), "-")
		start, _ := strconv.ParseInt(parts[0], 10, 64)
		if start >= int64(len(content)) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Range", "bytes "+parts[0]+"-"+strconv.FormatInt(int64(len(content))-1, 10)+"/"+strconv.FormatInt(int64(len(content)), 10))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(content[start:])
	}))
	return h
}

func TestDownloadOneFileStalledConnectionRecovers(t *testing.T) {
	content := bytes.Repeat([]byte("0123456789abcdef"), 2048)
	srv := newHelperServer(content, true)
	defer srv.srv.Close()
	defer close(srv.stall)

	oldTimeout := downloadStallTimeout
	downloadStallTimeout = 150 * time.Millisecond
	t.Cleanup(func() { downloadStallTimeout = oldTimeout })

	dir := t.TempDir()
	task := importTask{relPath: "mods/stalled.jar", url: srv.srv.URL}
	client := &http.Client{Timeout: 10 * time.Second}

	var downloaded int64
	_, err := downloadOneFile(context.Background(), client, task, dir, func(delta int64) {
		downloaded += delta
	})
	if err != nil {
		t.Fatalf("stalled download must recover via retry, got: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "mods", "stalled.jar"))
	if err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("final content mismatch: got %d bytes, want %d", len(got), len(content))
	}
	if n := srv.reqs.Load(); n < 2 {
		t.Fatalf("expected ≥2 HTTP requests (full + resume), got %d", n)
	}
	if downloaded <= 0 {
		t.Fatal("expected progress bytes reported via onBytes")
	}
}

func TestDownloadOneFileExhaustsRetries(t *testing.T) {
	var reqs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	oldAttempts := downloadMaxAttempts
	downloadMaxAttempts = 2
	t.Cleanup(func() { downloadMaxAttempts = oldAttempts })

	dir := t.TempDir()
	task := importTask{relPath: "mods/broken.jar", url: srv.URL}
	_, err := downloadOneFile(context.Background(), &http.Client{Timeout: 10 * time.Second}, task, dir, nil)
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if !strings.Contains(err.Error(), "спроби") {
		t.Fatalf("error should mention exhausted attempts, got: %v", err)
	}
	if reqs.Load() != 2 {
		t.Fatalf("expected exactly %d requests (2 attempts), got %d", downloadMaxAttempts, reqs.Load())
	}
}

// TestDownloadOneFileRetriesOn429 — сервер віддає 429 (rate limit) на першу спробу, потім успішно.
func TestDownloadOneFileRetriesOn429(t *testing.T) {
	content := []byte("rate-limited then served")
	var reqs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reqs.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write(content)
	}))
	defer srv.Close()

	oldAttempts := downloadMaxAttempts
	downloadMaxAttempts = 3
	t.Cleanup(func() { downloadMaxAttempts = oldAttempts })

	dir := t.TempDir()
	task := importTask{relPath: "mods/rl.jar", url: srv.URL}
	_, err := downloadOneFile(context.Background(), &http.Client{Timeout: 10 * time.Second}, task, dir, nil)
	if err != nil {
		t.Fatalf("429 should be retried and succeed, got: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "mods", "rl.jar"))
	if string(got) != string(content) {
		t.Fatalf("content mismatch: %q", got)
	}
	if reqs.Load() != 2 {
		t.Fatalf("expected 2 requests (429 + success), got %d", reqs.Load())
	}
}

func TestDownloadOneFileFatalOn404(t *testing.T) {
	var reqs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	oldAttempts := downloadMaxAttempts
	downloadMaxAttempts = 3
	t.Cleanup(func() { downloadMaxAttempts = oldAttempts })

	dir := t.TempDir()
	task := importTask{relPath: "mods/missing.jar", url: srv.URL}
	_, err := downloadOneFile(context.Background(), &http.Client{Timeout: 10 * time.Second}, task, dir, nil)
	if err == nil {
		t.Fatal("expected error on 404")
	}
	if reqs.Load() != 1 {
		t.Fatalf("404 must be fatal (no retries), got %d requests", reqs.Load())
	}
}

// TestDownloadOneFile416CompletePartSkipsRedownload: повний .part-файл не качається знову, якщо сервер відповів 416.
func TestDownloadOneFile416CompletePartSkipsRedownload(t *testing.T) {
	content := bytes.Repeat([]byte("0123456789abcdef"), 512)
	var fullReqs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			fullReqs.Add(1)
			w.WriteHeader(http.StatusOK)
			w.Write(content)
			return
		}
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "mods", "full.jar")
	os.MkdirAll(filepath.Dir(dest), 0755)
	if err := os.WriteFile(dest+".part", content, 0644); err != nil {
		t.Fatal(err)
	}

	task := importTask{relPath: "mods/full.jar", url: srv.URL, sha1: sha1Hex(content)}
	_, err := downloadOneFile(context.Background(), &http.Client{Timeout: 10 * time.Second}, task, dir, nil)
	if err != nil {
		t.Fatalf("416 with complete .part should succeed via SHA1 verify+rename: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, content) {
		t.Fatalf("content mismatch: %d bytes", len(got))
	}
	if fullReqs.Load() != 0 {
		t.Fatalf("expected 0 full re-downloads (416 + verified .part), got %d", fullReqs.Load())
	}
}

func TestStallReaderWrapsProgress(t *testing.T) {
	content := bytes.Repeat([]byte("x"), 65536)
	var counted int64
	pr := &progressReader{r: io.NopCloser(bytes.NewReader(content)), onBytes: func(n int64) { counted += n }}
	sr := newStallReader(context.Background(), pr, time.Hour)
	defer sr.Close()
	written, err := io.Copy(io.Discard, sr)
	if err != nil {
		t.Fatalf("copy through stallReader failed: %v", err)
	}
	if written != int64(len(content)) || counted != int64(len(content)) {
		t.Fatalf("bytes lost through stallReader: written=%d counted=%d want=%d", written, counted, len(content))
	}
}

func TestStallReaderCancelUnblocksImmediately(t *testing.T) {
	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	sr := newStallReader(ctx, pr, time.Hour)
	defer sr.Close()

	errCh := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, sr)
		errCh <- err
	}()

	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("io.Copy should return an error after cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not unblock the stalled read within 2s")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancel took %v — має бути миттєвим", elapsed)
	}
	pw.Close()
}
