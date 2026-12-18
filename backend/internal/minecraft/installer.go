package minecraft

import (
	"archive/zip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/fsutil"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const manifestURL = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"

type VersionManifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"versions"`
}

type Artifact struct {
	Path string `json:"path"`
	Sha1 string `json:"sha1"`
	Size int    `json:"size"`
	URL  string `json:"url"`
}

type LibraryJSON struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Downloads struct {
		Artifact    Artifact            `json:"artifact"`
		Classifiers map[string]Artifact `json:"classifiers"`
	} `json:"downloads"`
	Rules []struct {
		Action string `json:"action"`
		OS     struct {
			Name string `json:"name"`
		} `json:"os"`
	} `json:"rules"`
}

// resolveLibraryArtifact заповнює Downloads.Artifact бібліотеки.
func resolveLibraryArtifact(lib *LibraryJSON) bool {
	if lib == nil || lib.Name == "" {
		return false
	}
	if lib.Downloads.Artifact.URL != "" && lib.Downloads.Artifact.Path != "" {
		return true
	}
	rel := gradlePath(lib.Name)
	if rel == lib.Name || rel == "" {
		return false
	}
	path := rel
	base := lib.URL
	if base == "" {
		base = "https://repo1.maven.org/maven2"
	}
	lib.Downloads.Artifact.Path = path
	lib.Downloads.Artifact.URL = strings.TrimRight(base, "/") + "/" + path
	return true
}

type VersionJSON struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	MainClass    string `json:"mainClass"`
	InheritsFrom string `json:"inheritsFrom,omitempty"`
	Jar          string `json:"jar,omitempty"`
	Assets       string `json:"assets"`
	AssetIndex   struct {
		ID        string `json:"id"`
		Sha1      string `json:"sha1"`
		Size      int    `json:"size"`
		TotalSize int    `json:"totalSize"`
		URL       string `json:"url"`
	} `json:"assetIndex"`
	Downloads struct {
		Client         Artifact `json:"client"`
		ClientMappings struct {
			URL string `json:"url"`
		} `json:"client_mappings"`
		Server struct {
			URL string `json:"url"`
		} `json:"server"`
	} `json:"downloads"`
	Libraries []LibraryJSON `json:"libraries"`
	Logging   interface{}   `json:"logging"`
	Arguments struct {
		Game []interface{} `json:"game"`
		JVM  []interface{} `json:"jvm"`
	} `json:"arguments,omitempty"`
	MinecraftArguments string `json:"minecraftArguments,omitempty"`
	JavaVersion        struct {
		Component    string `json:"component,omitempty"`
		MajorVersion int    `json:"majorVersion,omitempty"`
	} `json:"javaVersion,omitempty"`
}

// InstallProgress — структурований прогрес встановлення Minecraft (клієнтський jar, бібліотеки, асети, нативки).
type InstallProgress struct {
	Stage   string `json:"stage"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
}

// InstallProgressFunc — колбек прогресу встановлення.
type InstallProgressFunc func(p InstallProgress)

type Installer struct {
	client          *http.Client
	baseDir         string
	progress        func(msg string)
	forgeCacheDir   string
	installProgress InstallProgressFunc
	procJava        string

	lastPct   int
	lastPctMu sync.Mutex
	holdPct   bool

	runMu sync.Mutex
	// gate — спільний замок із батьківським інсталятором (versions/, libraries/, assets/ одні на всіх).
	gate *sync.Mutex
	// abort — спільне завдання, яке виконує цей інстанс, уже нікому не потрібне.
	abort func() bool

	validator *LoaderValidator

	cancelRequested atomic.Bool

	verifyExisting atomic.Bool
}

// SetVerifyExisting вмикає/вимикає перевірку цілісності (sha1) наявних файлів бібліотек під час EnsureVersion.
func (inst *Installer) SetVerifyExisting(v bool) {
	inst.verifyExisting.Store(v)
}

// ErrInstallCancelled — встановлення компонентів гри скасовано користувачем (кнопка «Зупинити»).
var ErrInstallCancelled = fmt.Errorf("встановлення скасовано")

// RequestCancelInstall просить зупинити поточне встановлення (м'яко).
func (inst *Installer) RequestCancelInstall() {
	inst.cancelRequested.Store(true)
}

// ResetCancelInstall скидає прапорець скасування перед новим встановленням.
func (inst *Installer) ResetCancelInstall() {
	inst.cancelRequested.Store(false)
}

