package sync

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/creds"
	"shaurma-launcher-backend/internal/fsutil"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
)

const (
	stateSaveInterval = time.Second

	backoffBase = 400 * time.Millisecond
	backoffMax  = 8 * time.Second
)

// RunMode — як завершився/зупинився Run.
type RunMode string

const (
	ModeNone      RunMode = ""
	ModeRunning   RunMode = "running"
	ModePaused    RunMode = "paused"
	ModeCancelled RunMode = "cancelled"
	ModeComplete  RunMode = "complete"
	ModeError     RunMode = "error"
)

// SyncReport — підсумок однієї сесії Run: що саме лаунчер оновив/пропустив/ видалив на диску.
type SyncReport struct {
	UpdatedFiles   []string `json:"updatedFiles"`
	UpdatedFolders []string `json:"updatedFolders"`
	SkippedFolders []string `json:"skippedFolders"`
	RemovedFiles   []string `json:"removedFiles"`
}

func (r *Runner) logUpdatedFile(path string) {
	r.syncLogMu.Lock()
	r.syncLog.UpdatedFiles = append(r.syncLog.UpdatedFiles, path)
	r.syncLogMu.Unlock()
	launchlog.Info("Sync", "[%s] оновлено файл: %s", r.PackID, path)
}

func (r *Runner) logUpdatedFolder(path string) {
	r.syncLogMu.Lock()
	r.syncLog.UpdatedFolders = append(r.syncLog.UpdatedFolders, path)
	r.syncLogMu.Unlock()
	launchlog.Info("Sync", "[%s] оновлено теку: %s", r.PackID, path)
}

func (r *Runner) logSkippedFolder(path, reason string) {
	r.syncLogMu.Lock()
	r.syncLog.SkippedFolders = append(r.syncLog.SkippedFolders, path)
	r.syncLogMu.Unlock()
	launchlog.Info("Sync", "[%s] НЕ чіпаю теку (%s): %s", r.PackID, reason, path)
}

func (r *Runner) logRemovedFile(path string) {
	r.syncLogMu.Lock()
	r.syncLog.RemovedFiles = append(r.syncLog.RemovedFiles, path)
	r.syncLogMu.Unlock()
	launchlog.Info("Sync", "[%s] видалено осиротілий файл: %s", r.PackID, path)
}

// Report повертає копію накопиченого звіту цієї сесії.
func (r *Runner) Report() SyncReport {
	r.syncLogMu.Lock()
	defer r.syncLogMu.Unlock()
	return SyncReport{
		UpdatedFiles:   append([]string(nil), r.syncLog.UpdatedFiles...),
		UpdatedFolders: append([]string(nil), r.syncLog.UpdatedFolders...),
		SkippedFolders: append([]string(nil), r.syncLog.SkippedFolders...),
		RemovedFiles:   append([]string(nil), r.syncLog.RemovedFiles...),
	}
}

// ProgressReporter — узагальнений прогрес обох черг разом.
type ProgressReporter func(p RunnerProgress)

type RunnerProgress struct {
	PackID          string  `json:"packId"`
	PackName        string  `json:"packName"`
	Mode            RunMode `json:"mode"`
	FilesTotal      int     `json:"filesTotal"`
	FilesCompleted  int     `json:"filesCompleted"`
	BytesTotal      int64   `json:"bytesTotal"`
	BytesDownloaded int64   `json:"bytesDownloaded"`
	OverallPercent  int     `json:"overallPercent"`
	CurrentFile     string  `json:"currentFile"`
	SpeedBPS        float64 `json:"speedBps"`
	Stage           Stage   `json:"stage"`
	NoInternet      bool    `json:"noInternet"`
	Done            bool    `json:"done"`
	Error           error   `json:"-"`
	ErrorMsg        string  `json:"errorMsg,omitempty"`
}

// Submitter — інтерфейс над download.Engine.Submit.
type Submitter interface {
	Submit(fn func())
}

// Runner — двочерговий рушій однієї сесії синхронізації (одна збірка).
type Runner struct {
	PackID      string
	PackName    string
	InstallDir  string
	WorkerBase  string
	WorkerToken string
	Client      *http.Client
	Submitter   Submitter
	State       *InstallState
	StateStore  *StateStore
	MaxRetries  int
	OnProgress  ProgressReporter

	mu             sync.Mutex
	bytesTotal     int64
	bytesDone      int64
	filesTotal     int
	filesDone      int32
	currentFile    string
	lastNoInternet int32
	speedLastBytes int64
	speedLastCheck time.Time
	speedBPS       float64

	syncLogMu            sync.Mutex
	syncLog              SyncReport
	actuallyDownloaded   map[string]bool
	actuallyDownloadedMu sync.Mutex

	appliedEntries map[string]map[string]uint32
	listed         map[string]bool // файли, які маніфест віддає окремо, а не в архіві теки

	IsWhitelisted func(fileName string) bool

	KeepForeignMods bool

	lastStateSave time.Time

	pauseRequested  int32
	cancelRequested int32
	mode            RunMode
	partialPaths    map[string]bool
	partialPathsMu  sync.Mutex

	hashCacheMu sync.Mutex
	hashCache   *fileHashCache
}

