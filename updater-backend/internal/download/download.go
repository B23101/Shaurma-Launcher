// Package download качає компоненти оновлення в тимчасову теку і повертає готові файли для install.Apply.
package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shrm-updater-backend/internal/manifest"
	"shrm-updater-backend/internal/neterr"
)

// Progress — колбек прогресу завантаження.
type Progress struct {
	FileIndex  int
	FileTotal  int
	FileName   string
	BytesDone  int64
	BytesTotal int64

	TotalBytesDone  int64
	TotalBytesTotal int64
}

type ProgressFunc func(Progress)

const (
	maxRetries    = 3
	retryBaseWait = 2 * time.Second

	maxConcurrent = 4

	downloadTimeout = 10 * time.Minute
)

// DownloadedComponent — компонент, готовий до встановлення.
type DownloadedComponent struct {
	manifest.Component
	TempPath string
}

// Download качає всі components у tmpDir паралельно (до maxConcurrent файлів одночасно) з ретраями.
func Download(ctx context.Context, baseURL, token, tmpDir string, components []manifest.Component, lang string, onProgress ProgressFunc) ([]DownloadedComponent, error) {
	return DownloadWith(ctx, baseURL, token, tmpDir, components, lang, onProgress, nil)
}

// DownloadWith — те саме, але з білим списком хостів редиректу.
func DownloadWith(ctx context.Context, baseURL, token, tmpDir string, components []manifest.Component, lang string, onProgress ProgressFunc, allowRedirect func(host string) bool) ([]DownloadedComponent, error) {
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		if lang == "en" {
			return nil, fmt.Errorf("creating temp dir: %w", err)
		}
		return nil, fmt.Errorf("створення тимчасової теки: %w", err)
	}

	var totalBytes int64
	for _, c := range components {
		totalBytes += c.Size
	}

	var mu sync.Mutex
	results := make([]DownloadedComponent, 0, len(components))
	var firstErr error
	var doneBytes int64

	var lastReport time.Time
	reportLocked := func(force bool) {
		if onProgress == nil {
			return
		}
		if !force && time.Since(lastReport) < 33*time.Millisecond {
			return
		}
		lastReport = time.Now()
		onProgress(Progress{
			TotalBytesDone:  doneBytes,
			TotalBytesTotal: totalBytes,
		})
	}

	client := &http.Client{
		Timeout: downloadTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("редирект на небезпечну схему %q відхилено", req.URL.Scheme)
			}
			if len(via) >= 5 {
				return fmt.Errorf("забагато редиректів")
			}
			if allowRedirect != nil && !allowRedirect(req.URL.Hostname()) {
				return fmt.Errorf("редирект на недозволений хост %q відхилено", req.URL.Hostname())
			}
			if req.URL.Host != via[0].URL.Host {
				req.Header.Del("X-Shaurma-Token")
			}
			return nil
		},
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrent)

	for i, c := range components {
		select {
		case <-ctx.Done():
			mu.Lock()
			firstErr = ctx.Err()
			mu.Unlock()
			wg.Wait()
			return results, ctx.Err()
		default:
		}

		sem <- struct{}{}
		wg.Add(1)
		go func(i int, c manifest.Component) {
			defer wg.Done()
			defer func() { <-sem }()

			tempPath := filepath.Join(tmpDir, fmt.Sprintf("%d-%s", i, filepath.Base(c.Path)))

			var lastErr error
			ok := false
			var fileDone int64
			for attempt := 1; attempt <= maxRetries; attempt++ {
				if fileDone > 0 {
					mu.Lock()
					doneBytes -= fileDone
					fileDone = 0
					reportLocked(false)
					mu.Unlock()
				}
				if err := downloadOne(ctx, client, baseURL, token, c, tempPath, i, len(components), func(p Progress) {
					delta := p.BytesDone - fileDone
					if delta <= 0 {
						return
					}
					mu.Lock()
					fileDone += delta
					doneBytes += delta
					reportLocked(false)
					mu.Unlock()
				}); err != nil {
					lastErr = err
					if errors.Is(err, context.DeadlineExceeded) ||
						strings.Contains(err.Error(), "Timeout") || strings.Contains(err.Error(), "timed out") {
						mu.Lock()
						if firstErr == nil {
							firstErr = fmt.Errorf("%s: %w", c.Path, err)
						}
						mu.Unlock()
						return
					}
					select {
					case <-ctx.Done():
						mu.Lock()
						if firstErr == nil {
							firstErr = ctx.Err()
						}
						mu.Unlock()
						return
					case <-time.After(retryBaseWait * time.Duration(attempt)):
					}
					continue
				}
				ok = true
				break
			}
			if !ok {
				mu.Lock()
				defer mu.Unlock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", c.Path, lastErr)
				}
				return
			}

			mu.Lock()
			results = append(results, DownloadedComponent{Component: c, TempPath: tempPath})
			reportLocked(true)
			mu.Unlock()
		}(i, c)
	}
	wg.Wait()

	mu.Lock()
	reportLocked(true)
	mu.Unlock()

	if firstErr != nil {
		return results, firstErr
	}
	return results, nil
}