// IsCancelRequested — чи було запитане скасування поточного встановлення.
func (inst *Installer) IsCancelRequested() bool {
	return inst.cancelRequested.Load() || (inst.abort != nil && inst.abort())
}

// BaseDir повертає спільну базу Minecraft (versions/, libraries/, assets/).
func (inst *Installer) BaseDir() string {
	return inst.baseDir
}

func NewInstaller(baseDir string) *Installer {
	return &Installer{
		client:        &http.Client{Timeout: 30 * time.Second},
		baseDir:       baseDir,
		validator:     NewLoaderValidator(),
		forgeCacheDir: filepath.Join(baseDir, ".forge-cache"),
	}
}

// SetForgeCacheDir перевизначає теку кешу binpatch-файлів Forge/NeoForge.
func (inst *Installer) SetForgeCacheDir(dir string) {
	if dir != "" {
		inst.forgeCacheDir = dir
	}
}

func (inst *Installer) SetProgressHandler(f func(string)) { inst.progress = f }

func (inst *Installer) log(msg string) {
	if inst.progress != nil {
		inst.progress(msg)
	}
}

// SetInstallProgressHandler реєструє колбек реального прогресу з відсотками (подія "installer:progress").
func (inst *Installer) SetInstallProgressHandler(f InstallProgressFunc) { inst.installProgress = f }

// InstallProgressHandler повертає поточний колбек прогресу.
func (inst *Installer) InstallProgressHandler() InstallProgressFunc { return inst.installProgress }

// BeginInstallCycle починає новий цикл встановлення (EnsureLoader, потім EnsureVersion).
func (inst *Installer) BeginInstallCycle() {
	inst.lastPctMu.Lock()
	inst.lastPct = 0
	inst.holdPct = true
	inst.lastPctMu.Unlock()
}

// EndInstallCycle завершує цикл, розпочатий BeginInstallCycle.
func (inst *Installer) EndInstallCycle() {
	inst.lastPctMu.Lock()
	inst.holdPct = false
	inst.lastPctMu.Unlock()
}

func (inst *Installer) reportInstallProgress(stage string, pct int, msg string) {
	inst.lastPctMu.Lock()
	if pct < inst.lastPct {
		pct = inst.lastPct
	} else {
		inst.lastPct = pct
	}
	inst.lastPctMu.Unlock()
	if inst.installProgress != nil {
		inst.installProgress(InstallProgress{Stage: stage, Percent: pct, Message: msg})
	}
}

func (inst *Installer) EnsureVersion(versionID string) (*VersionJSON, error) {
	unlock, err := inst.lockRun()
	if err != nil {
		return nil, err
	}
	defer unlock()
	return inst.ensureVersionStart(versionID)
}

// ensureVersionStart — початок нового циклу встановлення без займання runMu.
func (inst *Installer) ensureVersionStart(versionID string) (*VersionJSON, error) {
	inst.lastPctMu.Lock()
	if !inst.holdPct {
		inst.lastPct = 0
		// Усередині циклу запуску прапорець не чіпаємо: інакше губиться «Скасувати».
		inst.cancelRequested.Store(false)
	}
	inst.lastPctMu.Unlock()
	return inst.ensureVersionInner(versionID)
}