// NewRunner створює Runner у стані ModeNone.
func NewRunner(packID, packName, installDir, workerBase, workerToken string,
	client *http.Client, submitter Submitter, state *InstallState, store *StateStore, maxRetries int,
	onProgress ProgressReporter) *Runner {
	return &Runner{
		PackID:       packID,
		PackName:     packName,
		InstallDir:   installDir,
		WorkerBase:   workerBase,
		WorkerToken:  workerToken,
		Client:       client,
		Submitter:    submitter,
		State:        state,
		StateStore:   store,
		MaxRetries:   maxRetries,
		OnProgress:   onProgress,
		mode:         ModeNone,
		partialPaths: map[string]bool{},
	}
}

// Pause запитує м'яку зупинку.
func (r *Runner) Pause() {
	atomic.StoreInt32(&r.pauseRequested, 1)
}

// Cancel запитує повне скасування.
func (r *Runner) Cancel() {
	atomic.StoreInt32(&r.cancelRequested, 1)
	atomic.StoreInt32(&r.pauseRequested, 1)
}

func (r *Runner) isPauseRequested() bool  { return atomic.LoadInt32(&r.pauseRequested) == 1 }
func (r *Runner) isCancelRequested() bool { return atomic.LoadInt32(&r.cancelRequested) == 1 }

// ErrPaused — Run повернула цю помилку.
var ErrPaused = fmt.Errorf("синхронізацію призупинено")

// ErrCancelled — Run повернула цю помилку, бо викликали Cancel().
var ErrCancelled = fmt.Errorf("синхронізацію скасовано")

func (r *Runner) trackPartial(path string) {
	r.partialPathsMu.Lock()
	r.partialPaths[path] = true
	r.partialPathsMu.Unlock()
}

