// Package fetch завантажує один файл по HTTP: з повторами, через .part-файл і з перевіркою хешу.
package fetch

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	attempts      = 3
	userAgent     = "shaurma-team/shaurma-launcher/2.0 (+https://github.com/B23101/Shaurma-Launcher)"
	progressEvery = 256 * 1024
)

// ErrHashMismatch: завантажений файл не збігається з очікуваним хешем.
var ErrHashMismatch = errors.New("файл пошкоджено: хеш не збігається")

// Options — налаштування завантаження. Нульове значення — звичайне завантаження з повторами.
type Options struct {
	// Header додається до кожного запиту (наприклад, API-ключ).
	Header http.Header
	// Timeout обмежує одну спробу; якщо нуль — 5 хвилин.
	Timeout time.Duration
	// Resume продовжує перерване завантаження з dest+".part".
	Resume bool
	// KeepExisting: якщо dest уже є й не порожній, нічого не завантажувати.
	KeepExisting bool
	// SHA1 — очікуваний хеш (hex); файл з іншим хешем відкидається.
	SHA1 string
	// Progress отримує кількість записаних байтів і загальний розмір (-1, якщо невідомий).
	Progress func(done, total int64)
}

// File завантажує url у dest. dest замінюється лише після того, як файл прийшов повністю.
func File(ctx context.Context, url, dest string, opt Options) error {
	if opt.KeepExisting {
		if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	timeout := opt.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	client := &http.Client{Timeout: timeout}
	part := dest + ".part"
	if !opt.Resume {
		_ = os.Remove(part)
	}

	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			if err = sleep(ctx, time.Duration(attempt)*500*time.Millisecond); err != nil {
				break
			}
		}
		var retry bool
		retry, err = once(ctx, client, url, part, opt)
		if err == nil || !retry || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		if !opt.Resume {
			_ = os.Remove(part)
		}
		return err
	}
	if opt.SHA1 != "" {
		if err := checkSHA1(part, opt.SHA1); err != nil {
			_ = os.Remove(part)
			return err
		}
	}
	return os.Rename(part, dest)
}

// FirstOf пробує посилання по черзі й зупиняється на першому вдалому.
func FirstOf(ctx context.Context, urls []string, dest string, opt Options) error {
	last := errors.New("у файла немає жодного посилання на завантаження")
	for _, u := range urls {
		if err := File(ctx, u, dest, opt); err != nil {
			if errors.Is(err, ErrHashMismatch) || ctx.Err() != nil {
				return err
			}
			last = err
			continue
		}
		return nil
	}
	return last
}

// once робить одну спробу й каже, чи варто повторити при помилці.
func once(ctx context.Context, client *http.Client, url, part string, opt Options) (retry bool, err error) {
	var resumeFrom int64
	if opt.Resume {
		if fi, err := os.Stat(part); err == nil {
			resumeFrom = fi.Size()
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range opt.Header {
		req.Header[k] = v
	}
	if resumeFrom > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
	}
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return true, fmt.Errorf("HTTP %d", resp.StatusCode)
	case resp.StatusCode == http.StatusOK:
		resumeFrom = 0
	case resp.StatusCode == http.StatusPartialContent && resumeFrom > 0:
	default:
		return false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resumeFrom == 0 {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return false, err
	}
	total := resp.ContentLength
	if total > 0 {
		total += resumeFrom
	}
	w := &progressWriter{done: resumeFrom, total: total, report: opt.Progress}
	w.emit()
	_, copyErr := io.Copy(io.MultiWriter(out, w), resp.Body)
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return true, copyErr
	}
	w.emit()
	return false, nil
}

type progressWriter struct {
	done, total, lastReport int64
	report                  func(done, total int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.done += int64(len(p))
	if w.done-w.lastReport >= progressEvery {
		w.emit()
	}
	return len(p), nil
}

func (w *progressWriter) emit() {
	if w.report != nil {
		w.lastReport = w.done
		w.report(w.done, w.total)
	}
}

func checkSHA1(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var h hash.Hash = sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		return ErrHashMismatch
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