func (inst *Installer) ensureVersionInner(versionID string) (*VersionJSON, error) {
	vDir := filepath.Join(inst.baseDir, "versions", versionID)
	os.MkdirAll(vDir, 0755)

	inst.reportInstallProgress("loader", 0, fmt.Sprintf("Встановлення Minecraft %s...", versionID))
	vjson, err := inst.loadOrFetchVersion(versionID)
	if err != nil {
		return nil, err
	}

	if vjson.InheritsFrom == "" && vjson.Downloads.Client.URL == "" {
		if fresh, ferr := inst.fetchVersionFromManifest(versionID); ferr == nil {
			vjson = fresh
			metaPath := filepath.Join(vDir, versionID+".json")
			if data, merr := json.MarshalIndent(vjson, "", "  "); merr == nil {
				os.WriteFile(metaPath, data, 0644)
			}
		}
	}

	if vjson.InheritsFrom != "" {
		inst.reportInstallProgress("loader", 2, "Перевірка базової версії...")
		parent, err := inst.ensureVersionInner(vjson.InheritsFrom)
		if err != nil {
			return nil, err
		}
		if vjson.MainClass == "" {
			vjson.MainClass = parent.MainClass
		}
		if vjson.Assets == "" {
			vjson.Assets = parent.Assets
		}
		if vjson.AssetIndex.URL == "" {
			vjson.AssetIndex = parent.AssetIndex
		}
	}

	clientPath := filepath.Join(vDir, versionID+".jar")
	needClientDownload := false
	if _, err := os.Stat(clientPath); os.IsNotExist(err) {
		needClientDownload = true
	} else if vjson.Downloads.Client.Sha1 != "" {
		if actual, err := fsutil.SHA1File(clientPath); err != nil || !strings.EqualFold(actual, vjson.Downloads.Client.Sha1) {
			inst.log(fmt.Sprintf("client.jar для %s пошкоджений або неповний — перекачую...", versionID))
			needClientDownload = true
		}
	}

	if needClientDownload {
		if inst.IsCancelRequested() {
			return nil, ErrInstallCancelled
		}
		if vjson.Downloads.Client.URL != "" {
			inst.log(fmt.Sprintf("Завантаження Minecraft %s...", versionID))
			inst.reportInstallProgress("client", 5, fmt.Sprintf("Завантаження Minecraft %s...", versionID))
			if err := inst.downloadFile(vjson.Downloads.Client.URL, clientPath, func(done, total int64) {
				pct := 5
				if total > 0 {
					pct = 5 + int(float64(done)*35/float64(total))
				}
				inst.reportInstallProgress("client", pct, fmt.Sprintf("Завантаження Minecraft %s... %d%%", versionID, pct))
			}, vjson.Downloads.Client.Sha1); err != nil {
				return nil, fmt.Errorf("download client: %w", err)
			}
		}
	}

	if err := inst.ensureLibraries(vjson); err != nil {
		return nil, err
	}

	if err := inst.ensureAssets(vjson); err != nil {
		inst.log(fmt.Sprintf("Попередження: assets: %v", err))
	}

	inst.reportInstallProgress("natives", 92, "Розпаковка нативок...")
	if err := inst.ensureNatives(vjson, versionID); err != nil {
		inst.log(fmt.Sprintf("Попередження: natives: %v", err))
	}
	inst.reportInstallProgress("natives", 100, "Minecraft встановлено")

	metaPath := filepath.Join(vDir, versionID+".json")
	metaData, _ := json.MarshalIndent(vjson, "", "  ")
	os.WriteFile(metaPath, metaData, 0644)

	return vjson, nil
}

// ResolveClientJar повертає шлях до клієнтського jar версії, включно з ланцюгом InheritsFrom.
func (inst *Installer) ResolveClientJar(vjson *VersionJSON) string {
	cur := vjson
	for cur != nil {
		vDir := filepath.Join(inst.baseDir, "versions", cur.ID)
		jar := filepath.Join(vDir, cur.ID+".jar")
		if _, err := os.Stat(jar); err == nil {
			return jar
		}
		if cur.InheritsFrom == "" {
			break
		}
		parent, err := inst.loadVersionFromDisk(cur.InheritsFrom)
		if err != nil {
			break
		}
		cur = parent
	}
	return ""
}

// ensureLoaderClientJar гарантує існування jar версії-лоадера — versions/<loader-id>/<loader-id>.jar.
func ensureLoaderClientJar(baseDir string, vjson *VersionJSON) error {
	if vjson == nil || vjson.ID == "" || vjson.InheritsFrom == "" {
		return nil
	}
	loaderJar := filepath.Join(baseDir, "versions", vjson.ID, vjson.ID+".jar")
	if fi, err := os.Stat(loaderJar); err == nil && fi.Size() > 0 {
		if zr, err := zip.OpenReader(loaderJar); err == nil {
			zr.Close()
			return nil
		}
		os.Remove(loaderJar)
	}
	src := ""
	chainSeen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if cur.ID == "" || chainSeen[cur.ID] {
			break
		}
		chainSeen[cur.ID] = true
		c := filepath.Join(baseDir, "versions", cur.ID, cur.ID+".jar")
		if _, err := os.Stat(c); err == nil {
			src = c
		}
	}
	if src == "" || src == loaderJar {
		return fmt.Errorf("не вдалося створити jar профілю лоадера %s: не знайдено клієнтський jar Minecraft. Спробуй «Переставити заново» збірку", vjson.ID)
	}
	if err := os.MkdirAll(filepath.Dir(loaderJar), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(loaderJar)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		os.Remove(loaderJar)
		return err
	}
	if zr, err := zip.OpenReader(loaderJar); err != nil {
		os.Remove(loaderJar)
		return fmt.Errorf("не вдалося створити jar профілю лоадера %s: %v", vjson.ID, err)
	} else {
		zr.Close()
	}
	return nil
}