// Run виконує повний цикл.
func (r *Runner) Run(ctx context.Context, manifest *PackManifest, maxConcurrentDownloads int) error {
	r.setMode(ModeRunning)

	defer r.FlushHashCache()

	r.setStage(StageManifestFetched)
	r.State.ManifestUpdatedAt = manifest.UpdatedAt
	r.State.ManifestContentHash = manifest.ContentHash
	r.StateStore.Save(r.State)

	r.listed = manifest.ListedPaths()
	r.adoptFirst(manifest)

	localMods := r.listLocalMods
	if r.KeepForeignMods {
		localMods = nil
	}
	plan := buildPlanWithModsAndWhitelist(manifest, r.State, r.localExists, r.localHashMatches, localMods, r.IsWhitelisted)

	for _, path := range plan.SkippedOnMissingFolders {
		r.logSkippedFolder(path, "on_missing/first_install_only — вже на диску")
	}

	r.mu.Lock()
	r.bytesTotal = plan.TotalBytes
	r.filesTotal = len(plan.HashModTasks) + len(plan.WorkerTasks) + len(plan.OnMissingTasks)
	r.mu.Unlock()

	if r.filesTotal == 0 {
		r.removeOrphans(plan.OrphansToRemove)
		r.setStage(StageComplete)
		r.StateStore.Save(r.State)
		r.setMode(ModeComplete)
		r.report(true, nil)
		return nil
	}

	r.setStage(StageDownloading)
	r.StateStore.Save(r.State)

	hashConc := max(1, maxConcurrentDownloads/2)
	workerConc := max(1, maxConcurrentDownloads-hashConc)

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	runQueue := func(tasks []Task, conc int) error {
		defer wg.Done()
		if len(tasks) == 0 {
			return nil
		}
		sem := make(chan struct{}, conc)
		var qWg sync.WaitGroup
		var firstErr error
		var errMu sync.Mutex

		for _, t := range tasks {
			if r.isPauseRequested() {
				break
			}
			select {
			case <-ctx.Done():
				qWg.Wait()
				return ctx.Err()
			default:
			}

			qWg.Add(1)
			sem <- struct{}{}
			task := t
			r.Submitter.Submit(func() {
				defer qWg.Done()
				defer func() { <-sem }()
				if r.isPauseRequested() {
					return
				}
				if err := r.downloadTask(ctx, task); err != nil {
					if err == errTaskPaused {
						return
					}
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					return
				}
				r.markTaskComplete(task)
			})
		}
		qWg.Wait()
		return firstErr
	}

	wg.Add(2)
	go func() { errCh <- runQueue(plan.HashModTasks, hashConc) }()
	go func() { errCh <- runQueue(plan.WorkerTasks, workerConc) }()

	stopTicker := make(chan struct{})
	{
		_f, _a0 := r.progressTicker, stopTicker
		go func() {
			defer crashguard.Recover("r.progressTicker")
			_f(_a0)
		}()
	}
	defer close(stopTicker)

	wg.Wait()

	var runErr error
	for i := 0; i < 2; i++ {
		if e := <-errCh; e != nil && runErr == nil {
			runErr = e
		}
	}

	if r.isCancelRequested() {
		r.cleanupPartials()
		r.setStage(StageNone)
		r.StateStore.Save(r.State)
		r.setMode(ModeCancelled)
		r.report(true, ErrCancelled)
		return ErrCancelled
	}

	if r.isPauseRequested() {
		r.StateStore.Save(r.State)
		r.setMode(ModePaused)
		r.report(true, ErrPaused)
		return ErrPaused
	}

	if runErr != nil {
		noInternet := IsNoInternet(runErr)
		atomic.StoreInt32(&r.lastNoInternet, boolToInt32(noInternet))
		r.setMode(ModeError)
		r.report(false, runErr)
		return runErr
	}

	for _, t := range plan.OnMissingTasks {
		if r.isCancelRequested() {
			r.cleanupPartials()
			r.setStage(StageNone)
			r.StateStore.Save(r.State)
			r.setMode(ModeCancelled)
			r.report(true, ErrCancelled)
			return ErrCancelled
		}
		if r.isPauseRequested() {
			r.StateStore.Save(r.State)
			r.setMode(ModePaused)
			r.report(true, ErrPaused)
			return ErrPaused
		}
		r.setCurrentFile(filepath.Base(t.DestRelPath))
		if err := r.downloadTask(ctx, t); err != nil {
			r.setMode(ModeError)
			r.report(false, err)
			return err
		}
		if t.IsArchive {
			r.setCurrentFile("Розпаковка: " + filepath.Base(t.DestRelPath))
			r.emitProgress(false, nil)
			if err := r.extractOverrideFolder(t); err != nil {
				r.setMode(ModeError)
				r.report(false, err)
				return err
			}
			r.markArchiveComplete(t)
		}
		r.markOnMissingComplete(t)
	}

	r.setStage(StageExtracting)
	r.StateStore.Save(r.State)
	for _, t := range plan.WorkerTasks {
		if t.IsArchive {
			if r.isCancelRequested() {
				r.cleanupPartials()
				r.setStage(StageNone)
				r.StateStore.Save(r.State)
				r.setMode(ModeCancelled)
				r.report(true, ErrCancelled)
				return ErrCancelled
			}
			if r.isPauseRequested() {
				r.StateStore.Save(r.State)
				r.setMode(ModePaused)
				r.report(true, ErrPaused)
				return ErrPaused
			}
			r.setCurrentFile("Розпаковка: " + filepath.Base(t.DestRelPath))
			r.emitProgress(false, nil)
			if err := r.extractOverrideFolder(t); err != nil {
				r.setMode(ModeError)
				r.report(false, err)
				return err
			}
			r.markArchiveComplete(t)
		}
	}

	if fs, err := openInstallFS(r.InstallDir); err == nil {
		fs.RemoveAll(filepath.Join(r.InstallDir, ".override-archives"))
		fs.Close()
	}

	r.setStage(StageFinalizing)
	r.StateStore.Save(r.State)
	r.setCurrentFile("")
	r.emitProgress(false, nil)
	r.removeOrphans(plan.OrphansToRemove)

	r.setStage(StageComplete)
	r.StateStore.Save(r.State)
	r.setMode(ModeComplete)
	r.report(true, nil)
	return nil
}

func (r *Runner) setMode(m RunMode) {
	r.mu.Lock()
	r.mode = m
	r.mu.Unlock()
}

// setStage записує State.Stage під м'ютексом.
func (r *Runner) setStage(s Stage) {
	r.mu.Lock()
	r.State.Stage = s
	r.mu.Unlock()
}

// Mode повертає поточний режим (для UI-опитування поза progress-колбеком).
func (r *Runner) Mode() RunMode {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mode
}

