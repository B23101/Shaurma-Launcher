package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// cdnBase — базова адреса CDN worker'а.
var cdnBase = "https://shaurma-proxy.shaurmaofficial2210.workers.dev"

// cdnToken — токен каналу (shaurma/base), вшивається на етапі збірки.
var cdnToken = ""

// shellEmit — надсилає подію у Wails EventManager (той самий канал, що cbEmit для DLL).
func shellEmit(event, dataJSON string) {
	if app := application.Get(); app != nil {
		app.Event.Emit(event, json.RawMessage(dataJSON))
	}
}

type bootstrapComponent struct {
	Path      string `json:"path"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Kind      string `json:"kind,omitempty"`
	ExtractTo string `json:"extractTo,omitempty"`
}

// bootstrapRemoteManifest — повний віддалений маніфест.
type bootstrapRemoteManifest struct {
	Version      string               `json:"version"`
	ReleaseNotes string               `json:"releaseNotes"`
	Components   []bootstrapComponent `json:"components"`
}

func validateManifestArchitecture(m *bootstrapRemoteManifest) error {
	seen := make(map[string]bool, len(m.Components))
	for _, c := range m.Components {
		seen[strings.ToLower(filepath.Base(filepath.FromSlash(c.Path)))] = true
	}
	for _, old := range []string{"launcher.exe", "shrm-updater.exe"} {
		if seen[old] {
			return fmt.Errorf("маніфест CDN описує СТАРУ архітектуру лаунчера (містить %s) — на CDN застарілий деплой. Оновлення відхилено; повідом адміністратора", old)
		}
	}
	for _, r := range []string{backendLibraryName(), updaterLibraryName(), "frontend.zip"} {
		if !seen[r] {
			return fmt.Errorf("маніфест CDN неповний: немає компонента %s (застарілий чи битий деплой). Оновлення відхилено", r)
		}
	}
	return nil
}

// bootstrapUpdater — точка входу bootstrap-качки.
func bootstrapUpdater() error {
	if cdnToken == "" {
		if rootKeys != "" {
			return bootstrapFromGitHub()
		}
		return fmt.Errorf("токен CDN не вшитий у збірку (build.ps1: -X shaurma-shell.cdnToken=...)")
	}

	shellEmit("updater:status", `{"status":"checking","message":"Перевірка оновлень..."}`)
	manifestURL := cdnBase + "/launcher/" + platformSegment() + "launcher-version.json"
	data, err := fetchWithToken(manifestURL)
	if err != nil {
		return fmt.Errorf("не вдалося завантажити маніфест: %v", err)
	}
	if manifestSigEnabled() {
		sig, serr := fetchWithToken(manifestURL + ".sig")
		if serr != nil {
			bootstrapLog(exeDir(), "МАНІФЕСТ ВІДХИЛЕНО: підпис недоступний: %v", serr)
			return fmt.Errorf("підпис маніфесту недоступний: %v", serr)
		}
		if verr := verifyManifestSig(data, string(sig)); verr != nil {
			bootstrapLog(exeDir(), "МАНІФЕСТ ВІДХИЛЕНО: %v", verr)
			return verr
		}
	} else {
		bootstrapLog(exeDir(), "УВАГА: у збірку не вшито ключ підпису маніфесту — підпис НЕ перевіряється (лише dev-збірка)")
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var m bootstrapRemoteManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("пошкоджений маніфест з CDN: %v", err)
	}
	if len(m.Components) == 0 {
		return fmt.Errorf("маніфест CDN порожній (немає компонентів)")
	}
	if err := validateManifestArchitecture(&m); err != nil {
		bootstrapLog(exeDir(), "МАНІФЕСТ ВІДХИЛЕНО: %v", err)
		return err
	}

	shellEmit("updater:status", `{"status":"downloading","message":"Завантаження компонентів лаунчера..."}`)
	return bootstrapAll(exeDir(), &m)
}

// bootstrapLog — діагностичний лог bootstrap-качки (installDir/bootstrap.log).
func bootstrapLog(installDir, format string, args ...interface{}) {
	f, err := os.OpenFile(filepath.Join(installDir, "bootstrap.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, time.Now().Format("15:04:05")+" "+format+"\n", args...)
}

// bootstrapAll качає всі компоненти маніфесту в installDir і розпаковує архіви.
func bootstrapAll(installDir string, m *bootstrapRemoteManifest) error {
	fs, err := openInstallFS(installDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	bootstrapLog(installDir, "bootstrap start: %d компонентів", len(m.Components))
	selfExe := ""
	if exe, err := os.Executable(); err == nil {
		selfExe = filepath.Base(exe)
	}

	for _, c := range m.Components {
		if filepath.Base(c.Path) == selfExe {
			bootstrapLog(installDir, "пропускаю %s (поточний exe)", c.Path)
			continue
		}
		if err := validateComponent(c); err != nil {
			bootstrapLog(installDir, "ПОМИЛКА %s: %v", c.Path, err)
			return err
		}
		bootstrapLog(installDir, "качаю %s з %s", c.Path, urlOf(c))
		if err := downloadComponentRetry(urlOf(c), c, installDir); err != nil {
			bootstrapLog(installDir, "ПОМИЛКА %s: %v", c.Path, err)
			return err
		}
		bootstrapLog(installDir, "OK %s", c.Path)
		if c.Kind == "archive" {
			shellEmit("updater:status", fmt.Sprintf(`{"status":"installing","message":"Встановлення %s..."}`, c.Path))
			zipPath := filepath.Join(installDir, filepath.FromSlash(c.Path))
			if err := extractZipToRoot(fs, zipPath, filepath.Join(installDir, filepath.FromSlash(c.ExtractTo))); err != nil {
				return fmt.Errorf("не вдалося розпакувати %s: %v", c.Path, err)
			}
			_ = fs.Remove(zipPath)
		}
	}

	if err := saveLocalManifest(installDir, m); err != nil {
		return fmt.Errorf("не вдалося записати маніфест: %v", err)
	}
	bootstrapLog(installDir, "bootstrap done")
	shellEmit("updater:status", `{"status":"installing","message":"Встановлення..."}`)
	return nil
}

// urlOf повертає абсолютний URL компонента (відносні url — до cdnBase).
func urlOf(c bootstrapComponent) string {
	if strings.HasPrefix(c.URL, "http") {
		return c.URL
	}
	return downloadBase() + c.URL
}

// downloadBase — звідки качаємо компоненти: реліз GitHub (єдиний лаунчер) або старий CDN.
func downloadBase() string {
	if ghReleaseBase != "" {
		return ghReleaseBase
	}
	return cdnBase
}

// fetchWithToken — HTTP GET з токеном (X-Shaurma-Token) та UA апдейтера.
func fetchWithToken(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Shaurma-Token", cdnToken)
	req.Header.Set("User-Agent", "ShaurmaLauncher/updater")
	resp, err := cdnClient(60 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// cdnClient — клієнт для CDN з токеном каналу.
func cdnClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("забагато редиректів")
			}
			if req.URL.Host != via[0].URL.Host {
				return fmt.Errorf("редирект на інший хост %q відхилено", req.URL.Host)
			}
			if req.URL.Scheme != "https" && via[0].URL.Scheme != "http" {
				return fmt.Errorf("редирект на небезпечну схему %q відхилено", req.URL.Scheme)
			}
			return nil
		},
	}
}

// safeRelPath — шлях лише всередині installDir (без абсолютних, диска, «..»).
func safeRelPath(p string) bool {
	if p == "" || strings.ContainsAny(p, ":\x00") || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return false
	}
	for _, seg := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." || seg == "." {
			return false
		}
	}
	return true
}

// validateComponent відхиляє компонент із небезпечним шляхом, чужою адресою або без нормального sha256/розміру.
func validateComponent(c bootstrapComponent) error {
	if !safeRelPath(c.Path) {
		return fmt.Errorf("небезпечний шлях компонента %q", c.Path)
	}
	if c.Kind == "archive" && !safeRelPath(c.ExtractTo) {
		return fmt.Errorf("%s: небезпечна тека розпакування %q", c.Path, c.ExtractTo)
	}
	if len(c.SHA256) != 64 {
		return fmt.Errorf("%s: у маніфесті немає коректного sha256 — встановлення відхилено", c.Path)
	}
	if _, err := hex.DecodeString(c.SHA256); err != nil {
		return fmt.Errorf("%s: sha256 у маніфесті не hex", c.Path)
	}
	if c.Size <= 0 {
		return fmt.Errorf("%s: у маніфесті немає розміру", c.Path)
	}
	return checkDownloadURL(urlOf(c))
}

func checkDownloadURL(u string) error {
	if !strings.HasPrefix(u, downloadBase()+"/") {
		return fmt.Errorf("відхилено адресу поза довіреним CDN: %s", u)
	}
	pu, err := neturl.Parse(u)
	if err != nil {
		return err
	}
	if pu.Scheme != "https" {
		h := pu.Hostname()
		if !(pu.Scheme == "http" && (h == "127.0.0.1" || h == "localhost" || h == "::1")) {
			return fmt.Errorf("відхилено небезпечну адресу завантаження (потрібен https): %s", u)
		}
	}
	return nil
}

// bootstrapRetryDelay — пауза між спробами завантаження компонента (тести ставлять 0).
var bootstrapRetryDelay = 2 * time.Second

// downloadComponentRetry — до 3 спроб.
func downloadComponentRetry(url string, comp bootstrapComponent, installDir string) error {
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		if err = downloadComponent(url, comp, installDir); err == nil {
			return nil
		}
		bootstrapLog(installDir, "спроба %d/3 для %s: %v", attempt, comp.Path, err)
		if attempt < 3 {
			time.Sleep(bootstrapRetryDelay * time.Duration(attempt))
		}
	}
	return err
}

// downloadComponent качає компонент у installDir/<path> (через .part) і атомарно перейменовує.
func downloadComponent(url string, comp bootstrapComponent, installDir string) error {
	fs, err := openInstallFS(installDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	if err := checkDownloadURL(url); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ShaurmaLauncher/updater")
	client := cdnClient(5 * time.Minute)
	if ghReleaseBase != "" {
		client = ghClient(5 * time.Minute)
	} else {
		req.Header.Set("X-Shaurma-Token", cdnToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", comp.Path, resp.StatusCode)
	}

	dest := filepath.Join(installDir, filepath.FromSlash(comp.Path))
	if err := fs.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := dest + ".part"
	fs.Remove(part)
	out, err := fs.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	fail := func(e error) error {
		out.Close()
		fs.Remove(part)
		return e
	}

	total := resp.ContentLength
	if total <= 0 {
		total = comp.Size
	}
	var done int64
	h := sha256.New()
	buf := make([]byte, 128*1024)
	lastPct := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if done+int64(n) > comp.Size {
				return fail(fmt.Errorf("%s: файл більший, ніж заявлено в маніфесті — перевірка цілісності не пройдена", comp.Path))
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fail(werr)
			}
			h.Write(buf[:n])
			done += int64(n)
			if total > 0 {
				pct := int(done * 100 / total)
				if pct != lastPct {
					lastPct = pct
					emitProgress(comp.Path, 0, 1, done, total)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fail(rerr)
		}
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		fs.Remove(part)
		return err
	}

	if done != comp.Size {
		fs.Remove(part)
		return fmt.Errorf("%s: розмір %d замість %d — перевірка цілісності не пройдена", comp.Path, done, comp.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, comp.SHA256) {
		fs.Remove(part)
		bootstrapLog(installDir, "ВІДХИЛЕНО %s: sha256 не збігається (очікувано %s, отримано %s)", comp.Path, comp.SHA256, got)
		return fmt.Errorf("%s: sha256 не збігається з підписаним маніфестом — перевірка цілісності не пройдена", comp.Path)
	}

	var mvErr error
	for i := 0; i < 20; i++ {
		_ = fs.Remove(dest)
		if mvErr = fs.Rename(part, dest); mvErr == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if mvErr != nil {
		fs.Remove(part)
		return fmt.Errorf("%s: не вдалося зберегти: %v", comp.Path, mvErr)
	}
	emitProgress(comp.Path, 0, 1, done, done)
	return nil
}

// extractZipTo розпаковує zip у destDir (перестворюючи теку).
func extractZipTo(zipPath, destDir string) error {
	fs, err := openInstallFS(filepath.Dir(destDir))
	if err != nil {
		return err
	}
	defer fs.Close()
	return extractZipToRoot(fs, zipPath, destDir)
}

func extractZipToRoot(fs *installFS, zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	tmp := destDir + ".new"
	if err := fs.RemoveAll(tmp); err != nil {
		return err
	}
	if err := fs.MkdirAll(tmp, 0o755); err != nil {
		return err
	}

	if len(r.File) > 20000 {
		_ = fs.RemoveAll(tmp)
		return fmt.Errorf("archive has too many files (%d)", len(r.File))
	}
	var total int64
	const maxFile, maxTotal = int64(256 << 20), int64(1024 << 20)
	for _, f := range r.File {
		rel := filepath.Clean(filepath.FromSlash(f.Name))
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) ||
			filepath.VolumeName(rel) != "" || strings.Contains(f.Name, ":") {
			_ = fs.RemoveAll(tmp)
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if mode := f.Mode(); mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !f.FileInfo().IsDir()) {
			_ = fs.RemoveAll(tmp)
			return fmt.Errorf("unsupported entry type in archive: %s", f.Name)
		}
		target := filepath.Join(tmp, rel)
		if f.FileInfo().IsDir() {
			if err := fs.MkdirAll(target, 0o755); err != nil {
				_ = fs.RemoveAll(tmp)
				return err
			}
			continue
		}
		if err := fs.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = fs.RemoveAll(tmp)
			return err
		}
		in, err := f.Open()
		if err != nil {
			_ = fs.RemoveAll(tmp)
			return err
		}
		out, err := fs.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			in.Close()
			_ = fs.RemoveAll(tmp)
			return err
		}
		n, cerr := io.Copy(out, io.LimitReader(in, maxFile+1))
		if e := out.Sync(); cerr == nil {
			cerr = e
		}
		if e := out.Close(); cerr == nil {
			cerr = e
		}
		in.Close()
		if cerr != nil {
			_ = fs.RemoveAll(tmp)
			return cerr
		}
		total += n
		if n > maxFile || total > maxTotal {
			_ = fs.RemoveAll(tmp)
			return fmt.Errorf("archive exceeds size limit")
		}
	}

	backup := destDir + ".previous"
	if err := fs.RemoveAll(backup); err != nil {
		return err
	}
	hadOld := false
	if err := fs.Rename(destDir, backup); err == nil {
		hadOld = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := fs.Rename(tmp, destDir); err != nil {
		if hadOld {
			_ = fs.Rename(backup, destDir)
		}
		_ = fs.RemoveAll(tmp)
		return err
	}
	_ = fs.RemoveAll(backup)
	return nil
}

// saveLocalManifest атомарно записує launcher-version.json у installDir.
func saveLocalManifest(installDir string, m *bootstrapRemoteManifest) error {
	fs, err := openInstallFS(installDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(installDir, "launcher-version.json")
	tmp := path + ".tmp"
	if err := fs.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return fs.Rename(tmp, path)
}

// emitProgress — подія updater:progress у форматі.
func emitProgress(fileName string, fileIndex, fileTotal int, bytesDone, bytesTotal int64) {
	payload := map[string]any{
		"fileIndex":  fileIndex,
		"fileTotal":  fileTotal,
		"fileName":   fileName,
		"bytesDone":  bytesDone,
		"bytesTotal": bytesTotal,
	}
	b, _ := json.Marshal(payload)
	shellEmit("updater:progress", string(b))
}