// loadVersionFromDisk читає збережений version.json версії зі спільної бази (без мережі).
func (inst *Installer) loadVersionFromDisk(versionID string) (*VersionJSON, error) {
	metaPath := filepath.Join(inst.baseDir, "versions", versionID, versionID+".json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, err
	}
	var v VersionJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (inst *Installer) loadOrFetchVersion(versionID string) (*VersionJSON, error) {
	vDir := filepath.Join(inst.baseDir, "versions", versionID)
	metaPath := filepath.Join(vDir, versionID+".json")
	if data, err := os.ReadFile(metaPath); err == nil {
		var v VersionJSON
		if err := json.Unmarshal(data, &v); err == nil {
			return &v, nil
		}
	}

	vjson, err := inst.fetchVersionFromManifest(versionID)
	if err != nil {
		return nil, err
	}

	os.MkdirAll(vDir, 0755)
	data, _ := json.MarshalIndent(vjson, "", "  ")
	os.WriteFile(metaPath, data, 0644)

	return vjson, nil
}

// fetchVersionFromManifest якщо version.json з офіційного Mojang version_manifest_v2.
func (inst *Installer) fetchVersionFromManifest(versionID string) (*VersionJSON, error) {
	resp, err := inst.client.Get(manifestURL)
	if err != nil {
		return nil, fmt.Errorf("fetch manifest: %w", err)
	}
	defer resp.Body.Close()

	var manifest VersionManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, err
	}

	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == versionID {
			versionURL = v.URL
			break
		}
	}
	if versionURL == "" {
		return nil, fmt.Errorf("version %s not found", versionID)
	}

	resp2, err := inst.client.Get(versionURL)
	if err != nil {
		return nil, err
	}
	defer resp2.Body.Close()

	var vjson VersionJSON
	if err := json.NewDecoder(resp2.Body).Decode(&vjson); err != nil {
		return nil, err
	}

	return &vjson, nil
}

func (inst *Installer) ensureLibraries(vjson *VersionJSON) error {
	type libTask struct {
		idx     int
		libPath string
	}
	tasks := []libTask{}
	for i := range vjson.Libraries {
		lib := &vjson.Libraries[i]
		if !inst.shouldInclude(*lib) {
			continue
		}
		if lib.Downloads.Artifact.Path == "" && lib.Downloads.Classifiers != nil {
			continue
		}
		if isProcessorOutputLibrary(lib.Name) {
			continue
		}
		if !resolveLibraryArtifact(lib) || lib.Downloads.Artifact.Path == "" {
			continue
		}
		libPath := filepath.Join(inst.baseDir, "libraries", lib.Downloads.Artifact.Path)
		if _, err := os.Stat(libPath); err == nil {
			if inst.verifyExisting.Load() && lib.Downloads.Artifact.Sha1 != "" {
				actual, err := fsutil.SHA1File(libPath)
				if err != nil || !strings.EqualFold(actual, lib.Downloads.Artifact.Sha1) {
					inst.log(fmt.Sprintf("Бібліотека %s пошкоджена — перекачую...", lib.Name))
					tasks = append(tasks, libTask{idx: i, libPath: libPath})
				}
			}
			continue
		}
		tasks = append(tasks, libTask{idx: i, libPath: libPath})
	}

	total := len(tasks)
	done := 0
	report := func(name string) {
		done++
		pct := 40
		if total > 0 {
			pct = 40 + done*50/total
		}
		inst.reportInstallProgress("libraries", pct, fmt.Sprintf("Бібліотеки: %d/%d", done, total))
	}

	for _, t := range tasks {
		if inst.IsCancelRequested() {
			return ErrInstallCancelled
		}
		lib := &vjson.Libraries[t.idx]
		os.MkdirAll(filepath.Dir(t.libPath), 0755)
		if err := inst.downloadFile(lib.Downloads.Artifact.URL, t.libPath, lib.Downloads.Artifact.Sha1); err != nil {
			return fmt.Errorf("library %s: %w", lib.Name, err)
		}
		report(lib.Name)
	}

	for i := range vjson.Libraries {
		lib := &vjson.Libraries[i]
		if !inst.shouldInclude(*lib) || lib.Downloads.Classifiers == nil {
			continue
		}
		nativesKey := inst.getNativesKey()
		if nativesKey == "" {
			continue
		}
		classifier, ok := lib.Downloads.Classifiers[nativesKey]
		if !ok {
			continue
		}
		natPath := filepath.Join(inst.baseDir, "libraries", classifier.Path)
		if _, err := os.Stat(natPath); err == nil {
			continue
		}
		os.MkdirAll(filepath.Dir(natPath), 0755)
		if err := inst.downloadFile(classifier.URL, natPath, classifier.Sha1); err != nil {
			return fmt.Errorf("natives %s: %w", lib.Name, err)
		}
		report(lib.Name)
	}
	return nil
}