// errTaskPaused — внутрішній сигнал "перервано через Pause/Cancel посеред читання файлу".
var errTaskPaused = fmt.Errorf("перервано (pause/cancel)")

var syncStallTimeout = 15 * time.Second

// pauseStallReader — обгортка resp.Body.
type pauseStallReader struct {
	r       io.ReadCloser
	mu      sync.Mutex
	timer   *time.Timer
	timeout time.Duration
	closed  bool
	done    chan struct{}
	once    sync.Once
}

func newPauseStallReader(ctx context.Context, stopped func() bool, r io.ReadCloser, timeout time.Duration) *pauseStallReader {
	s := &pauseStallReader{r: r, timeout: timeout, done: make(chan struct{})}
	s.timer = time.AfterFunc(timeout, s.closeBody)
	go func() {
		defer crashguard.Recover("newPauseStallReader")
		t := time.NewTicker(150 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				s.closeBody()
				return
			case <-s.done:
				return
			case <-t.C:
				if stopped != nil && stopped() {
					s.closeBody()
					return
				}
			}
		}
	}()
	return s
}

func (s *pauseStallReader) closeBody() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.r.Close()
}

func (s *pauseStallReader) Read(b []byte) (int, error) {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	n, err := s.r.Read(b)
	if n > 0 {
		s.mu.Lock()
		if !s.closed {
			s.timer.Reset(s.timeout)
		}
		s.mu.Unlock()
	}
	return n, err
}

func (s *pauseStallReader) Close() error {
	s.timer.Stop()
	s.once.Do(func() { close(s.done) })
	return s.r.Close()
}

