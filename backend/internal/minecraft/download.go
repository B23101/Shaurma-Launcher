package minecraft

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/neterr"
)

const (
	fileWorkers = 8
	// maxStalledAttempts — спроби поспіль, які не принесли жодного байта.
	maxStalledAttempts = 4
	// maxFileAttempts — стеля для файлу, який щоразу обривається, але докачується.
	maxFileAttempts = 20
)

// stallTimeout — скільки чекати на нові дані, перш ніж вважати з'єднання завислим; retryPause — пауза між спробами.
var (
	stallTimeout = 30 * time.Second
	retryPause   = func(attempt int) time.Duration { return neterr.Backoff(attempt, 5*time.Second) }
)

var errStalled = errors.New("сервер перестав надсилати дані")

type httpStatusError struct{ code int }

func (e *httpStatusError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

type sha1MismatchError struct{ want, got string }

func (e *sha1MismatchError) Error() string {
	return fmt.Sprintf("sha1 mismatch: очікував %s, отримав %s", e.want, e.got)
}

// fileTask — один файл гри для паралельного завантаження.
type fileTask struct {
	label, url, dest, sha1 string
}

// downloadAll качає файли паралельно. failFast зупиняє решту після першої помилки.
// Повертає помилки окремих файлів; другий результат — лише скасування.
func (inst *Installer) downloadAll(tasks []fileTask, failFast bool, progress func(done, total int)) ([]error, error) {
	if len(tasks) == 0 {
		return nil, nil
	}
	var (
		mu     sync.Mutex
		failed []error
		done   int
		wg     sync.WaitGroup
	)
	queue := make(chan fileTask, len(tasks))
	for _, t := range tasks {
		queue <- t
	}
	close(queue)
	stop := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return inst.IsCancelRequested() || (failFast && len(failed) > 0)
	}
	for i := 0; i < min(fileWorkers, len(tasks)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer crashguard.Recover("minecraft.downloadAll")
			for t := range queue {
				if stop() {
					return
				}
				err := inst.downloadFile(t.url, t.dest, t.sha1)
				mu.Lock()
				if err != nil {
					if !errors.Is(err, ErrInstallCancelled) {
						failed = append(failed, fmt.Errorf("%s: %w", t.label, err))
					}
				} else {
					done++
					if progress != nil {
						progress(done, len(tasks))
					}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if inst.IsCancelRequested() {
		return nil, ErrInstallCancelled
	}
	return failed, nil
}

// downloadFile завантажує файл через dest+".part": повторює збої мережі, докачує з місця обриву й звіряє SHA-1.
// opts: func(done, total int64) — прогрес, string — очікуваний SHA-1.
func (inst *Installer) downloadFile(url, dest string, opts ...interface{}) error {
	var report func(done, total int64)
	want := ""
	for _, o := range opts {
		switch v := o.(type) {
		case func(done, total int64):
			report = v
		case string:
			want = strings.ToLower(strings.TrimSpace(v))
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	var err error
	stalled := 0
	for attempt := 0; attempt < maxFileAttempts; attempt++ {
		if inst.IsCancelRequested() {
			return ErrInstallCancelled
		}
		if attempt > 0 && !inst.pause(retryPause(stalled)) {
			return ErrInstallCancelled
		}
		before := partSize(tmp)
		err = inst.downloadOnce(url, tmp, want, report)
		if err == nil {
			return os.Rename(tmp, dest)
		}
		if errors.Is(err, ErrInstallCancelled) {
			return err
		}
		if !retryableDownload(err) {
			break
		}
		if partSize(tmp) > before {
			stalled = 0
		} else if stalled++; stalled >= maxStalledAttempts {
			break
		}
	}
	// Перервану частину лишаємо: наступний запуск продовжить із цього місця.
	if !retryableDownload(err) {
		_ = os.Remove(tmp)
	}
	return err
}

func partSize(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.Size()
	}
	return 0
}

func retryableDownload(err error) bool {
	var hs *httpStatusError
	if errors.As(err, &hs) {
		return neterr.TransientStatus(hs.code) || hs.code == http.StatusRequestedRangeNotSatisfiable
	}
	var sm *sha1MismatchError
	return errors.As(err, &sm) || errors.Is(err, errStalled) || neterr.Transient(err)
}

// pause чекає d; false — встановлення скасовано.
func (inst *Installer) pause(d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); {
		if inst.IsCancelRequested() {
			return false
		}
		time.Sleep(min(50*time.Millisecond, time.Until(end)+time.Millisecond))
	}
	return !inst.IsCancelRequested()
}

func (inst *Installer) downloadOnce(url, tmp, want string, report func(done, total int64)) error {
	resumeFrom := partSize(tmp)
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	// Сторож замість загального тайм-ауту: повільний, але живий канал має право качати скільки треба.
	watchdog := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer watchdog.Stop()
	fail := func(err error) error {
		if errors.Is(context.Cause(ctx), errStalled) {
			return errStalled
		}
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if resumeFrom > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
	}
	client := &http.Client{Transport: inst.client.Transport}
	resp, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		resumeFrom = 0
	case http.StatusPartialContent:
	case http.StatusRequestedRangeNotSatisfiable:
		// .part уже повний або від іншого файлу — безпечніше почати спочатку.
		_ = os.Remove(tmp)
		return &httpStatusError{resp.StatusCode}
	default:
		return &httpStatusError{resp.StatusCode}
	}

	flags := os.O_CREATE | os.O_RDWR
	if resumeFrom == 0 {
		flags |= os.O_TRUNC
	}
	out, err := os.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	h := sha1.New()
	if resumeFrom > 0 {
		if _, err := io.CopyN(h, out, resumeFrom); err != nil {
			return err
		}
	}

	total := resp.ContentLength
	if total > 0 {
		total += resumeFrom
	}
	done := resumeFrom
	buf := make([]byte, 64*1024)
	for {
		if inst.IsCancelRequested() {
			return ErrInstallCancelled
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(stallTimeout)
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if report != nil {
				report(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fail(rerr)
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if want != "" {
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			_ = os.Remove(tmp)
			return &sha1MismatchError{want, got}
		}
	}
	return nil
}