// downloadOne качає один файл.
func downloadOne(ctx context.Context, client *http.Client, baseURL, token string, c manifest.Component, tempPath string, index, total int, onProgress ProgressFunc) error {
	url := baseURL + c.URL
	if u, perr := neturl.Parse(url); perr != nil || u.Scheme != "https" {
		return fmt.Errorf("відхилено небезпечну адресу завантаження (потрібен https)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/updater")
	if token != "" {
		req.Header.Set("X-Shaurma-Token", token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return neterr.FriendlyPlain(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, url)
	}

	partPath := tempPath + ".part"
	out, err := os.Create(partPath)
	if err != nil {
		return err
	}
	fail := func(e error) error {
		out.Close()
		os.Remove(partPath)
		return e
	}

	var bytesDone int64
	total64 := c.Size
	if resp.ContentLength > 0 {
		total64 = resp.ContentLength
	}

	h := sha256.New()
	maxBytes := int64(-1)
	if c.Size > 0 {
		maxBytes = c.Size
	}

	buf := make([]byte, 256*1024)
	for {
		select {
		case <-ctx.Done():
			return fail(ctx.Err())
		default:
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if maxBytes >= 0 && bytesDone+int64(n) > maxBytes {
				return fail(fmt.Errorf("%s: %w", c.Path, ErrIntegrity))
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fail(werr)
			}
			h.Write(buf[:n])
			bytesDone += int64(n)
			if onProgress != nil {
				onProgress(Progress{
					FileIndex:  index,
					FileTotal:  total,
					FileName:   c.Path,
					BytesDone:  bytesDone,
					BytesTotal: total64,
				})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fail(readErr)
		}
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(partPath)
		return err
	}

	if err := verifyIntegrity(c, bytesDone, hex.EncodeToString(h.Sum(nil))); err != nil {
		logSHAWarning(err.Error())
		os.Remove(partPath)
		return err
	}

	if err := renameWithRetry(ctx, partPath, tempPath); err != nil {
		os.Remove(partPath)
		return err
	}
	return nil
}

// ErrIntegrity — файл не пройшов перевірку розміру/SHA-256 з маніфесту.
var ErrIntegrity = errors.New("перевірка цілісності не пройдена (файл підмінено або пошкоджено)")

// verifyIntegrity звіряє фактичні розмір і SHA-256 з очікуваними в маніфесті.
func verifyIntegrity(c manifest.Component, gotSize int64, gotHash string) error {
	if c.SHA256 == "" {
		return fmt.Errorf("%s: у маніфесті немає sha256: %w", c.Path, ErrIntegrity)
	}
	if c.Size > 0 && gotSize != c.Size {
		return fmt.Errorf("%s: розмір %d замість %d: %w", c.Path, gotSize, c.Size, ErrIntegrity)
	}
	if !strings.EqualFold(gotHash, c.SHA256) {
		return fmt.Errorf("%s: sha256 %s замість %s: %w", c.Path, gotHash, c.SHA256, ErrIntegrity)
	}
	return nil
}

// VerifyFile — повторна перевірка файлу безпосередньо перед встановленням.
func VerifyFile(c manifest.Component, path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	got, err := fileSHA256(path)
	if err != nil {
		return err
	}
	return verifyIntegrity(c, fi.Size(), got)
}

// renameWithRetry — os.Rename з очікуванням, поки файл звільниться.
func renameWithRetry(ctx context.Context, src, dst string) error {
	var last error
	for i := 0; i < 20; i++ {
		_ = os.Remove(dst)
		if last = os.Rename(src, dst); last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return last
}

// shaWarningsLogPath — шлях до логу м'яких sha-попереджень.
func shaWarningsLogPath() string {
	if exe, err := os.Executable(); err == nil {
		if dir := filepath.Dir(exe); dir != "" {
			if f, err := os.OpenFile(filepath.Join(dir, "update-sha-warnings.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				f.Close()
				return filepath.Join(dir, "update-sha-warnings.log")
			}
		}
	}
	return filepath.Join(os.TempDir(), "shrm-update-sha-warnings.log")
}

// logSHAWarning дописує рядок у лог м'яких sha-попереджень (створюється при потребі).
func logSHAWarning(msg string) {
	line := time.Now().Format("2006-01-02 15:04:05") + " " + msg + "\n"
	path := shaWarningsLogPath()
	if fi, err := os.Stat(path); err == nil && fi.Size() > 512*1024 {
		if data, rerr := os.ReadFile(path); rerr == nil {
			keep := len(data) - 256*1024
			if keep < 0 {
				keep = 0
			}
			start := keep
			if keep > 0 {
				if nl := strings.IndexByte(string(data[keep:]), '\n'); nl >= 0 {
					start = keep + nl + 1
				}
			}
			_ = os.WriteFile(path, data[start:], 0o644)
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// fileSHA256 — sha256 (hex) вмісту файлу для м'якої перевірки.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