// downloadTask — завантаження одного файлу з retry+backoff+resume.
func (r *Runner) downloadTask(ctx context.Context, t Task) error {
	if err := os.MkdirAll(r.InstallDir, 0755); err != nil {
		return err
	}
	fs, err := openInstallFS(r.InstallDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	fullURL := t.URL
	isWorker := t.Kind != ""
	if isWorker {
		fullURL = r.WorkerBase + "/" + t.URL
	}

	if !isWorker {
		if err := checkDownloadURL(fullURL); err != nil {
			return fmt.Errorf("%s: %w", t.DestRelPath, err)
		}
	}
	if RequireHashes && !hasAnyHash(t) {
		return fmt.Errorf("%s: у маніфесті немає хешу — файл без підтвердження не завантажується", t.DestRelPath)
	}
	var destPath string
	if t.IsArchive {
		if _, err := safeJoinDir(r.InstallDir, t.DestRelPath); err != nil {
			return err
		}
		destPath = filepath.Join(r.InstallDir, ".override-archives", sanitizeName(t.ManifestKey)+".zip")
	} else {
		p, err := SafeJoin(r.InstallDir, t.DestRelPath)
		if err != nil {
			return err
		}
		destPath = p
	}
	if err := fs.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	httpClient := clientWithSafeRedirects(r.Client)

	if fi, err := fs.Stat(destPath); err == nil && !fi.IsDir() && fi.Size() > 0 {
		if (t.SHA256 != "" && fsutil.FileMatches(destPath, t.SHA256, sha256.New())) ||
			(t.SHA256 == "" && t.SHA1 != "" && fsutil.FileMatches(destPath, t.SHA1, sha1.New())) {
			atomic.AddInt32(&r.filesDone, 1)
			return nil
		}
	}

	r.setCurrentFile(filepath.Base(t.DestRelPath))

	tmpPath := destPath + ".part"
	r.trackPartial(tmpPath)

	retries := r.MaxRetries
	if retries <= 0 {
		retries = 6
	}

	var lastErr error
	for attempt := 0; attempt < retries; attempt++ {
		if r.isPauseRequested() {
			return errTaskPaused
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt > 0 {
			backoff := time.Duration(math.Min(
				float64(backoffBase)*math.Pow(2, float64(attempt-1)),
				float64(backoffMax)))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		var existingBytes int64
		if fi, err := fs.Stat(tmpPath); err == nil {
			existingBytes = fi.Size()
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")
		if isWorker {
			creds.Apply(req.Header, r.WorkerToken)
		}
		if existingBytes > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existingBytes))
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			if r.isPauseRequested() {
				return errTaskPaused
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			err = classifyNetErr(err)
			if IsNoInternet(err) {
				return err
			}
			lastErr = err
			continue
		}

		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
			err = r.writeDownloadedBody(ctx, resp, tmpPath, destPath, t, existingBytes)
			resp.Body.Close()
			if err == nil {
				r.markActuallyDownloaded(t.ManifestKey)
				return nil
			}
			if err == errTaskPaused {
				return errTaskPaused
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = err
			continue
		}

		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			resp.Body.Close()
			if t.SHA1 != "" && fileExists(tmpPath) && fsutil.FileMatches(tmpPath, t.SHA1, sha1.New()) {
				if err := fs.Rename(tmpPath, destPath); err == nil {
					atomic.AddInt32(&r.filesDone, 1)
					r.markActuallyDownloaded(t.ManifestKey)
					return nil
				}
			}
			fs.Remove(tmpPath)
			lastErr = fmt.Errorf("Range-запит не задоволено (HTTP 416)")
			continue
		}

		lastStatus := resp.StatusCode
		resp.Body.Close()
		if lastStatus >= 400 && lastStatus < 500 {
			return fmt.Errorf("HTTP %d: %s", lastStatus, fullURL)
		}
		lastErr = fmt.Errorf("HTTP %d: %s", lastStatus, fullURL)
	}
	return fmt.Errorf("завантаження не вдалось після %d спроб: %w", retries, lastErr)
}

// writeDownloadedBody — читання тіла відповіді (через pauseStallReader) і запис у .part з верифікацією хешу.
func (r *Runner) writeDownloadedBody(ctx context.Context, resp *http.Response, tmpPath, destPath string, t Task, existingBytes int64) error {
	fs, err := openInstallFS(r.InstallDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	f, err := fs.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusOK && existingBytes > 0 {
		f.Close()
		if err := fs.Truncate(tmpPath, 0); err != nil {
			return err
		}
		f, err = fs.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return err
		}
		existingBytes = 0
	}

	hasher1 := sha1.New()
	hasher256 := sha256.New()
	hasher512 := sha512.New()
	if existingBytes > 0 {
		if rf, err := fs.Open(tmpPath); err == nil {
			io.Copy(io.MultiWriter(hasher1, hasher256, hasher512), rf)
			rf.Close()
		}
	}
	sizeCap := maxAllowedBytes(t)
	written := existingBytes

	body := newPauseStallReader(ctx, func() bool { return r.isPauseRequested() || r.isCancelRequested() }, resp.Body, syncStallTimeout)
	defer body.Close()

	bw := bufio.NewWriterSize(f, 256*1024)

	buf := make([]byte, 65536)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > sizeCap {
				f.Close()
				fs.Remove(tmpPath)
				return fmt.Errorf("%s: розмір перевищує заявлений у маніфесті (%d байт)", t.DestRelPath, sizeCap)
			}
			bw.Write(buf[:n])
			hasher1.Write(buf[:n])
			hasher256.Write(buf[:n])
			hasher512.Write(buf[:n])
			atomic.AddInt64(&r.bytesDone, int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			if r.isPauseRequested() || r.isCancelRequested() {
				return errTaskPaused
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("обрив під час завантаження: %w", classifyNetErr(readErr))
		}
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	if t.SHA512 != "" {
		got := fmt.Sprintf("%x", hasher512.Sum(nil))
		if !strings.EqualFold(got, t.SHA512) {
			fs.Remove(tmpPath)
			return fmt.Errorf("SHA512 mismatch для %s", t.DestRelPath)
		}
	}
	if t.SHA1 != "" {
		got := fmt.Sprintf("%x", hasher1.Sum(nil))
		if !strings.EqualFold(got, t.SHA1) {
			fs.Remove(tmpPath)
			return fmt.Errorf("SHA1 mismatch для %s: очікував %s, отримав %s", t.DestRelPath, t.SHA1, got)
		}
	}
	if t.SHA256 != "" {
		got := fmt.Sprintf("%x", hasher256.Sum(nil))
		if !strings.EqualFold(got, t.SHA256) {
			fs.Remove(tmpPath)
			return fmt.Errorf("SHA256 mismatch для %s: очікував %s, отримав %s", t.DestRelPath, t.SHA256, got)
		}
	}

	if err := fs.Rename(tmpPath, destPath); err != nil {
		return err
	}
	atomic.AddInt32(&r.filesDone, 1)
	return nil
}

// adoptFirst запам'ятовує те, що ставиться «лише перший раз» і вже лежить у гравця: видалене потім не повернеться.
func (r *Runner) adoptFirst(manifest *PackManifest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.State.Files == nil {
		r.State.Files = map[string]FileRecord{}
	}
	if r.State.InstalledOnMissing == nil {
		r.State.InstalledOnMissing = map[string]bool{}
	}
	for _, hm := range manifest.HashMods {
		if _, has := r.State.Files[hm.FileName]; !has && hm.Keep == KeepFirst && hm.DestPath != "" && r.localExists(hm.DestPath) {
			r.State.Files[hm.FileName] = FileRecord{Path: hm.FileName, LocalPath: hm.DestPath, SHA: hm.SHA1, UpdatedAt: hm.UpdatedAt}
		}
	}
	for _, f := range manifest.OnMissingFiles {
		if f.First && r.localExists(f.LocalPath) {
			r.State.InstalledOnMissing[f.LocalPath] = true
		}
	}
	for _, d := range manifest.OnMissingFolders {
		if d.First && r.localExists(d.LocalPath) {
			r.State.InstalledOnMissing[d.LocalPath] = true
		}
	}
}

// extractOverrideFolder розпаковує завантажений .zip override-теки.
func (r *Runner) extractOverrideFolder(t Task) error {
	fs, err := openInstallFS(r.InstallDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	archivePath := filepath.Join(r.InstallDir, ".override-archives", sanitizeName(t.ManifestKey)+".zip")
	destDir, err := safeJoinDir(r.InstallDir, t.DestRelPath)
	if err != nil {
		return err
	}

	ok := false
	defer func() {
		if ok {
			fs.Remove(archivePath)
		}
	}()

	preExisted := r.localExists(t.DestRelPath)

	archive, err := fs.Open(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return fmt.Errorf("відкриття архіву %s: %w", t.DestRelPath, err)
	}

	if err := vetZipEntries(zr.File); err != nil {
		return fmt.Errorf("архів %s відхилено: %w", t.DestRelPath, err)
	}

	prev := r.prevArchiveEntries(t.ManifestKey)

	if err := fs.MkdirAll(destDir, 0755); err != nil {
		return err
	}
	if !preExisted {
		r.trackPartial(destDir)
	}

	extractConc := min(max(runtime.NumCPU()/2, 2), 8)
	sem := make(chan struct{}, extractConc)
	var ewg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	var changed int32
	applied := map[string]uint32{}
	setErr := func(e error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		errMu.Unlock()
	}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			target, _ := SafeJoin(destDir, f.Name)
			if target != "" {
				fs.MkdirAll(target, 0755)
			}
			continue
		}
		if isBlockedEntry(f.Name) {
			continue
		}
		target, terr := SafeJoin(destDir, f.Name)
		if terr != nil {
			setErr(terr)
			break
		}
		key := archiveEntryKey(f.Name)
		applied[key] = f.CRC32

		if fi, serr := fs.Stat(target); serr == nil {
			if t.OnlyMissing {
				continue
			}
			if fi.IsDir() {
				if err := fs.RemoveAll(target); err != nil {
					setErr(err)
					break
				}
			} else {
				if old, had := prev[key]; had && old == f.CRC32 {
					continue
				}
				if fi.Size() == int64(f.UncompressedSize64) && localCRC32(fs, target) == f.CRC32 {
					continue
				}
			}
		}
		fs.MkdirAll(filepath.Dir(target), 0755)

		zf := f
		sem <- struct{}{}
		ewg.Add(1)
		go func() {
			defer crashguard.Recover("extractOverrideFolder")
			defer ewg.Done()
			defer func() { <-sem }()

			errMu.Lock()
			failed := firstErr != nil
			errMu.Unlock()
			if failed {
				return
			}
			rc, err := zf.Open()
			if err != nil {
				setErr(err)
				return
			}
			out, err := fs.Create(target)
			if err != nil {
				rc.Close()
				setErr(err)
				return
			}
			_, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractFileBytes))
			rc.Close()
			out.Close()
			if copyErr != nil {
				setErr(copyErr)
				return
			}
			atomic.AddInt32(&changed, 1)
		}()
	}
	ewg.Wait()
	if firstErr != nil {
		return firstErr
	}

	if t.OnlyMissing {
		prev = nil // тут нічого не прибираємо: тека належить гравцеві
	}
	for key, oldCRC := range prev {
		if _, still := applied[key]; still {
			continue
		}
		if r.listed[strings.ToLower(t.DestRelPath+"/"+key)] {
			continue
		}
		target, jerr := SafeJoin(destDir, key)
		if jerr != nil {
			continue
		}
		if fi, serr := fs.Stat(target); serr == nil && !fi.IsDir() && localCRC32(fs, target) == oldCRC {
			if fs.Remove(target) == nil {
				atomic.AddInt32(&changed, 1)
			}
		}
	}

	r.setAppliedEntries(t.ManifestKey, applied)
	ok = true
	if atomic.LoadInt32(&changed) > 0 {
		r.logUpdatedFolder(t.DestRelPath)
	}
	return nil
}

