// Package core — головна логіка shrm-updater.
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"shrm-updater-backend/internal/download"
	"shrm-updater-backend/internal/install"
	"shrm-updater-backend/internal/manifest"
	"shrm-updater-backend/internal/neterr"
	"shrm-updater-backend/internal/newupdate"
	"shrm-updater-backend/internal/sigverify"
)

// CDNBaseURL — базова адреса worker'а.
const CDNBaseURL = "https://shaurma-proxy.shaurmaofficial2210.workers.dev"

// launcherExeName — ім'я виконуваного файлу поточної редакції (shell).
func launcherExeName(ch Channel) string {
	name := "ShaurmLauncher"
	if ch == ChannelBase {
		name = "ShaurmLauncherBase"
	}
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// tokenShaurma/tokenBase.
var (
	tokenShaurma string
	tokenBase    string
)

// Channel — канал оновлення, відповідає токену на worker'і.
type Channel string

const (
	ChannelShaurma Channel = "shaurma"
	ChannelBase    Channel = "base"
)

// token повертає вшитий build-time токен для каналу.
func (c Channel) token() string {
	if c == ChannelBase {
		return tokenBase
	}
	return tokenShaurma
}

// Status — стан процесу оновлення, для прив'язки до UI (webview).
type Status int

const (
	StatusChecking Status = iota
	StatusUpToDate
	StatusUpdateAvailable
	StatusDownloading
	StatusInstalling
	StatusLaunching
	StatusError
)

type Callbacks struct {
	OnStatus          func(Status, string)
	OnProgress        func(download.Progress)
	OnUpdateAvailable func(version string, bytesTotal int64, fileCount int)
	Lang              string
	Quick             bool
	// Manual — гравець сам натиснув «Оновити»: пауза після невдалих спроб не діє.
	Manual bool
}

// launchPause — пауза між повідомленням "Запуск лаунчера..." і реальним стартом launcher.exe.
const launchPause = 900 * time.Millisecond

// При реальному оновленні (качка/встановлення) splash і так висить довше — ця константа не чіпає той шлях.
const minSplashShow = 3 * time.Second

// holdSplash — тримає splash на екрані щонайменше min від моменту start.
func holdSplash(start time.Time, min time.Duration) {
	elapsed := time.Since(start)
	if elapsed < min {
		time.Sleep(min - elapsed)
	}
}

// hold тримає вікно оновлювача щонайменше minSplashShow, щоб воно не блимало.
func (cb Callbacks) hold(start time.Time) {
	if cb.Quick {
		return
	}
	holdSplash(start, minSplashShow)
}

// tr повертає статус-повідомлення потрібною мовою.
func (cb Callbacks) tr(uk, en string, args ...interface{}) string {
	s := uk
	if cb.Lang == "en" {
		s = en
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// tr2 — те саме, що tr, але без varargs.
func (cb Callbacks) tr2(uk, en string) string {
	return cb.tr(uk, en)
}

// Жартівливі підписи для кожної фази оновлення.
type memePhrase struct {
	uk, en string
}

var memes = map[Status][]memePhrase{
	StatusChecking: {
		{"Питаємо сервер, чи є щось новеньке…", "Asking the server for anything new…"},
		{"Свербимо CDN лаунчера…", "Tickling the launcher CDN…"},
		{"Шаримо по світу, чи вийшов апдейт…", "Checking if the update dropped…"},
	},
	StatusDownloading: {
		{"Тягнемо файли зі швидкістю світла…", "Downloading at the speed of light…"},
		{"Качаємо, як шаурму о 3 ночі…", "Downloading like shawarma at 3am…"},
		{"Ловимо байти щастя…", "Catching bytes of happiness…"},
		{"Завантажуємо оновлення, ще трохи…", "Downloading the update, almost there…"},
	},
	StatusInstalling: {
		{"Розкладаємо файли по поличках…", "Putting files on their shelves…"},
		{"Збираємо лаунчер, як лего…", "Assembling the launcher like LEGO…"},
		{"Прилаштовуємо нові деталі…", "Fitting in the new parts…"},
	},
	StatusLaunching: {
		{"Розігріваємо лаунчер…", "Warming up the launcher…"},
		{"Запускаємо, тримай кулачки…", "Launching — fingers crossed…"},
		{"Магія майже сталася…", "The magic is almost here…"},
	},
}

// meme повертає чергову мемну фразу для статусу (крутимо по колу).
func (cb Callbacks) meme(s Status, idx int) string {
	list := memes[s]
	if len(list) == 0 {
		return ""
	}
	p := list[idx%len(list)]
	if cb.Lang == "en" {
		return p.en
	}
	return p.uk
}

// Run — головний вхід.
func Run(ctx context.Context, installDir string, edition Channel, updateChannel string, installUpdates bool, cb Callbacks) error {
	start := time.Now()

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return fmt.Errorf("%s: %w", cb.tr("створення", "creating")+" "+installDir, err)
	}

	token := edition.token()
	localManifestPath := filepath.Join(installDir, "launcher-version.json")
	local, err := manifest.Load(localManifestPath)
	if err != nil {
		return fmt.Errorf("%s: %w", cb.tr("читання локального маніфесту", "reading local manifest"), err)
	}

	if runningInFlatpak() {
		if info, version, ok := resumeFlatpakJob(ctx, installDir, cb); ok {
			clearNotice(installDir)
			notify(cb, StatusChecking, restartUpdatedFlatpak(installDir, info, version, cb))
		}
		if msg := checkFlatpakPending(installDir, runningFlatpakVersion(), cb); msg != "" {
			notify(cb, StatusChecking, msg)
		}
	}

	if newupdate.Enabled() {
		return runNew(ctx, installDir, edition, updateChannel, installUpdates, local, token, start, cb)
	}

	if token == "" {
		return fmt.Errorf("%s %q %s (build.ps1 -TokenShaurma/-TokenBase)", cb.tr("токен для каналу", "token for channel"), edition, cb.tr("не вшито в білд — перевір", "not embedded in build — check"))
	}

	notify(cb, StatusChecking, cb.meme(StatusChecking, 0))
	remote, err := fetchBestRemoteManifest(ctx, token, updateChannel, cb)
	if err != nil {
		if errors.Is(err, ErrStaleCDNManifest) {
			if exeExists(installDir, edition) {
				notify(cb, StatusUpToDate, cb.tr("На CDN застарілий маніфест лаунчера — запускаємо поточну версію", "Stale launcher manifest on CDN — launching the current version"))
				cb.hold(start)
				return nil
			}
			return fmt.Errorf("%s: %w", cb.tr("на CDN застарілий маніфест лаунчера", "the CDN has a stale launcher manifest"), err)
		}
		if exeExists(installDir, edition) {
			notify(cb, StatusUpToDate, cb.tr("CDN недоступний, запускаємо поточну версію", "CDN unreachable, launching the current version"))
			cb.hold(start)
			return nil
		}
		return fmt.Errorf("%s: %w", cb.tr("немає мережі і немає встановленої версії", "no network and no installed version"), err)
	}

	toDownload := manifest.Diff(local, remote)
	toDownload = dropFlatpakShellComponent(toDownload, edition)

	launcherInstalled := exeExists(installDir, edition)

	cleanupOtherEditionExe(installDir, edition, cb)

	if len(toDownload) > 0 && !installUpdates && launcherInstalled {
		notify(cb, StatusUpdateAvailable, cb.tr("Доступне оновлення: %s (автооновлення вимкнено)", "Update available: %s (auto-update disabled)", remote.Version))
		notify(cb, StatusLaunching, cb.meme(StatusLaunching, 0))
		cb.hold(start)
		return nil
	}

	if installUpdates {
		toDownload = mergeUnique(toDownload, missingRequiredComponents(installDir, remote))
	}
	// У Flatpak оновлюється лише цілим пакетом: окремі файли в теці даних не змінили б shell у /app,
	// а новий маніфест показував би версію, якої насправді немає.
	inFlatpak := runningInFlatpak()
	toDownload = filterFlatpakBundle(toDownload, inFlatpak)
	if inFlatpak && !cb.Manual && len(toDownload) > 0 && flatpakRetryBlocked(installDir, remote.Version, time.Now()) {
		notify(cb, StatusUpToDate, cb.tr("Оновлення %s не встановилося — повторимо пізніше", "Update %s failed to install — will retry later", remote.Version))
		cb.hold(start)
		return nil
	}

	if len(toDownload) == 0 {
		notify(cb, StatusUpToDate, cb.tr("Лаунчер актуальний", "Launcher is up to date"))
		cb.hold(start)
		return nil
	}

	var totalBytes int64
	for _, c := range toDownload {
		totalBytes += c.Size
	}
	if cb.OnUpdateAvailable != nil {
		cb.OnUpdateAvailable(remote.Version, totalBytes, len(toDownload))
	}

	notify(cb, StatusUpdateAvailable, cb.tr("Доступне оновлення: %s", "Update available: %s", remote.Version))
	notify(cb, StatusDownloading, cb.meme(StatusDownloading, 0))

	tmpDir, err := prepareDownloads(installDir, toDownload)
	if err != nil {
		return err
	}
	downloaded, err := download.Download(ctx, CDNBaseURL, token, tmpDir, toDownload, cb.Lang, func(p download.Progress) {
		if cb.OnProgress != nil {
			cb.OnProgress(p)
		}
	})
	if err != nil {
		saveNotice(installDir, remote.Version, err.Error())
		if launcherInstalled {
			notify(cb, StatusUpToDate, cb.tr(
				"Не вдалося завантажити оновлення (немає мережі) — запускаємо поточну версію",
				"Couldn't download the update (no network) — launching the current version",
			))
			cb.hold(start)
			return nil
		}
		notify(cb, StatusError, err.Error())
		return err
	}

	notify(cb, StatusInstalling, cb.meme(StatusInstalling, 0))

	if inFlatpak {
		notify(cb, StatusUpToDate, applyFlatpakUpdate(ctx, installDir, downloaded, remote.Version, local.Version, cb, nil))
		cb.hold(start)
		return nil
	}

	if err := install.Apply(ctx, installDir, downloaded, remote, cb.Lang, func(msg string) {
		notify(cb, StatusInstalling, msg)
	}); err != nil {
		notify(cb, StatusError, err.Error())
		return err
	}
	clearDownloads(installDir)
	clearNotice(installDir)

	notify(cb, StatusLaunching, cb.meme(StatusLaunching, 0))
	time.Sleep(launchPause)
	return nil
}

// mergeUnique зливає два списки компонентів без дублікатів (по шляху).
func mergeUnique(a, b []manifest.Component) []manifest.Component {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]manifest.Component, 0, len(a)+len(b))
	for _, c := range append(a, b...) {
		key := filepath.ToSlash(c.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// missingRequiredComponents повертає компоненти remote-маніфесту.
func missingRequiredComponents(installDir string, remote *manifest.Manifest) []manifest.Component {
	shellNames := map[string]bool{
		strings.ToLower(launcherExeName(ChannelShaurma)): true,
		strings.ToLower(launcherExeName(ChannelBase)):    true,
	}
	var missing []manifest.Component
	for _, c := range remote.Components {
		base := filepath.Base(c.Path)
		if shellNames[strings.ToLower(base)] {
			continue
		}
		if c.Kind == "archive" {
			dir := filepath.Join(installDir, c.ExtractTo)
			entries, err := os.ReadDir(dir)
			if err == nil && len(entries) > 0 {
				continue
			}
		} else {
			if _, err := os.Stat(filepath.Join(installDir, c.Path)); err == nil {
				continue
			}
		}
		missing = append(missing, c)
	}
	return missing
}

// backendLibraryName — ім'я файлу backend-модуля для поточної ОС.
func backendLibraryName() string {
	if runtime.GOOS == "windows" {
		return "backend.dll"
	}
	return "backend.so"
}

func notify(cb Callbacks, s Status, msg string) {
	if cb.OnStatus != nil {
		cb.OnStatus(s, msg)
	}
}

var ErrStaleCDNManifest = errors.New("маніфест CDN застарілої/неповної архітектури")

func (cb Callbacks) validateRemoteArchitecture(m *manifest.Manifest) error {
	seen := make(map[string]bool, len(m.Components))
	for _, c := range m.Components {
		seen[strings.ToLower(filepath.Base(filepath.FromSlash(c.Path)))] = true
	}
	oldNames := []string{"launcher.exe", "shrm-updater.exe"}
	if runtime.GOOS != "windows" {
		oldNames = nil
	}
	for _, old := range oldNames {
		if seen[old] {
			return fmt.Errorf("%w: %s %s %s", ErrStaleCDNManifest, cb.tr("маніфест CDN застарілої архітектури (містить", "CDN manifest is old architecture (contains"), old, cb.tr(") — оновлення відхилено", ") — update rejected"))
		}
	}
	required := []string{backendLibraryName(), manifest.UpdaterLibraryName(), "frontend.zip"}
	for _, r := range required {
		if !seen[r] {
			return fmt.Errorf("%w: %s %s %s", ErrStaleCDNManifest, cb.tr("маніфест CDN неповний (немає", "CDN manifest incomplete (missing"), r, cb.tr(") — оновлення відхилено", ") — update rejected"))
		}
	}
	return nil
}

// fetchRemoteManifest якає один конкретний файл маніфесту за відносним шляхом під /launcher/.
func fetchRemoteManifest(ctx context.Context, token, fileName string, cb Callbacks) (*manifest.Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CDNBaseURL+"/"+manifest.ManifestURLPath(fileName), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/updater")
	req.Header.Set("X-Shaurma-Token", token)

	client := cdnClient(20 * time.Second)
	resp, err := doWithRetry(ctx, client, req)
	if err != nil {
		return nil, neterr.Friendly(err, cb.tr2)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %d", cb.tr("HTTP %d при отриманні "+fileName, "HTTP %d fetching "+fileName), resp.StatusCode)
	}

	var m manifest.Manifest
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if sigverify.Enabled() {
		signature, err := verifyManifestSignature(ctx, token, fileName, data, cb)
		if err != nil {
			return nil, err
		}
		m.Proof = &manifest.UpdateProof{Payload: append([]byte(nil), data...), Signature: signature}
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", cb.tr("парсинг "+fileName, "parsing "+fileName), err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%s %s: %w", cb.tr("небезпечний маніфест", "unsafe manifest"), fileName, err)
	}
	if err := cb.validateRemoteArchitecture(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// fetchBestRemoteManifest реалізує вибір каналу: - stable: лише launcher-version.json.
func fetchBestRemoteManifest(ctx context.Context, token, updateChannel string, cb Callbacks) (*manifest.Manifest, error) {
	stable, err := fetchRemoteManifest(ctx, token, "launcher-version.json", cb)
	if err != nil {
		return nil, err
	}
	if updateChannel != "beta" {
		return stable, nil
	}

	beta, err := fetchRemoteManifest(ctx, token, "launcher-version-beta.json", cb)
	if err != nil {
		return stable, nil
	}
	if manifest.CompareVersions(beta.Version, stable.Version) > 0 {
		return beta, nil
	}
	return stable, nil
}

func exeExists(installDir string, ch Channel) bool {
	return launcherPresent(installDir, launcherExeName(ch))
}

// launcherPresent — чи є з чого запустити поточну версію. У Flatpak shell живе в read-only /app/bin,
// а в теці даних лише розкладений набір (backend, updater, frontend), тож дивимось на backend.
func launcherPresent(installDir, shellName string) bool {
	if runningInFlatpak() {
		return fileExists(filepath.Join(installDir, backendLibraryName()))
	}
	return fileExists(filepath.Join(installDir, shellName))
}

// otherChannel повертає протилежний канал (shaurma ↔ base).
func otherChannel(ch Channel) Channel {
	if ch == ChannelBase {
		return ChannelShaurma
	}
	return ChannelBase
}

// cleanupOtherEditionExe прибирає .exe іншої редакції (і його .previous/ .new артефакти заміни).
func cleanupOtherEditionExe(installDir string, current Channel, cb Callbacks) {
	otherName := launcherExeName(otherChannel(current))
	otherPath := filepath.Join(installDir, otherName)
	if _, err := os.Stat(otherPath); err != nil {
		return
	}
	if cb.OnStatus != nil {
		cb.OnStatus(StatusInstalling, cb.tr(
			"Знайдено іншу редакцію лаунчера в цій теці — замінюємо…",
			"Found another launcher edition in this folder — replacing…",
		))
	}
	_ = os.Remove(otherPath)
	_ = os.Remove(otherPath + install.BackupSuffix)
	_ = os.Remove(otherPath + install.PendingSuffix)
}

// verifyManifestSignature завантажує <fileName>.sig і перевіряє підпис маніфесту довіреним публічним ключем.
func verifyManifestSignature(ctx context.Context, token, fileName string, data []byte, cb Callbacks) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CDNBaseURL+"/"+manifest.ManifestURLPath(fileName)+".sig", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/updater")
	req.Header.Set("X-Shaurma-Token", token)
	resp, err := doWithRetry(ctx, cdnClient(20*time.Second), req)
	if err != nil {
		return "", neterr.Friendly(err, cb.tr2)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %w", cb.tr("підпис маніфесту відсутній на сервері", "manifest signature is missing on the server"), sigverify.ErrBadSignature)
	}
	sig, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	if err := sigverify.Verify(data, string(sig)); err != nil {
		return "", fmt.Errorf("%s: %w", fileName, err)
	}
	return string(sig), nil
}

// cdnClient — HTTP-клієнт для запитів до CDN з токеном каналу.
func cdnClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("редирект на небезпечну схему %q відхилено", req.URL.Scheme)
			}
			if len(via) >= 5 {
				return fmt.Errorf("забагато редиректів")
			}
			if req.URL.Host != via[0].URL.Host {
				return fmt.Errorf("редирект на інший хост %q відхилено", req.URL.Host)
			}
			return nil
		},
	}
}

// doWithRetry виконує GET без тіла до трьох разів: тимчасові обриви мережі та 5xx/429 не мають
// зривати перевірку оновлень. Остання відповідь віддається як є, щоб викликач показав її статус.
func doWithRetry(ctx context.Context, client *http.Client, req *http.Request) (*http.Response, error) {
	const attempts = 3
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			if neterr.Sleep(ctx, neterr.Backoff(attempt-1, 4*time.Second)) != nil {
				break
			}
		}
		resp, err := client.Do(req)
		if err == nil {
			if !neterr.TransientStatus(resp.StatusCode) || attempt == attempts-1 {
				return resp, nil
			}
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		lastErr = err
		if !neterr.Transient(err) || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}
