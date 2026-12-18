// Package java — власна вбудована Java лаунчера.
package java

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/flight"
)

const bundledFeatureVersion = "21"

// javaRuntimeManifestURL — головний манифест Mojang.
const javaRuntimeManifestURL = "https://launchermeta.mojang.com/v1/products/java-runtime/2ec0cc96c44e5a76b9c8b7c39df7210883d12871/all.json"

// componentForMajor мапує major-версію Java на компонент Mojang-манифесту.
func componentForMajor(major int) (string, error) {
	switch major {
	case 8:
		return "jre-legacy", nil
	case 16:
		return "java-runtime-alpha", nil
	case 17:
		return "java-runtime-gamma", nil
	case 21:
		return "java-runtime-delta", nil
	case 25:
		return "java-runtime-epsilon", nil
	default:
		guessed := guessComponentName(major)
		return guessed, fmt.Errorf("Java %d не має вбудованого маппінгу (підтримуються: 8, 16, 17, 21, 25). Спроба використати вгаданий компонент %q. Якщо це не спрацює, переконайтесь що version.json містить поле javaVersion.component", major, guessed)
	}
}

// guessComponentName намагається вгадати назву компонента для невідомих Java версій.
func guessComponentName(major int) string {
	greekNames := map[int]string{
		26: "java-runtime-zeta",
		27: "java-runtime-eta",
		28: "java-runtime-theta",
		29: "java-runtime-iota",
		30: "java-runtime-kappa",
		31: "java-runtime-lambda",
		32: "java-runtime-mu",
		33: "java-runtime-nu",
		34: "java-runtime-xi",
		35: "java-runtime-omicron",
	}

	if name, ok := greekNames[major]; ok {
		return name
	}

	return fmt.Sprintf("java-runtime-major-%d", major)
}

// supportedMajors — мажори, які лаунчер має вбудовані (для фолбеку).
var supportedMajors = []int{8, 16, 17, 21, 25}

// mojangOSKey — ключ ОС/архітектури в манифесті Mojang.
func mojangOSKey() string {
	switch runtime.GOOS {
	case "windows":
		switch runtime.GOARCH {
		case "arm64":
			return "windows-arm64"
		case "386":
			return "windows-x86"
		default:
			return "windows-x64"
		}
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "mac-os-arm64"
		}
		return "mac-os"
	case "linux":
		if runtime.GOARCH == "386" {
			return "linux-i386"
		}
		return "linux"
	default:
		return "linux"
	}
}