// archiveEntryKey — нормалізований ключ запису архіву (прямі слеші, без "./").
func archiveEntryKey(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	return strings.TrimPrefix(name, "./")
}

// localCRC32 — CRC32 (IEEE, як у zip) файлу на диску.
func localCRC32(fs *installFS, path string) uint32 {
	f, err := fs.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return 0
	}
	return h.Sum32()
}

func (r *Runner) prevArchiveEntries(key string) map[string]uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.State == nil {
		return nil
	}
	return r.State.Files[key].Entries
}

func (r *Runner) setAppliedEntries(key string, entries map[string]uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.appliedEntries == nil {
		r.appliedEntries = map[string]map[string]uint32{}
	}
	r.appliedEntries[key] = entries
}

// cleanupPartials видаляє всі файли/теки, які цей конкретний запуск Run створив (трекнуті через trackPartial).
func (r *Runner) cleanupPartials() {
	fs, err := openInstallFS(r.InstallDir)
	if err != nil {
		return
	}
	defer fs.Close()

	r.partialPathsMu.Lock()
	paths := make([]string, 0, len(r.partialPaths))
	for p := range r.partialPaths {
		paths = append(paths, p)
	}
	r.partialPathsMu.Unlock()

	for _, p := range paths {
		fs.RemoveAll(p)
	}
	fs.Remove(filepath.Join(r.InstallDir, ".override-archives"))
}

