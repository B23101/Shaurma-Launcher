package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shrm-updater-backend/internal/manifest"
)

func component(data []byte) manifest.Component {
	sum := sha256.Sum256(data)
	return manifest.Component{Path: "a.bin", URL: "/a.bin", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// fetchOnce качає компонент із тестового сервера.
func fetchOnce(t *testing.T, srv *httptest.Server, c manifest.Component, dir string) error {
	t.Helper()
	return downloadOne(context.Background(), srv.Client(), srv.URL, "", c, filepath.Join(dir, c.CacheName()), 0, 1, nil)
}

func TestDownloadResumesPart(t *testing.T) {
	data := bytes.Repeat([]byte("shaurma!"), 4096)
	c := component(data)
	var ranges []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "a.bin", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	dir := t.TempDir()
	part := filepath.Join(dir, c.CacheName()+".part")

	if err := os.WriteFile(part, data[:1000], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := fetchOnce(t, srv, c, dir); err != nil {
		t.Fatal(err)
	}
	if ranges[0] != "bytes=1000-" {
		t.Fatalf("очікувалось докачування: %q", ranges)
	}
	if err := VerifyFile(c, filepath.Join(dir, c.CacheName())); err != nil {
		t.Fatal(err)
	}

	// Пошкоджена частина: перша спроба відкидає її, друга качає файл із початку.
	os.Remove(filepath.Join(dir, c.CacheName()))
	os.WriteFile(part, []byte("garbage"), 0o644)
	if err := fetchOnce(t, srv, c, dir); err == nil || strings.Contains(err.Error(), ErrIntegrity.Error()) {
		t.Fatalf("очікувалась помилка, яку можна повторити: %v", err)
	}
	if err := fetchOnce(t, srv, c, dir); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadUsesReadyFile(t *testing.T) {
	data := []byte("ready")
	c := component(data)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, c.CacheName()), data, 0o644); err != nil {
		t.Fatal(err)
	}
	var last Progress
	got, err := DownloadWith(context.Background(), "https://127.0.0.1:1", "", dir, []manifest.Component{c}, "en", func(p Progress) { last = p }, nil)
	if err != nil || len(got) != 1 || last.TotalBytesDone != c.Size {
		t.Fatalf("готовий файл не використано: %v %+v %+v", err, got, last)
	}
}