func (inst *Installer) ensureAssets(vjson *VersionJSON) error {
	assetsDir := filepath.Join(inst.baseDir, "assets")
	indexesDir := filepath.Join(assetsDir, "indexes")
	objectsDir := filepath.Join(assetsDir, "objects")
	os.MkdirAll(indexesDir, 0755)
	os.MkdirAll(objectsDir, 0755)

	indexID := vjson.Assets
	if indexID == "" {
		indexID = "legacy"
	}

	indexPath := filepath.Join(indexesDir, indexID+".json")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		if vjson.AssetIndex.URL == "" {
			return nil
		}
		if err := inst.downloadFile(vjson.AssetIndex.URL, indexPath); err != nil {
			return err
		}
	}

	return inst.ensureAssetObjects(indexPath, objectsDir)
}

// ensureAssetObjects завантажує всі об'єкти асетів (objects/<2>/<hash>) з індексу, яких ще немає на диску.
func (inst *Installer) ensureAssetObjects(indexPath, objectsDir string) error {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return err
	}
	var index struct {
		Objects map[string]struct {
			Hash string `json:"hash"`
			Size int64  `json:"size"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return fmt.Errorf("парсинг asset index: %w", err)
	}
	if len(index.Objects) == 0 {
		return nil
	}

	type assetEntry struct {
		dest string
		url  string
	}
	var toDownload []assetEntry
	for _, obj := range index.Objects {
		if obj.Hash == "" {
			continue
		}
		dest := filepath.Join(objectsDir, obj.Hash[:2], obj.Hash)
		if fi, err := os.Stat(dest); err == nil && fi.Size() == obj.Size {
			continue
		}
		toDownload = append(toDownload, assetEntry{
			dest: dest,
			url:  "https://resources.download.minecraft.net/" + obj.Hash[:2] + "/" + obj.Hash,
		})
	}
	if len(toDownload) == 0 {
		return nil
	}

	inst.log(fmt.Sprintf("Завантаження асетів: %d нових...", len(toDownload)))
	inst.reportInstallProgress("assets", 90, fmt.Sprintf("Асети: 0/%d", len(toDownload)))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var doneAssets int
	var firstErr error
	assetTotal := len(toDownload)
	for _, ae := range toDownload {
		wg.Add(1)
		go func(ae assetEntry) {
			defer crashguard.Recover("ensureAssetObjects")
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := inst.downloadFile(ae.url, ae.dest); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("asset %s: %w", ae.url, err)
				}
				mu.Unlock()
			}
			mu.Lock()
			doneAssets++
			d := doneAssets
			mu.Unlock()
			pct := 90
			if assetTotal > 0 {
				pct = 90 + d*9/assetTotal
			}
			inst.reportInstallProgress("assets", pct, fmt.Sprintf("Асети: %d/%d", d, assetTotal))
		}(ae)
	}
	wg.Wait()

	if firstErr != nil {
		inst.log(fmt.Sprintf("Попередження: деякі асети не завантажились: %v", firstErr))
	}
	return nil
}

// ensureNatives розпаковує natives-classifier jar (усіх версій ланцюга InheritsFrom) у теку natives/<versionID>.
func (inst *Installer) ensureNatives(vjson *VersionJSON, versionID string) error {
	nativesDir := filepath.Join(inst.baseDir, "versions", versionID, "natives")
	if err := os.MkdirAll(nativesDir, 0755); err != nil {
		return err
	}

	nativesKey := inst.getNativesKey()
	if nativesKey == "" {
		return nil
	}

	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(inst.baseDir) {
		if seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		for _, lib := range cur.Libraries {
			if cl := libraryClassifier(lib.Name); cl != "" {
				if !nativesClassifierMatches(cl) {
					continue
				}
				jarPath := filepath.Join(inst.baseDir, "libraries", lib.Downloads.Artifact.Path)
				if _, err := os.Stat(jarPath); err != nil {
					continue
				}
				if err := extractNativeJar(jarPath, nativesDir); err != nil {
					inst.log(fmt.Sprintf("Попередження: natives %s: %v", jarPath, err))
				}
				continue
			}
			if lib.Downloads.Classifiers == nil {
				continue
			}
			classifier, ok := lib.Downloads.Classifiers[nativesKey]
			if !ok || classifier.Path == "" {
				continue
			}
			jarPath := filepath.Join(inst.baseDir, "libraries", classifier.Path)
			if _, err := os.Stat(jarPath); err != nil {
				continue
			}
			if err := extractNativeJar(jarPath, nativesDir); err != nil {
				inst.log(fmt.Sprintf("Попередження: natives %s: %v", jarPath, err))
			}
		}
	}
	return nil
}

// extractNativeJar розпаковує з natives-jar лише файли нативок (.dll/.so/ .dylib/.jnilib), пропускаючи META-INF.
func extractNativeJar(jarPath, nativesDir string) error {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		if strings.HasPrefix(name, "META-INF/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".dll" && ext != ".so" && ext != ".dylib" && ext != ".jnilib" {
			continue
		}
		filename := f.Name
		if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(filename), ".jnilib") {
			filename = strings.TrimSuffix(filename, ".jnilib") + ".dylib"
		}
		dest := filepath.Join(nativesDir, filepath.Base(filename))
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dest)
		if err != nil {
			rc.Close()
			return err
		}
		_, cerr := io.Copy(out, rc)
		out.Close()
		rc.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

func (inst *Installer) shouldInclude(lib LibraryJSON) bool {
	return libraryAllowed(lib)
}

// libraryAllowed визначає, чи бібліотека дозволена на поточній платформі згідно з rules (allow/disallow + os).
func libraryAllowed(lib LibraryJSON) bool {
	if len(lib.Rules) == 0 {
		return true
	}
	allowed := false
	for _, rule := range lib.Rules {
		if rule.OS.Name == "" {
			allowed = rule.Action == "allow"
		} else if rule.OS.Name == runtime.GOOS {
			allowed = rule.Action == "allow"
		}
	}
	return allowed
}

func (inst *Installer) getNativesKey() string {
	return nativesBaseKey()
}

// downloadFile качає файл у dest.
func (inst *Installer) downloadFile(url, dest string, opts ...interface{}) error {
	var report func(done, total int64)
	var expectedSha1 string
	for _, o := range opts {
		switch v := o.(type) {
		case func(done, total int64):
			report = v
		case string:
			expectedSha1 = strings.ToLower(strings.TrimSpace(v))
		}
	}

	tmpPath := dest + ".part"
	var resumeFrom int64
	if fi, err := os.Stat(tmpPath); err == nil {
		resumeFrom = fi.Size()
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if resumeFrom > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
	}
	resp, err := inst.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode == 200 {
		resumeFrom = 0
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resumeFrom == 0 {
		flags |= os.O_TRUNC
	}
	out, err := os.OpenFile(tmpPath, flags, 0644)
	if err != nil {
		return err
	}
	if resumeFrom > 0 {
		if _, err := out.Seek(resumeFrom, io.SeekStart); err != nil {
			out.Close()
			return err
		}
	}

	keepPart := false
	defer func() {
		if !keepPart {
			os.Remove(tmpPath)
		}
	}()

	h := sha1.New()
	var w io.Writer = out
	if expectedSha1 != "" {
		w = io.MultiWriter(out, h)
		if resumeFrom > 0 {
			if pf, err := os.Open(tmpPath); err == nil {
				io.Copy(h, io.LimitReader(pf, resumeFrom))
				pf.Close()
			}
		}
	}

	total := resp.ContentLength
	if total > 0 && resumeFrom > 0 {
		total += resumeFrom
	}
	var done int64 = resumeFrom
	buf := make([]byte, 64*1024)
	for {
		if inst.IsCancelRequested() {
			out.Close()
			keepPart = true
			return ErrInstallCancelled
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				out.Close()
				return werr
			}
			done += int64(n)
			if report != nil {
				report(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}

	if expectedSha1 != "" {
		actual := hex.EncodeToString(h.Sum(nil))
		if actual != expectedSha1 {
			return fmt.Errorf("sha1 mismatch: очікував %s, отримав %s", expectedSha1, actual)
		}
	}

	return os.Rename(tmpPath, dest)
}

// compareVersions порівнює дві maven-версії сегмент за сегментом.
func compareVersions(a, b string) int {
	if a == b {
		return 0
	}
	as := splitVersionSegments(a)
	bs := splitVersionSegments(b)
	for i := 0; i < len(as) || i < len(bs); i++ {
		var av, bv string
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		if av == bv {
			continue
		}
		an, aok := segmentAsInt(av)
		bn, bok := segmentAsInt(bv)
		if aok && bok {
			if an != bn {
				if an > bn {
					return 1
				}
				return -1
			}
			continue
		}
		if av == "" {
			return -1
		}
		if bv == "" {
			return 1
		}
		if av < bv {
			return -1
		}
		return 1
	}
	return 0
}

// splitVersionSegments розбирає рядок версії на сегменти без відкидання нечислових частин.
func splitVersionSegments(v string) []string {
	if v == "" {
		return nil
	}
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '+' || r == '_'
	})
}

// segmentAsInt повертає числове значення сегмента версії й true.
func segmentAsInt(seg string) (int, bool) {
	if seg == "" {
		return 0, false
	}
	n := 0
	for _, ch := range seg {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		n = n*10 + int(ch-'0')
	}
	return n, true
}

// libraryGA повертає ключ "groupId:artifactId".
func libraryGA(name string) string {
	parts := strings.Split(name, ":")
	if len(parts) < 2 {
		return name
	}
	return parts[0] + ":" + parts[1]
}

// libraryClassifier витягує classifier з maven-координат "group:artifact:version[:classifier][@ext]".
func libraryClassifier(name string) string {
	parts := strings.Split(name, ":")
	if len(parts) < 4 {
		return ""
	}
	c := parts[3]
	if i := strings.IndexByte(c, '@'); i >= 0 {
		c = c[:i]
	}
	return c
}

// libraryKey — ключ дедупу бібліотек: "groupId:artifactId" з урахуванням classifier.
func libraryKey(name string) string {
	key := libraryGA(name)
	if cl := libraryClassifier(name); cl != "" {
		key += ":" + cl
	}
	return key
}

// nativesBaseKey — базова назва natives-classifier для поточної ОС (без суфікса архітектури).
func nativesBaseKey() string {
	switch runtime.GOOS {
	case "windows":
		return "natives-windows"
	case "linux":
		return "natives-linux"
	case "darwin":
		return "natives-osx"
	}
	return ""
}

// nativesClassifierMatches — чи natives-classifier відповідає поточній платформі (ОС + архітектура).
func nativesClassifierMatches(classifier string) bool {
	base := nativesBaseKey()
	if base == "" {
		return false
	}
	if classifier == base {
		return true
	}
	switch runtime.GOARCH {
	case "386":
		return classifier == base+"-x86"
	case "arm64":
		return classifier == base+"-arm64"
	case "arm":
		return classifier == base+"-arm"
	}
	return false
}

// libraryVersion повертає версійний сегмент maven-координат ("group:artifact:version") для порівняння.
func libraryVersion(name string) string {
	parts := strings.Split(name, ":")
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

// DetectFabricLibraryConflicts повертає людське попередження.
func DetectFabricLibraryConflicts(baseDir string, vjson *VersionJSON) []string {
	var chain []*VersionJSON
	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		chain = append(chain, cur)
	}

	type seenVersion struct {
		version string
		fromID  string
	}
	byGA := map[string][]seenVersion{}
	for i := len(chain) - 1; i >= 0; i-- {
		for _, lib := range chain[i].Libraries {
			ga := libraryGA(lib.Name)
			if !strings.HasPrefix(ga, "net.fabricmc:") &&
				!strings.HasPrefix(ga, "org.quiltmc:") &&
				ga != "org.ow2.asm:asm" &&
				!strings.HasPrefix(ga, "org.ow2.asm:asm-") {
				continue
			}
			v := libraryVersion(lib.Name)
			if v == "" {
				continue
			}
			dup := false
			for _, s := range byGA[ga] {
				if s.version == v {
					dup = true
					break
				}
			}
			if !dup {
				byGA[ga] = append(byGA[ga], seenVersion{version: v, fromID: chain[i].ID})
			}
		}
	}

	var warnings []string
	for ga, versions := range byGA {
		if len(versions) < 2 {
			continue
		}
		vs := make([]string, len(versions))
		for i, s := range versions {
			vs[i] = s.version + " (з " + s.fromID + ")"
		}
		warnings = append(warnings, fmt.Sprintf(
			"конфлікт версій бібліотеки %s: %s — лишиться лише одна на класшляху, це може спричинити TinyRemapper.handleConflicts при старті",
			ga, strings.Join(vs, ", "),
		))
	}
	sort.Strings(warnings)
	return warnings
}

// BuildClassPath збирає classpath з усього ланцюга InheritsFrom (loader + vanilla-батько).
func BuildClassPath(baseDir string, vjson *VersionJSON, versionID string) string {
	var parts []string

	var chain []*VersionJSON
	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		chain = append(chain, cur)
	}

	byGA := map[string]LibraryJSON{}
	var order []string

	for i := len(chain) - 1; i >= 0; i-- {
		for _, lib := range chain[i].Libraries {
			if lib.Downloads.Artifact.Path == "" {
				continue
			}
			if !libraryAllowed(lib) {
				continue
			}
			key := libraryKey(lib.Name)
			existing, ok := byGA[key]
			if !ok {
				byGA[key] = lib
				order = append(order, key)
				continue
			}
			if compareVersions(libraryVersion(lib.Name), libraryVersion(existing.Name)) >= 0 {
				byGA[key] = lib
			}
		}
	}

	for _, key := range order {
		lib := byGA[key]
		if cl := libraryClassifier(lib.Name); cl != "" && strings.HasPrefix(cl, "natives-") && !nativesClassifierMatches(cl) {
			continue
		}
		libPath := filepath.Join(baseDir, "libraries", lib.Downloads.Artifact.Path)
		parts = append(parts, libPath)

		if lib.Downloads.Classifiers != nil {
			for cl, c := range lib.Downloads.Classifiers {
				if nativesClassifierMatches(cl) {
					parts = append(parts, filepath.Join(baseDir, "libraries", c.Path))
				}
			}
		}
	}

	clientJar := filepath.Join(baseDir, "versions", versionID, versionID+".jar")
	if _, err := os.Stat(clientJar); os.IsNotExist(err) {
		for _, v := range chain {
			candidate := filepath.Join(baseDir, "versions", v.ID, v.ID+".jar")
			if _, err := os.Stat(candidate); err == nil {
				clientJar = candidate
				break
			}
		}
	}
	parts = append(parts, clientJar)

	return strings.Join(parts, string(os.PathListSeparator))
}

// inheritsFrom читає батьківський version.json зі спільної бази (без мережі) або повертає nil.
func (v *VersionJSON) inheritsFrom(baseDir string) *VersionJSON {
	if v == nil || v.InheritsFrom == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(baseDir, "versions", v.InheritsFrom, v.InheritsFrom+".json"))
	if err != nil {
		return nil
	}
	var parent VersionJSON
	if err := json.Unmarshal(data, &parent); err != nil {
		return nil
	}
	return &parent
}

// IsLoader повертає true, якщо версія є лоадер-профілем (має батьківську ванилла-версію).
func (v *VersionJSON) IsLoader() bool {
	return v != nil && v.InheritsFrom != ""
}

// EffectiveJavaMajor повертає major-версію Java.
func EffectiveJavaMajor(vjson *VersionJSON, baseDir string) int {
	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if cur.ID == "" || seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		if cur.JavaVersion.MajorVersion > 0 {
			return cur.JavaVersion.MajorVersion
		}
	}
	return 0
}

// EffectiveJavaComponent повертає назву Java component з version.json.
func EffectiveJavaComponent(vjson *VersionJSON, baseDir string) string {
	seen := map[string]bool{}
	for cur := vjson; cur != nil; cur = cur.inheritsFrom(baseDir) {
		if cur.ID == "" || seen[cur.ID] {
			break
		}
		seen[cur.ID] = true
		if cur.JavaVersion.Component != "" {
			return cur.JavaVersion.Component
		}
	}
	return ""
}

func GetAssetIndexPath(baseDir, versionID string) string {
	return filepath.Join(baseDir, "assets", "indexes", versionID+".json")
}