func (r *Runner) markActuallyDownloaded(manifestKey string) {
	r.actuallyDownloadedMu.Lock()
	if r.actuallyDownloaded == nil {
		r.actuallyDownloaded = map[string]bool{}
	}
	r.actuallyDownloaded[manifestKey] = true
	r.actuallyDownloadedMu.Unlock()
}

func (r *Runner) wasActuallyDownloaded(manifestKey string) bool {
	r.actuallyDownloadedMu.Lock()
	defer r.actuallyDownloadedMu.Unlock()
	return r.actuallyDownloaded[manifestKey]
}

func (r *Runner) markTaskComplete(t Task) {
	if t.IsArchive {
		return
	}
	r.markStateFile(t.ManifestKey, t.DestRelPath, t.SHA256, t.SHA1, t.UpdatedAt)
	if r.wasActuallyDownloaded(t.ManifestKey) {
		r.logUpdatedFile(t.DestRelPath)
	}
}

// markArchiveComplete записує FileRecord для override-folder архіву після успішної розпаковки.
func (r *Runner) markArchiveComplete(t Task) {
	r.markStateFile(t.ManifestKey, t.DestRelPath, t.SHA256, t.SHA1, t.UpdatedAt)
	r.mu.Lock()
	if entries, ok := r.appliedEntries[t.ManifestKey]; ok {
		rec := r.State.Files[t.ManifestKey]
		rec.Entries = entries
		r.State.Files[t.ManifestKey] = rec
		r.StateStore.Save(r.State)
	}
	r.mu.Unlock()
}

func (r *Runner) markStateFile(key, localPath, sha256, sha1, updatedAt string) {
	sha := sha256
	if sha == "" {
		sha = sha1
	}
	r.mu.Lock()
	r.State.Files[key] = FileRecord{
		Path:      key,
		LocalPath: localPath,
		SHA:       sha,
		UpdatedAt: updatedAt,
	}
	if now := time.Now(); now.Sub(r.lastStateSave) >= stateSaveInterval {
		r.StateStore.Save(r.State)
		r.lastStateSave = now
	}
	r.mu.Unlock()
}

func (r *Runner) markOnMissingComplete(t Task) {
	r.mu.Lock()
	r.State.InstalledOnMissing[t.DestRelPath] = true
	r.mu.Unlock()
	r.StateStore.Save(r.State)
}

func (r *Runner) removeOrphans(paths []string) {
	fs, err := openInstallFS(r.InstallDir)
	if err != nil {
		return
	}
	defer fs.Close()

	for _, p := range paths {
		full, jerr := SafeJoin(r.InstallDir, p)
		if jerr != nil {
			continue
		}
		if err := fs.Remove(full); err == nil {
			r.mu.Lock()
			for k, rec := range r.State.Files {
				if k == p || rec.LocalPath == p {
					delete(r.State.Files, k)
				}
			}
			r.mu.Unlock()
			r.logRemovedFile(p)
		}
	}
	r.StateStore.Save(r.State)
}

func (r *Runner) localExists(destRelPath string) bool {
	_, err := os.Stat(filepath.Join(r.InstallDir, filepath.FromSlash(destRelPath)))
	return err == nil
}

