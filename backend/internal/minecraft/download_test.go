package minecraft

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fastRetries(t *testing.T) {
	old, oldStall := retryPause, stallTimeout
	retryPause = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { retryPause, stallTimeout = old, oldStall })
}

func sha1Hex(b []byte) string { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }

func TestDownloadRetriesServerErrors(t *testing.T) {
	fastRetries(t)
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) < 3 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer ts.Close()
	dest := filepath.Join(t.TempDir(), "a.jar")
	if err := NewInstaller(t.TempDir()).downloadFile(ts.URL, dest, sha1Hex([]byte("ok"))); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadResumesAfterBreak(t *testing.T) {
	fastRetries(t)
	data := []byte(strings.Repeat("0123456789", 20000))
	var ranges atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from := 0
		if rg := r.Header.Get("Range"); rg != "" {
			ranges.Add(1)
			fmt.Sscanf(rg, "bytes=%d-", &from)
			w.Header().Set("Content-Length", fmt.Sprint(len(data)-from))
			w.WriteHeader(206)
		} else {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		}
		w.Write(data[from:min(from+70000, len(data))]) // менше за Content-Length → обрив
	}))
	defer ts.Close()
	dest := filepath.Join(t.TempDir(), "a.jar")
	if err := NewInstaller(t.TempDir()).downloadFile(ts.URL, dest, sha1Hex(data)); err != nil {
		t.Fatal(err)
	}
	if ranges.Load() == 0 {
		t.Fatal("докачування не використано")
	}
	if got, _ := os.ReadFile(dest); string(got) != string(data) {
		t.Fatal("файл зібрано неправильно")
	}
}

func TestDownloadDetectsStall(t *testing.T) {
	fastRetries(t)
	stallTimeout = 50 * time.Millisecond
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer ts.Close()
	err := NewInstaller(t.TempDir()).downloadFile(ts.URL, filepath.Join(t.TempDir(), "a"))
	if !errors.Is(err, errStalled) {
		t.Fatalf("очікував errStalled, отримав %v", err)
	}
}

func TestDownloadDoesNotRetryNotFound(t *testing.T) {
	fastRetries(t)
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(404) }))
	defer ts.Close()
	if err := NewInstaller(t.TempDir()).downloadFile(ts.URL, filepath.Join(t.TempDir(), "a")); err == nil || hits.Load() != 1 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
}

func TestLibrariesDownloadInParallelAndFailFast(t *testing.T) {
	fastRetries(t)
	var now, peak atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		now.Add(-1)
		if strings.Contains(r.URL.Path, "bad") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("lib"))
	}))
	defer ts.Close()
	inst := NewInstaller(t.TempDir())
	v := &VersionJSON{}
	for i := 0; i < 16; i++ {
		var l LibraryJSON
		l.Name = fmt.Sprintf("a:b%d:1", i)
		l.Downloads.Artifact = Artifact{Path: fmt.Sprintf("a/b%d.jar", i), URL: fmt.Sprintf("%s/%d", ts.URL, i), Sha1: sha1Hex([]byte("lib"))}
		v.Libraries = append(v.Libraries, l)
	}
	if err := inst.ensureLibraries(v); err != nil {
		t.Fatal(err)
	}
	if peak.Load() < 2 {
		t.Fatal("бібліотеки качаються по одній")
	}
	var l LibraryJSON
	l.Name = "a:bad:1"
	l.Downloads.Artifact = Artifact{Path: "a/bad.jar", URL: ts.URL + "/bad"}
	v.Libraries = append(v.Libraries, l)
	if err := inst.ensureLibraries(v); err == nil || !strings.Contains(err.Error(), "a:bad:1") {
		t.Fatalf("помилка бібліотеки загубилася: %v", err)
	}
}

func TestAssetsErrorTolerance(t *testing.T) {
	if !(&AssetsError{Missing: 5, Total: 100}).Tolerable() || (&AssetsError{Missing: 6, Total: 100}).Tolerable() {
		t.Fatal("поріг 5% порушено")
	}
}