// Progress — прогрес встановлення Java з відсотками.
type Progress struct {
	Phase   string `json:"phase"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
}

// ProgressFunc — колбек прогресу встановлення Java.
type ProgressFunc func(p Progress)

// Installer керує вбудованою Java.
type Installer struct {
	mu         sync.Mutex
	dir        string
	client     *http.Client
	onStatus   func(msg string)
	onProgress ProgressFunc

	cancelRequested *atomic.Bool
	// abort — спільне завдання, яке виконує цей інстанс, уже нікому не потрібне.
	abort func() bool
}

func NewInstaller(javaDir string) *Installer {
	return &Installer{
		dir: javaDir,
		client: &http.Client{
			Timeout: 30 * time.Minute,
		},
		cancelRequested: &atomic.Bool{},
	}
}

// ErrInstallCancelled — встановлення Java скасовано користувачем (кнопка «Зупинити» під час завантаження).
var ErrInstallCancelled = fmt.Errorf("встановлення Java скасовано")

// RequestCancelInstall просить зупинити поточне встановлення (м'яко).
func (j *Installer) RequestCancelInstall() { j.cancelRequested.Store(true) }

// ResetCancelInstall скидає прапорець скасування перед новим встановленням.
func (j *Installer) ResetCancelInstall() { j.cancelRequested.Store(false) }

// IsCancelRequested — чи було запитане скасування поточного встановлення.
func (j *Installer) IsCancelRequested() bool {
	return j.cancelRequested.Load() || (j.abort != nil && j.abort())
}

// ShareCancelFlagWith змушує цей інстанс слухати прапорець скасування іншого (основного) інстанса.
func (j *Installer) ShareCancelFlagWith(other *Installer) {
	if other != nil && other.cancelRequested != nil {
		j.cancelRequested = other.cancelRequested
	}
}

// SetStatusHandler реєструє колбек для прогресу встановлення (рядки українською, як у решти лаунчера).
func (j *Installer) SetStatusHandler(f func(string)) { j.onStatus = f }

func (j *Installer) status(msg string) {
	if j.onStatus != nil {
		j.onStatus(msg)
	}
}

// SetProgressHandler реєструє колбек реального прогресу з відсотками (подія "java:progress").
func (j *Installer) SetProgressHandler(f ProgressFunc) { j.onProgress = f }

// ProgressHandler повертає поточний колбек прогресу.
func (j *Installer) ProgressHandler() ProgressFunc { return j.onProgress }

func (j *Installer) reportProgress(phase string, pct int, msg string) {
	if j.onProgress != nil {
		j.onProgress(Progress{Phase: phase, Percent: pct, Message: msg})
	}
}

// exeName — ім'я виконуваного файлу JVM залежно від ОС.
func exeName() string {
	if runtime.GOOS == "windows" {
		return "javaw.exe"
	}
	return "java"
}

// ExePath — очікуваний шлях до виконуваного файлу вбудованої Java.
func (j *Installer) ExePath() string {
	return filepath.Join(j.dir, "bin", exeName())
}

// IsInstalled — чи Java вже розкладена на диску.
func (j *Installer) IsInstalled() bool {
	_, err := os.Stat(j.ExePath())
	return err == nil
}

// Version — версія вбудованої Java, що ставиться лаунчером.
func (j *Installer) Version() string {
	return bundledFeatureVersion + " (Mojang java-runtime-delta)"
}

// MajorExePath — шлях до виконуваного файлу конкретного мажора Java у теці лаунчера.
func (j *Installer) MajorExePath(major int) string {
	return filepath.Join(j.dir, fmt.Sprintf("java-%d", major), "bin", exeName())
}

// MajorInstalled — чи розкладена Java конкретного мажора на диску.
func (j *Installer) MajorInstalled(major int) bool {
	_, err := os.Stat(j.MajorExePath(major))
	return err == nil
}

// EnsureMajor встановлює (при потребі) Java конкретного мажора і повертає шлях до виконуваного файлу.
func (j *Installer) EnsureMajor(major int) (string, error) {
	return j.EnsureMajorWithComponent(major, "")
}

// EnsureMajorWithComponent встановлює Java.
func (j *Installer) EnsureMajorWithComponent(major int, component string) (string, error) {
	return j.EnsureShared(ProviderMojang, major, component, j.onProgress, j.IsCancelRequested)
}

var flights flight.Group[Progress, string]

// EnsureShared ставить Java як спільне завдання: однаковий мажор у ту саму теку качається один раз,
// усі, хто чекає, бачать той самий прогрес, а скасування відписує лише того, хто скасував.
func (j *Installer) EnsureShared(provider string, major int, component string, onProgress ProgressFunc, cancelled func() bool) (string, error) {
	if provider == "" {
		provider = ProviderMojang
	}
	key := fmt.Sprintf("%s|%s|%d", filepath.Clean(j.dir), provider, major)
	path, err := flights.Do(key, onProgress, cancelled, func(report func(Progress), aborted func() bool) (string, error) {
		worker := &Installer{dir: j.dir, client: j.client, onStatus: j.onStatus, onProgress: report,
			cancelRequested: &atomic.Bool{}, abort: aborted}
		if provider == ProviderMojang {
			return worker.ensureMojang(major, component)
		}
		return worker.ensureVendor(provider, major)
	})
	if errors.Is(err, flight.ErrCancelled) {
		return "", ErrInstallCancelled
	}
	return path, err
}

func (j *Installer) ensureMojang(major int, component string) (string, error) {
	var fallbackErr error
	if component == "" {
		component, fallbackErr = componentForMajor(major)
		if fallbackErr != nil {
			j.status(fmt.Sprintf("Попередження: %v", fallbackErr))
		}
	}

	j.mu.Lock()
	defer j.mu.Unlock()

	exe := j.MajorExePath(major)
	if cur := DetectMajor(exe); cur == major {
		return j.refreshMajorDir(component, major)
	}
	if cur := DetectMajor(j.ExePath()); cur == major {
		return j.refreshRoot(component, major)
	}
	if err := j.installComponent(component, major, filepath.Join(j.dir, fmt.Sprintf("java-%d", major))); err != nil {
		if fallbackErr != nil {
			return "", fmt.Errorf("не вдалося встановити Java %d з компонентом %q (вгаданий fallback): %w. Оригінальна помилка: %v", major, component, err, fallbackErr)
		}
		return "", err
	}
	return j.MajorExePath(major), nil
}

// EnsureInstalled перевіряє Java і, якщо її немає, завантажує та розкладає.
func (j *Installer) EnsureInstalled() (string, error) {
	path, err := flights.Do(filepath.Clean(j.dir)+"|root", j.onProgress, j.IsCancelRequested,
		func(report func(Progress), aborted func() bool) (string, error) {
			worker := &Installer{dir: j.dir, client: j.client, onStatus: j.onStatus, onProgress: report,
				cancelRequested: &atomic.Bool{}, abort: aborted}
			if worker.IsInstalled() {
				return worker.ExePath(), nil
			}
			return worker.ExePath(), worker.install()
		})
	if errors.Is(err, flight.ErrCancelled) {
		return "", ErrInstallCancelled
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

func (j *Installer) install() error {
	return j.installComponent("java-runtime-delta", 21, j.dir)
}

type mojangAllManifest map[string]map[string][]struct {
	Manifest struct {
		SHA1 string `json:"sha1"`
		URL  string `json:"url"`
	} `json:"manifest"`
	Version struct {
		Name string `json:"name"`
	} `json:"version"`
}

type mojangPackageFile struct {
	Type       string `json:"type"`
	Executable bool   `json:"executable"`
	Target     string `json:"target"`
	Downloads  struct {
		Raw struct {
			SHA1 string `json:"sha1"`
			Size int64  `json:"size"`
			URL  string `json:"url"`
		} `json:"raw"`
	} `json:"downloads"`
}

type mojangPackageManifest struct {
	Files map[string]mojangPackageFile `json:"files"`
}

// installComponent встановлює Java з Mojang manifest, використовуючи вказаний component name.
func (j *Installer) installComponent(component string, major int, targetDir string) error {
	j.status(fmt.Sprintf("Отримання маніфесту Java %d (%s)...", major, component))
	j.reportProgress("manifest", 0, fmt.Sprintf("Отримання маніфесту Java %d...", major))

	entry, err := j.resolveRuntime(context.Background(), component)
	if err != nil {
		return fmt.Errorf("java manifest для %s: %w", component, err)
	}
	return j.installFromEntry(component, major, targetDir, entry)
}

// installFromEntry качає вже знайдений у маніфесті рантайм у targetDir і записує поруч мітку версії.
func (j *Installer) installFromEntry(component string, major int, targetDir string, entry runtimeEntry) error {
	os.MkdirAll(targetDir, 0755)

	pkg, err := j.fetchPackageManifest(entry.URL, entry.SHA1)
	if err != nil {
		return fmt.Errorf("java package manifest для %s: %w", component, err)
	}
	j.reportProgress("manifest", 5, "Маніфест отримано — завантажуємо файли...")

	j.status(fmt.Sprintf("Завантаження Java %d (%s)...", major, component))
	if err := j.downloadPackageFiles(pkg, targetDir, major); err != nil {
		return fmt.Errorf("download java %s: %w", component, err)
	}
	j.reportProgress("extract", 100, "Java встановлено")

	if _, err := os.Stat(filepath.Join(targetDir, "bin", exeName())); err != nil {
		return fmt.Errorf("вбудовану Java %d (%s) не вдалося встановити: %s не знайдено після завантаження", major, component, exeName())
	}
	if err := writeRuntimeMarker(targetDir, runtimeMarker{
		Component: component, Version: entry.Version, SHA1: entry.SHA1, CheckedAt: time.Now(),
	}); err != nil {
		j.status(fmt.Sprintf("Не вдалося записати версію Java %d: %v", major, err))
	}
	j.status(fmt.Sprintf("Java %d (%s) встановлено: %s", major, component, filepath.Join(targetDir, "bin", exeName())))
	return nil
}

// installMajorTo — застаріла функція, викликає installComponent з fallback маппінгом.
func (j *Installer) installMajorTo(major int, targetDir string) error {
	component, err := componentForMajor(major)
	if err != nil {
		return err
	}
	return j.installComponent(component, major, targetDir)
}

// resolvePackageManifestURL тягне головний манифест Mojang і повертає URL пакетного манифесту для потрібного компонента на поточній.
func (j *Installer) resolvePackageManifestURL(component string) (string, string, error) {
	e, err := j.resolveRuntime(context.Background(), component)
	return e.URL, e.SHA1, err
}

// runtimeEntry — актуальна збірка компонента з маніфесту Mojang.
type runtimeEntry struct {
	URL     string
	SHA1    string
	Version string
}

func (j *Installer) resolveRuntime(ctx context.Context, component string) (runtimeEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, javaRuntimeManifestURL, nil)
	if err != nil {
		return runtimeEntry{}, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/2.0")

	resp, err := j.runtimeClient().Do(req)
	if err != nil {
		return runtimeEntry{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return runtimeEntry{}, fmt.Errorf("HTTP %d при отриманні маніфесту java-runtime", resp.StatusCode)
	}

	var all mojangAllManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&all); err != nil {
		return runtimeEntry{}, fmt.Errorf("парсинг маніфесту java-runtime: %w", err)
	}

	osKey := mojangOSKey()
	osEntries, ok := all[osKey]
	if !ok {
		return runtimeEntry{}, fmt.Errorf("немає записів java-runtime для ОС %q у маніфесті Mojang", osKey)
	}
	entries, ok := osEntries[component]
	if !ok || len(entries) == 0 {
		return runtimeEntry{}, fmt.Errorf("немає доступного компонента %q для ОС %q у маніфесті Mojang", component, osKey)
	}
	e := entries[0]
	return runtimeEntry{URL: e.Manifest.URL, SHA1: e.Manifest.SHA1, Version: e.Version.Name}, nil
}

// fetchPackageManifest завантажує і парсить пакетний манифест.
func (j *Installer) fetchPackageManifest(url, expectedHash string) (*mojangPackageManifest, error) {
	data, err := j.runtimeBytes(url, expectedHash, 16<<20)
	if err != nil {
		return nil, err
	}
	var pkg mojangPackageManifest
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// downloadPackageFiles розкладає директорії/symlink-и й завантажує кожен файл із пакетного манифесту в targetDir.
func (j *Installer) downloadPackageFiles(pkg *mojangPackageManifest, targetDir string, major int) error {
	if err := validateRuntimePackage(pkg); err != nil {
		return err
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(targetDir)
	if err != nil {
		return err
	}
	defer root.Close()

	for relPath, f := range pkg.Files {
		if f.Type == "directory" {
			if err := root.MkdirAll(filepath.FromSlash(relPath), 0755); err != nil {
				return err
			}
		}
	}

	type job struct {
		relPath string
		f       mojangPackageFile
	}
	var jobs []job
	for relPath, f := range pkg.Files {
		if f.Type == "file" {
			jobs = append(jobs, job{relPath, f})
		}
	}

	total := len(jobs)
	done := 0
	lastReport := time.Now()
	for _, jb := range jobs {
		if j.IsCancelRequested() {
			return ErrInstallCancelled
		}
		dest := filepath.FromSlash(jb.relPath)
		if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if err := j.downloadRuntimeFile(root, dest, jb.f); err != nil {
			return fmt.Errorf("файл %s: %w", jb.relPath, err)
		}
		if jb.f.Executable {
			if err := root.Chmod(dest, 0755); err != nil {
				return err
			}
		}
		done++
		if time.Since(lastReport) >= 150*time.Millisecond || done == total {
			pct := 5
			if total > 0 {
				pct = 5 + done*95/total
			}
			j.reportProgress("download", pct, fmt.Sprintf("Завантаження Java %d... %d/%d файлів", major, done, total))
			lastReport = time.Now()
		}
	}

	for rel, f := range pkg.Files {
		if f.Type == "link" {
			dest := filepath.FromSlash(rel)
			if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			if err := root.Remove(dest); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := root.Symlink(filepath.FromSlash(f.Target), dest); err != nil {
				return err
			}
		}
	}
	for rel, f := range pkg.Files {
		if f.Type == "link" {
			if _, err := root.Stat(filepath.FromSlash(rel)); err != nil {
				return fmt.Errorf("invalid Java link %s: %w", rel, err)
			}
		}
	}
	return nil
}