// hashCacheOf повертає (створюючи за потреби) кеш хешів для цього Runner.
func (r *Runner) hashCacheOf() *fileHashCache {
	r.hashCacheMu.Lock()
	defer r.hashCacheMu.Unlock()
	if r.hashCache == nil && r.StateStore != nil {
		r.hashCache = newFileHashCache(r.StateStore.DataDir(), r.PackID, r.InstallDir)
	}
	return r.hashCache
}

// FlushHashCache зберігає на диск накопичені під час Run() записи кешу хешів.
func (r *Runner) FlushHashCache() {
	r.hashCacheMu.Lock()
	c := r.hashCache
	r.hashCacheMu.Unlock()
	if c != nil {
		c.flush()
	}
}

// listLocalMods повертає імена jar-файлів у mods/ на диску гравця.
func (r *Runner) listLocalMods() []string {
	matches, err := filepath.Glob(filepath.Join(r.InstallDir, "mods", "*.jar"))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, filepath.Base(m))
	}
	return out
}

// localHashMatches перевіряє, чи файл на диску відповідає очікуваному хешу з маніфесту.
func (r *Runner) localHashMatches(destRelPath, expectedHash string) bool {
	fullPath := filepath.Join(r.InstallDir, filepath.FromSlash(destRelPath))

	fi, statErr := os.Stat(fullPath)
	if statErr != nil {
		return false
	}
	size := fi.Size()
	modNano := fi.ModTime().UnixNano()

	cache := r.hashCacheOf()
	if cache != nil {
		if cachedSHA1, cachedSHA256, ok := cache.get(destRelPath, size, modNano); ok {
			if len(expectedHash) == 40 && cachedSHA1 != "" {
				return cachedSHA1 == expectedHash
			}
			if len(expectedHash) == 64 && cachedSHA256 != "" {
				return cachedSHA256 == expectedHash
			}
		}
	}

	f, err := os.Open(fullPath)
	if err != nil {
		return false
	}
	defer f.Close()

	if len(expectedHash) == 40 {
		h := sha1.New()
		io.Copy(h, f)
		got := fmt.Sprintf("%x", h.Sum(nil))
		if cache != nil {
			cache.put(destRelPath, size, modNano, got, "")
		}
		return got == expectedHash
	}
	h := sha256.New()
	io.Copy(h, f)
	got := fmt.Sprintf("%x", h.Sum(nil))
	if cache != nil {
		cache.put(destRelPath, size, modNano, "", got)
	}
	return got == expectedHash
}

func (r *Runner) setCurrentFile(name string) {
	r.mu.Lock()
	r.currentFile = name
	r.mu.Unlock()
}

func (r *Runner) progressTicker(stop chan struct{}) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			r.emitProgress(false, nil)
			return
		case <-ticker.C:
			r.emitProgress(false, nil)
		}
	}
}

func (r *Runner) report(done bool, err error) {
	r.emitProgress(done, err)
}

func (r *Runner) emitProgress(done bool, err error) {
	if r.OnProgress == nil {
		return
	}
	r.mu.Lock()
	now := time.Now()
	bytesDone := atomic.LoadInt64(&r.bytesDone)
	elapsed := now.Sub(r.speedLastCheck).Seconds()
	if elapsed >= 0.5 {
		delta := bytesDone - r.speedLastBytes
		r.speedBPS = float64(delta) / elapsed
		r.speedLastBytes = bytesDone
		r.speedLastCheck = now
	}
	p := RunnerProgress{
		PackID:          r.PackID,
		PackName:        r.PackName,
		Mode:            r.mode,
		FilesTotal:      r.filesTotal,
		FilesCompleted:  int(atomic.LoadInt32(&r.filesDone)),
		BytesTotal:      r.bytesTotal,
		BytesDownloaded: bytesDone,
		CurrentFile:     r.currentFile,
		SpeedBPS:        r.speedBPS,
		Stage:           r.State.Stage,
		NoInternet:      atomic.LoadInt32(&r.lastNoInternet) == 1,
		Done:            done,
		Error:           err,
	}
	if err != nil {
		p.ErrorMsg = err.Error()
	}
	if p.BytesTotal > 0 {
		p.OverallPercent = int(p.BytesDownloaded * 100 / p.BytesTotal)
		if p.OverallPercent > 100 {
			p.OverallPercent = 100
		}
	} else if p.FilesTotal > 0 {
		p.OverallPercent = p.FilesCompleted * 100 / p.FilesTotal
	}
	if !done && p.OverallPercent >= 100 {
		p.OverallPercent = 99
	}
	r.mu.Unlock()
	r.OnProgress(p)
}

func boolToInt32(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func sanitizeName(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	return string(out)
}
