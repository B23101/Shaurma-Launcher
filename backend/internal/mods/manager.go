package mods

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/fsutil"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/model"
)

const disabledSuffix = ".jar.disabled"
const legacyDisabledPrefix = ".disabled."

type Manager struct {
	cacheDir string
}

func NewManager() *Manager {
	return &Manager{}
}

// SetCacheDir підключає службову теку лаунчера для персистентного кешу хешів SHA1 (sha1cache_persist.go).
func (m *Manager) SetCacheDir(dir string) {
	m.cacheDir = dir
}

type jarCacheKey struct {
	path  string
	size  int64
	mtime int64
}

type jarMeta struct {
	ID          string
	Name        string
	Version     string
	at          time.Time
	Description string
	Author      string
	LoaderType  string
	Loaders     []string
	IconData    string
	IconPath    string
	Depends     []string
	Provides    []string
	Environment string
}

var (
	jarMetaCacheMu sync.Mutex
	jarMetaCache   = map[jarCacheKey]*jarMeta{}

	modSha1CacheMu sync.Mutex
	modSha1Cache   = map[jarCacheKey]string{}
)

// scanWorkers — скільки jar-ів обробляти паралельно під час скану (SHA1 + розбір метаданих). Половина ядер
// лишається інтерфейсу та іншим програмам.
var scanWorkers = min(max(runtime.NumCPU()/2, 2), 8)

func cacheKey(path string) (jarCacheKey, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return jarCacheKey{}, false
	}
	return jarCacheKey{path: path, size: info.Size(), mtime: info.ModTime().Unix()}, true
}

// ListMods — короткий список модів без метаданих.
func (m *Manager) ListMods(modsDir string) ([]model.ModEntry, error) {
	if err := os.MkdirAll(modsDir, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil, err
	}
	migrateLegacyDisabled(modsDir, entries)
	FixUnsafeFileNames(modsDir)
	entries, _ = os.ReadDir(modsDir)

	mods := make([]model.ModEntry, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		enabled := true
		fileName := name
		if strings.HasSuffix(name, disabledSuffix) {
			enabled = false
			fileName = strings.TrimSuffix(name, ".disabled")
		} else if !strings.HasSuffix(name, ".jar") {
			continue
		}
		mod := model.ModEntry{
			FileName: name,
			Name:     strings.TrimSuffix(fileName, ".jar"),
			Enabled:  enabled,
		}
		if meta := m.readJarCached(filepath.Join(modsDir, name)); meta != nil {
			mod.ID = meta.ID
			mod.Name = meta.Name
			mod.Version = meta.Version
		}
		mods = append(mods, mod)
	}
	return mods, nil
}

func (m *Manager) ScanModsFull(modsDir string) ([]model.ModEntry, error) {
	key := filepath.Clean(modsDir)
	scanFlightMu.Lock()
	if c, ok := scanFlight[key]; ok {
		scanFlightMu.Unlock()
		<-c.done
		if c.err != nil {
			return nil, c.err
		}
		out := make([]model.ModEntry, len(c.res))
		copy(out, c.res)
		return out, nil
	}
	c := &scanCall{done: make(chan struct{})}
	scanFlight[key] = c
	scanFlightMu.Unlock()
	func() {
		defer func() {
			if r := recover(); r != nil {
				c.err = fmt.Errorf("scan mods: %v", r)
			}
			scanFlightMu.Lock()
			delete(scanFlight, key)
			scanFlightMu.Unlock()
			close(c.done)
		}()
		c.res, c.err = m.scanModsFull(modsDir)
	}()
	if c.err != nil {
		return nil, c.err
	}
	out := make([]model.ModEntry, len(c.res))
	copy(out, c.res)
	return out, nil
}

type scanCall struct {
	done chan struct{}
	res  []model.ModEntry
	err  error
}

var (
	scanFlightMu sync.Mutex
	scanFlight   = map[string]*scanCall{}
)

func (m *Manager) scanModsFull(modsDir string) ([]model.ModEntry, error) {
	if err := os.MkdirAll(modsDir, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil, err
	}
	migrateLegacyDisabled(modsDir, entries)
	FixUnsafeFileNames(modsDir)
	entries, _ = os.ReadDir(modsDir)

	type scanJob struct {
		name     string
		full     string
		enabled  bool
		fileName string
	}
	jobs := make([]scanJob, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		enabled := true
		fileName := name
		if strings.HasSuffix(name, disabledSuffix) {
			enabled = false
			fileName = strings.TrimSuffix(name, ".disabled")
		} else if !strings.HasSuffix(name, ".jar") {
			continue
		}
		jobs = append(jobs, scanJob{name: name, full: filepath.Join(modsDir, name), enabled: enabled, fileName: fileName})
	}

	mods := make([]model.ModEntry, len(jobs))
	for i := range jobs {
		j := jobs[i]
		mods[i] = model.ModEntry{
			FileName: j.name,
			Name:     strings.TrimSuffix(j.fileName, ".jar"),
			Enabled:  j.enabled,
		}
		if info, err := os.Stat(j.full); err == nil {
			mods[i].InstalledDate = info.ModTime().Format(time.RFC3339)
			mods[i].FileSize = info.Size()
		}
	}

	workers := scanWorkers
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers > 0 {
		var wg sync.WaitGroup
		sem := make(chan struct{}, workers)
		for i := range jobs {
			j := jobs[i]
			wg.Add(1)
			sem <- struct{}{}
			go func(idx int, job scanJob) {
				defer crashguard.Recover("scanModsFull")
				defer wg.Done()
				defer func() { <-sem }()
				sha := m.Sha1Of(job.full)
				meta := m.readJarCached(job.full)
				if meta != nil {
					mods[idx].ID = meta.ID
					mods[idx].Name = meta.Name
					mods[idx].Version = meta.Version
					mods[idx].Description = meta.Description
					mods[idx].Author = meta.Author
					mods[idx].Loader = meta.LoaderType
					mods[idx].Loaders = meta.Loaders
					mods[idx].IconData = meta.IconData
					mods[idx].DependsOn = meta.Depends
					mods[idx].Provides = meta.Provides
					mods[idx].Environment = meta.Environment
				}
				mods[idx].Sha1 = sha
			}(i, j)
		}
		wg.Wait()
	}
	m.FlushSha1Cache(modsDir)
	m.FlushMetaCache(modsDir)
	sort.Slice(mods, func(i, j int) bool {
		return mods[i].InstalledDate < mods[j].InstalledDate
	})
	return mods, nil
}

// IconDataOf повертає data-URL вбудованої іконки jar.
func (m *Manager) IconDataOf(jarPath string) string {
	meta := m.readJarCached(jarPath)
	if meta == nil {
		return ""
	}
	return meta.IconData
}

// readJarCached повертає метадані jar (з кешу, якщо файл не змінювався).
func (m *Manager) readJarCached(path string) *jarMeta {
	key, ok := cacheKey(path)
	if !ok {
		return nil
	}
	m.loadDiskMetaCache(filepath.Dir(path))
	jarMetaCacheMu.Lock()
	if c, hit := jarMetaCache[key]; hit {
		jarMetaCacheMu.Unlock()
		return c
	}
	jarMetaCacheMu.Unlock()

	meta := parseJar(path)
	markMetaCacheDirty(filepath.Dir(path))
	jarMetaCacheMu.Lock()
	jarMetaCache[key] = meta
	meta.at = time.Now()
	pruneJarMetaCacheLocked(time.Now().Add(-30*time.Minute), 512)
	jarMetaCacheMu.Unlock()
	return meta
}

// ModIdentity — mod-id мода з jar-файлу для звірки з білим списком (internal/whitelist).
type ModIdentity struct {
	ID       string
	Provides []string
}

// ModIdentityOf повертає mod-id локального jar-файлу.
func (m *Manager) ModIdentityOf(jarPath string) ModIdentity {
	meta := m.readJarCached(jarPath)
	if meta == nil {
		return ModIdentity{}
	}
	return ModIdentity{ID: meta.ID, Provides: meta.Provides}
}

// Sha1Of рахує SHA1 файлу мода з кешем за (розмір, mtime) — порожній рядок, якщо файл не читається.
func (m *Manager) Sha1Of(path string) string {
	key, ok := cacheKey(path)
	if !ok {
		return ""
	}
	m.loadDiskSha1Cache(filepath.Dir(path))

	modSha1CacheMu.Lock()
	if h, hit := modSha1Cache[key]; hit {
		modSha1CacheMu.Unlock()
		return h
	}
	modSha1CacheMu.Unlock()

	h, err := fsutil.SHA1File(path)
	if err != nil {
		return ""
	}
	modSha1CacheMu.Lock()
	modSha1Cache[key] = h
	modSha1CacheMu.Unlock()
	markSha1CacheDirty(filepath.Dir(path))
	return h
}

// PruneModSha1Cache вичищає записи старші cutoff.
func PruneModSha1Cache(cutoff time.Time) {
	modSha1CacheMu.Lock()
	pruned := len(modSha1Cache) > 4096
	if pruned {
		modSha1Cache = map[jarCacheKey]string{}
	}
	modSha1CacheMu.Unlock()

	if pruned {
		resetDiskSha1CacheLoadedFlags()
	}
}

// PruneJarMetaCache вичищає записи старші cutoff — викликається з фонових очисток лаунчера.
func PruneJarMetaCache(cutoff time.Time) {
	jarMetaCacheMu.Lock()
	for k, e := range jarMetaCache {
		if e.at.Before(cutoff) {
			delete(jarMetaCache, k)
		}
	}
	jarMetaCacheMu.Unlock()
	resetDiskMetaCacheLoadedFlags()
}

// jarMetaCacheMaxBytes — бюджет пам'яті кешу метаданих за вагою, а не за кількістю записів.
const jarMetaCacheMaxBytes = 8 << 20

// pruneJarMetaCacheLocked тримає кеш компактним.
func pruneJarMetaCacheLocked(cutoff time.Time, minKeep int) {
	if len(jarMetaCache) > minKeep {
		for k, e := range jarMetaCache {
			if e.at.Before(cutoff) {
				delete(jarMetaCache, k)
			}
			if len(jarMetaCache) <= minKeep {
				break
			}
		}
	}

	total := 0
	for _, e := range jarMetaCache {
		total += jarMetaSize(e)
	}
	if total <= jarMetaCacheMaxBytes {
		return
	}

	type aged struct {
		key jarCacheKey
		at  time.Time
	}
	order := make([]aged, 0, len(jarMetaCache))
	for k, e := range jarMetaCache {
		order = append(order, aged{k, e.at})
	}
	sort.Slice(order, func(i, j int) bool { return order[i].at.Before(order[j].at) })
	for _, o := range order {
		if total <= jarMetaCacheMaxBytes {
			return
		}
		if e, ok := jarMetaCache[o.key]; ok {
			total -= jarMetaSize(e)
			delete(jarMetaCache, o.key)
		}
	}
}

// jarMetaSize — приблизна вага запису кешу в байтах.
func jarMetaSize(m *jarMeta) int {
	if m == nil {
		return 0
	}
	n := len(m.IconData) + len(m.Description) + len(m.Name) + len(m.ID) +
		len(m.Version) + len(m.Author) + len(m.IconPath)
	for _, d := range m.Depends {
		n += len(d)
	}
	for _, p := range m.Provides {
		n += len(p)
	}
	return n + 128
}

func migrateLegacyDisabled(modsDir string, entries []os.DirEntry) {
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, legacyDisabledPrefix) && strings.HasSuffix(name, ".jar") {
			newName := strings.TrimPrefix(name, legacyDisabledPrefix)
			if strings.HasSuffix(newName, ".jar") {
				newName = newName[:len(newName)-len(".jar")] + disabledSuffix
			}
			if newName != name {
				_ = os.Rename(filepath.Join(modsDir, name), filepath.Join(modsDir, newName))
			}
		}
	}

	fresh, err := os.ReadDir(modsDir)
	if err != nil {
		return
	}
	for _, e := range fresh {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, disabledSuffix+disabledSuffix[len(".jar"):]) {
			continue
		}
		base := name
		for strings.HasSuffix(base, ".disabled") {
			base = strings.TrimSuffix(base, ".disabled")
		}
		if !strings.HasSuffix(base, ".jar") {
			continue
		}
		target := base + ".disabled"
		if _, err := os.Stat(filepath.Join(modsDir, target)); err == nil {
			continue
		}
		_ = os.Rename(filepath.Join(modsDir, name), filepath.Join(modsDir, target))
	}
}

// SHA1 НЕ рахується під час сканування — це читання всього файлу (гігабайти на великих збірках).
func parseJar(jarPath string) *jarMeta {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return &jarMeta{ID: baseNameNoExt(jarPath), Name: baseNameNoExt(jarPath), Version: "unknown", LoaderType: "unknown"}
	}
	defer zr.Close()

	primary := parseZipMeta(zr.File, jarPath)
	if primary == nil {
		if nested := embeddedModFiles(zr.File); nested != nil {
			primary = parseZipMeta(nested, jarPath)
		}
	}
	if primary == nil {
		if pm := parsePluginMeta(zr); pm != nil {
			attachIcon(zr.File, pm)
			return pm
		}
	}
	if primary == nil {
		primary = jarJarModMeta(zr.File, jarPath)
	}
	if primary == nil {
		return &jarMeta{ID: baseNameNoExt(jarPath), Name: baseNameNoExt(jarPath), Version: "unknown", LoaderType: "unknown"}
	}
	return primary
}

// parseZipMeta розбирає всі формати метаданих мода серед files.
func parseZipMeta(files []*zip.File, jarPath string) *jarMeta {
	var primary *jarMeta
	loaderSet := map[string]bool{}
	var loaderOrder []string
	addLoaders := func(ls []string) {
		for _, l := range ls {
			if l != "" && !loaderSet[l] {
				loaderSet[l] = true
				loaderOrder = append(loaderOrder, l)
			}
		}
	}
	setPrimary := func(meta *jarMeta) {
		if meta == nil {
			return
		}
		addLoaders(meta.Loaders)
		if primary == nil {
			primary = meta
		}
	}

	for _, f := range files {
		if f.Name == "META-INF/neoforge.mods.toml" || f.Name == "META-INF/mods.toml" {
			setPrimary(parseModsToml(f, jarPath))
		}
	}
	for _, f := range files {
		if f.Name == "fabric.mod.json" {
			setPrimary(parseFabricJSON(f, jarPath))
		}
	}
	for _, f := range files {
		if f.Name == "quilt.mod.json" {
			setPrimary(parseQuiltJSON(f, jarPath))
		}
	}
	for _, f := range files {
		if f.Name == "mcmod.info" {
			setPrimary(parseMcmodInfo(f, jarPath))
		}
	}
	if primary == nil {
		return nil
	}
	primary.Loaders = loaderOrder
	primary.Version = resolveVersionPlaceholder(primary.Version, files, jarPath)
	attachIcon(files, primary)
	return primary
}

// resolveVersionPlaceholder — версія-заглушка збірки (Forge: version="${file.jarVersion}", Fabric: "${version}")
// означає «візьми з MANIFEST.MF». Тоді — Implementation-Version, інакше версія з назви файлу.
func resolveVersionPlaceholder(version string, files []*zip.File, jarPath string) string {
	if !strings.Contains(version, "${") {
		return version
	}
	for _, f := range files {
		if f.Name != "META-INF/MANIFEST.MF" {
			continue
		}
		if rc, err := f.Open(); err == nil {
			raw, _ := io.ReadAll(io.LimitReader(rc, 64<<10))
			rc.Close()
			if v := manifestValue(string(raw), "Implementation-Version"); v != "" && !strings.Contains(v, "${") {
				return v
			}
		}
		break
	}
	if v := versionFromFileName(jarPath); v != "" {
		return v
	}
	return "unknown"
}

// versionFromFileName — остання частина назви через «-», що починається з цифри і має крапку:
// "ParCool-1.20.1-3.4.0.7.jar" → "3.4.0.7".
func versionFromFileName(jarPath string) string {
	parts := strings.Split(strings.TrimSuffix(baseNameNoExt(jarPath), ".disabled"), "-")
	for i := len(parts) - 1; i > 0; i-- {
		p := parts[i]
		if p != "" && p[0] >= '0' && p[0] <= '9' && strings.Contains(p, ".") {
			return p
		}
	}
	return ""
}

// maxEmbeddedModJar — межа розміру вкладеного jar, який читаємо в пам'ять.
const maxEmbeddedModJar = 32 << 20

// embeddedModFiles повертає вміст вкладеного jar з MANIFEST.MF (Embedded-Dependencies-Mod) або nil.
func embeddedModFiles(files []*zip.File) []*zip.File {
	var manifest *zip.File
	for _, f := range files {
		if f.Name == "META-INF/MANIFEST.MF" {
			manifest = f
			break
		}
	}
	if manifest == nil {
		return nil
	}
	rc, err := manifest.Open()
	if err != nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(rc, 64<<10))
	rc.Close()
	if err != nil {
		return nil
	}
	nestedPath := manifestValue(string(raw), "Embedded-Dependencies-Mod")
	if nestedPath == "" {
		return nil
	}
	for _, f := range files {
		if f.Name == nestedPath {
			return nestedJarFiles(f)
		}
	}
	return nil
}

// nestedJarFiles — вміст jar, вкладеного в інший jar.
func nestedJarFiles(f *zip.File) []*zip.File {
	if f.UncompressedSize64 > maxEmbeddedModJar {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxEmbeddedModJar))
	if err != nil {
		return nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	return zr.File
}

// jarJarModMeta — метадані обгортки, у якої сам мод лежить у META-INF/jarjar (Sinytra Connector, Kotlin for Forge).
// Беремо лише вкладений jar, названий модом: інакше бібліотека видавала б себе за мод, який просто несе з собою.
func jarJarModMeta(files []*zip.File, jarPath string) *jarMeta {
	for _, f := range files {
		name := strings.ToLower(f.Name)
		if !strings.HasPrefix(name, "meta-inf/jarjar/") || !strings.HasSuffix(name, ".jar") || !strings.Contains(name[len("meta-inf/jarjar/"):], "mod") {
			continue
		}
		if nested := nestedJarFiles(f); nested != nil {
			if meta := parseZipMeta(nested, jarPath); meta != nil {
				return meta
			}
		}
	}
	return nil
}

// manifestValue читає значення ключа з MANIFEST.MF з урахуванням перенесення довгих рядків.
func manifestValue(manifest, key string) string {
	manifest = strings.ReplaceAll(manifest, "\r\n", "\n")
	manifest = strings.ReplaceAll(manifest, "\n ", "")
	prefix := key + ":"
	for _, line := range strings.Split(manifest, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func baseNameNoExt(path string) string {
	name := path
	if idx := strings.LastIndexAny(path, `/\\`); idx >= 0 {
		name = path[idx+1:]
	}
	return strings.TrimSuffix(name, ".jar")
}

// Виключаємо лише те.
var excludedDeps = map[string]bool{
	"minecraft": true, "fabricloader": true,
	"java": true, "quilt_loader": true,
}

type fabricModJSON struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Icon        json.RawMessage   `json:"icon"`
	Authors     []json.RawMessage `json:"authors"`
	Depends     map[string]any    `json:"depends"`
	Environment string            `json:"environment"`
	Provides    []string          `json:"provides"`
}

func parseFabricJSON(f *zip.File, jarPath string) *jarMeta {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var meta fabricModJSON
	if json.NewDecoder(rc).Decode(&meta) != nil {
		return nil
	}
	name := meta.Name
	if name == "" {
		name = meta.ID
	}
	author := ""
	if len(meta.Authors) > 0 {
		var s string
		if json.Unmarshal(meta.Authors[0], &s) == nil {
			author = s
		} else {
			var obj struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(meta.Authors[0], &obj) == nil {
				author = obj.Name
			}
		}
	}
	id := meta.ID
	if id == "" {
		id = baseNameNoExt(jarPath)
	}
	var deps []string
	for key := range meta.Depends {
		if key == id || excludedDeps[key] {
			continue
		}
		deps = append(deps, key)
	}
	version := meta.Version
	if version == "" {
		version = "unknown"
	}
	loaderType := "fabric"
	loaders := []string{"fabric"}
	if strings.HasPrefix(id, "quilt") {
		loaderType, loaders = "quilt", []string{"quilt"}
	}
	env := strings.ToLower(strings.TrimSpace(meta.Environment))
	return &jarMeta{
		ID: id, Name: name, Version: version, Description: meta.Description,
		Author: author, LoaderType: loaderType, Loaders: loaders, Depends: deps,
		IconPath: fabricIconPath(meta.Icon), Provides: meta.Provides,
		Environment: env,
	}
}

// fabricIconPath дістає шлях іконки з поля "icon" fabric.mod.json.
func fabricIconPath(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return s
	}
	var sizes map[string]string
	if json.Unmarshal(raw, &sizes) == nil && len(sizes) > 0 {
		bestSize, bestPath := -1, ""
		for k, v := range sizes {
			n, err := strconv.Atoi(k)
			if err == nil && n > bestSize {
				bestSize, bestPath = n, v
			}
		}
		return bestPath
	}
	return ""
}

// Формат Quilt відрізняється від Fabric.
type quiltDependEntry struct {
	raw json.RawMessage
}

func (q *quiltDependEntry) UnmarshalJSON(b []byte) error {
	q.raw = append([]byte(nil), b...)
	return nil
}

type quiltModJSON struct {
	QuiltLoader struct {
		ID       string `json:"id"`
		Version  string `json:"version"`
		Metadata struct {
			Name         string          `json:"name"`
			Description  string          `json:"description"`
			Icon         json.RawMessage `json:"icon"`
			Contributors json.RawMessage `json:"contributors"`
		} `json:"metadata"`
		Depends []quiltDependEntry `json:"depends"`
	} `json:"quilt_loader"`
}

// excludedQuiltDeps — псевдо-залежності, завжди присутні за визначенням (сам лоадер, гра, Java).
var excludedQuiltDeps = map[string]bool{
	"quilt_loader": true, "minecraft": true, "java": true,
}

func parseQuiltJSON(f *zip.File, jarPath string) *jarMeta {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var meta quiltModJSON
	if json.NewDecoder(rc).Decode(&meta) != nil {
		return nil
	}
	id := meta.QuiltLoader.ID
	if id == "" {
		id = baseNameNoExt(jarPath)
	}
	name := meta.QuiltLoader.Metadata.Name
	if name == "" {
		name = id
	}
	version := meta.QuiltLoader.Version
	if version == "" {
		version = "unknown"
	}
	var deps []string
	for _, entry := range meta.QuiltLoader.Depends {
		var depID string
		var optional bool
		var asString string
		if json.Unmarshal(entry.raw, &asString) == nil {
			depID = asString
		} else {
			var asObj struct {
				ID       string `json:"id"`
				Optional bool   `json:"optional"`
			}
			if json.Unmarshal(entry.raw, &asObj) == nil {
				depID = asObj.ID
				optional = asObj.Optional
			}
		}
		if depID == "" || optional || depID == id || excludedQuiltDeps[depID] {
			continue
		}
		deps = append(deps, depID)
	}
	return &jarMeta{
		ID: id, Name: name, Version: version, Description: meta.QuiltLoader.Metadata.Description,
		LoaderType: "quilt", Loaders: []string{"quilt"}, Depends: deps,
		IconPath: fabricIconPath(meta.QuiltLoader.Metadata.Icon),
	}
}

// Пари «ключ = значення» з mods.toml (Forge, NeoForge): рядок у подвійних чи одинарних лапках або true/false.
var tomlKeyReDouble = regexp.MustCompile(`(?m)^\s*([a-zA-Z0-9_]+)\s*=\s*"(.*?)"`)
var tomlKeyReSingle = regexp.MustCompile(`(?m)^\s*([a-zA-Z0-9_]+)\s*=\s*'(.*?)'`)
var tomlBoolReDouble = regexp.MustCompile(`(?m)^\s*([a-zA-Z0-9_]+)\s*=\s*(true|false)\s*(?:#.*)?$`)

// tomlBlockHeaderRe знаходить заголовок будь-якого TOML-блоку виду [[щось]] або [щось] (не лише dependencies).
var tomlBlockHeaderRe = regexp.MustCompile(`(?m)^\s*\[\[?([^\]]+)\]\]?\s*(?:#.*)?$`)

// tomlKeyValues парсить прості "key = value" (рядки/булі) у межах [start,end) рядка s.
func tomlKeyValues(s string, start, end int) map[string]string {
	body := s[start:end]
	vals := map[string]string{}
	for _, m := range tomlKeyReDouble.FindAllStringSubmatch(body, -1) {
		if _, ok := vals[m[1]]; !ok {
			vals[m[1]] = m[2]
		}
	}
	for _, m := range tomlKeyReSingle.FindAllStringSubmatch(body, -1) {
		if _, ok := vals[m[1]]; !ok {
			vals[m[1]] = m[2]
		}
	}
	for _, m := range tomlBoolReDouble.FindAllStringSubmatch(body, -1) {
		if _, ok := vals[m[1]]; !ok {
			vals[m[1]] = m[2]
		}
	}
	return vals
}

func parseModsToml(f *zip.File, jarPath string) *jarMeta {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil
	}
	s := string(data)

	headers := tomlBlockHeaderRe.FindAllStringSubmatchIndex(s, -1)
	type block struct {
		name      string
		bodyStart int
		bodyEnd   int
	}
	blocks := make([]block, 0, len(headers))
	for i, h := range headers {
		name := s[h[2]:h[3]]
		bodyStart := h[1]
		bodyEnd := len(s)
		if i+1 < len(headers) {
			bodyEnd = headers[i+1][0]
		}
		blocks = append(blocks, block{name: name, bodyStart: bodyStart, bodyEnd: bodyEnd})
	}

	var vals map[string]string
	for _, b := range blocks {
		if b.name == "mods" {
			vals = tomlKeyValues(s, b.bodyStart, b.bodyEnd)
			break
		}
	}
	if vals == nil {
		vals = map[string]string{}
	}

	name := vals["displayName"]
	if name == "" {
		name = vals["name"]
	}
	if name == "" {
		name = vals["modId"]
	}
	if name == "" {
		name = baseNameNoExt(jarPath)
	}

	selfID := vals["modId"]

	depsExcluded := map[string]bool{"forge": true, "neoforge": true, "minecraft": true}
	if selfID != "" {
		depsExcluded[selfID] = true
	}
	seenDeps := map[string]bool{}
	var deps []string
	for _, b := range blocks {
		if !strings.HasPrefix(b.name, "dependencies.") {
			continue
		}
		bvals := tomlKeyValues(s, b.bodyStart, b.bodyEnd)
		depID := bvals["modId"]
		if depID == "" || depsExcluded[depID] || seenDeps[depID] {
			continue
		}
		mandatory := bvals["mandatory"] == "true" || bvals["type"] == "required"
		if mandatory {
			deps = append(deps, depID)
			seenDeps[depID] = true
		}
	}

	version := vals["version"]
	if version == "" {
		version = "unknown"
	}
	loaderType := "forge"
	if strings.Contains(f.Name, "neoforge") {
		loaderType = "neoforge"
	}
	return &jarMeta{
		ID: selfID, Name: name, Version: version,
		Description: vals["description"], Author: vals["authors"],
		LoaderType: loaderType, Loaders: []string{loaderType}, Depends: deps,
		IconPath: vals["logoFile"],
	}
}

func parseMcmodInfo(f *zip.File, jarPath string) *jarMeta {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var list []struct {
		ModID        string   `json:"modid"`
		Name         string   `json:"name"`
		Version      string   `json:"version"`
		Description  string   `json:"description"`
		AuthorList   []string `json:"authorList"`
		RequiredMods []string `json:"requiredMods"`
	}
	if json.NewDecoder(rc).Decode(&list) != nil || len(list) == 0 {
		return nil
	}
	m := list[0]
	author := ""
	if len(m.AuthorList) > 0 {
		author = m.AuthorList[0]
	}
	name := m.Name
	if name == "" {
		name = m.ModID
	}
	version := m.Version
	if version == "" {
		version = "unknown"
	}
	depsExcluded := map[string]bool{"forge": true, "minecraft": true, "mcp": true, "fml": true}
	if m.ModID != "" {
		depsExcluded[m.ModID] = true
	}
	var deps []string
	for _, raw := range m.RequiredMods {
		depID := raw
		if i := strings.IndexByte(depID, '@'); i >= 0 {
			depID = depID[:i]
		}
		depID = strings.TrimSpace(depID)
		if depID == "" || depsExcluded[depID] {
			continue
		}
		deps = append(deps, depID)
	}
	return &jarMeta{
		ID: m.ModID, Name: name, Version: version, Description: m.Description,
		Author: author, LoaderType: "forge", Loaders: []string{"forge"}, Depends: deps,
	}
}

// attachIcon шукає іконку мода в zip і кодує в data URL (base64).
func attachIcon(files []*zip.File, meta *jarMeta) {
	if meta.IconPath != "" {
		want := strings.TrimPrefix(meta.IconPath, "/")
		for _, f := range files {
			if f.Name == want || f.Name == meta.IconPath {
				if data := readZipFileDataURL(f); data != "" {
					meta.IconData = data
					return
				}
			}
		}
		wantLower := strings.ToLower(want)
		for _, f := range files {
			if strings.ToLower(f.Name) == wantLower {
				if data := readZipFileDataURL(f); data != "" {
					meta.IconData = data
					return
				}
			}
		}
		if base := filepath.Base(want); base != "" && !strings.Contains(want, "/") {
			baseLower := strings.ToLower(base)
			for _, f := range files {
				if strings.ToLower(filepath.Base(f.Name)) == baseLower {
					if data := readZipFileDataURL(f); data != "" {
						meta.IconData = data
						return
					}
				}
			}
		}
	}
	for _, f := range files {
		if f.Name == "pack.png" || f.Name == "icon.png" {
			if data := readZipFileDataURL(f); data != "" {
				meta.IconData = data
				return
			}
		}
	}
	if meta.ID != "" {
		want := "assets/" + strings.ToLower(meta.ID) + "/icon.png"
		for _, f := range files {
			if strings.ToLower(f.Name) == want {
				if data := readZipFileDataURL(f); data != "" {
					meta.IconData = data
					return
				}
			}
		}
	}
}

// ToggleMod вмикає/вимикає мод у теці mods/.
func (m *Manager) ToggleMod(modsDir, fileName string, enabled bool) error {
	base := fileName
	for strings.HasSuffix(base, ".disabled") {
		base = strings.TrimSuffix(base, ".disabled")
	}

	cur := ""
	curEnabled := false
	candidates := []struct {
		name    string
		enabled bool
	}{
		{base, true},
		{base + ".disabled", false},
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(modsDir, c.name)); err == nil {
			cur, curEnabled = c.name, c.enabled
			break
		}
	}
	if cur == "" {
		for _, tail := range []string{".disabled.disabled", ".disabled.disabled.disabled"} {
			if _, err := os.Stat(filepath.Join(modsDir, base+tail)); err == nil {
				cur, curEnabled = base+tail, false
				break
			}
		}
	}
	if cur == "" {
		return os.ErrNotExist
	}
	if curEnabled == enabled {
		return nil
	}
	target := base + ".disabled"
	if enabled {
		target = base
	}
	return os.Rename(filepath.Join(modsDir, cur), filepath.Join(modsDir, target))
}

func (m *Manager) DisableMod(modsDir, fileName string) error {
	return m.ToggleMod(modsDir, fileName, false)
}

func (m *Manager) ResolveJarPath(modsDir, fileName string) string {
	if strings.HasSuffix(fileName, disabledSuffix) {
		return filepath.Join(modsDir, fileName)
	}
	if strings.HasSuffix(fileName, ".jar") {
		return filepath.Join(modsDir, fileName)
	}
	return filepath.Join(modsDir, fileName+".jar")
}

// DeleteMod видаляє файл мода (і його .disabled-двійник, якщо є).
func (m *Manager) DeleteMod(modsDir, fileName string) error {
	paths := []string{filepath.Join(modsDir, fileName)}
	if strings.HasSuffix(fileName, ".jar") {
		paths = append(paths, filepath.Join(modsDir, fileName+".disabled"))
	} else if strings.HasSuffix(fileName, disabledSuffix) {
		paths = append(paths, filepath.Join(modsDir, strings.TrimSuffix(fileName, ".disabled")))
	}
	var firstErr error
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// options.txt зберігає бінди модів як key_key.<modid>.<name>.
type KeyBindLabel struct {
	Bind     string `json:"bind"`
	ModID    string `json:"modId"`
	ModName  string `json:"modName"`
	Label    string `json:"label"`
	Category string `json:"category,omitempty"`
}

// KeyBindLabels повертає справжні перекладені підписи для переданих ключів options.txt.
func (m *Manager) KeyBindLabels(modsDir string, bindKeys []string, lang string) map[string]KeyBindLabel {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		lang = "en_us"
	}

	byMod := map[string][]string{}
	for _, k := range bindKeys {
		id := modIDFromBindKey(k)
		if id == "" {
			continue
		}
		byMod[id] = append(byMod[id], k)
	}
	if len(byMod) == 0 {
		return map[string]KeyBindLabel{}
	}

	jarByModID := m.findModJarsByID(modsDir, byMod)

	out := map[string]KeyBindLabel{}
	for modID, keys := range byMod {
		jarPath, ok := jarByModID[modID]
		if !ok {
			continue
		}
		meta := m.readJarCached(jarPath)
		modName := modID
		if meta != nil && meta.Name != "" {
			modName = meta.Name
		}
		langMap := readJarLangEntries(jarPath, modID, lang)
		category := langMap["key.categories."+modID]

		for _, bind := range keys {
			label := langMap[bind]
			if label == "" {
				label = fallbackBindLabel(bind, modID)
			}
			out[bind] = KeyBindLabel{
				Bind:     bind,
				ModID:    modID,
				ModName:  modName,
				Label:    label,
				Category: category,
			}
		}
	}
	return out
}

// modIDFromBindKey дістає modid з ключа "key.<modid>.<name...>".
func modIDFromBindKey(bind string) string {
	parts := strings.Split(bind, ".")
	if len(parts) < 3 || parts[0] != "key" {
		return ""
	}
	return parts[1]
}

// findModJarsByID сканує modsDir (враховуючи вимкнені ".jar.disabled") і повертає modid -> абсолютний шлях jar.
func (m *Manager) findModJarsByID(modsDir string, wanted map[string][]string) map[string]string {
	result := map[string]string{}
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return result
	}
	for _, e := range entries {
		if e.IsDir() || len(result) == len(wanted) {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".jar") && !strings.HasSuffix(name, disabledSuffix) {
			continue
		}
		full := filepath.Join(modsDir, name)
		meta := m.readJarCached(full)
		if meta == nil {
			continue
		}
		if _, need := wanted[meta.ID]; need {
			if _, already := result[meta.ID]; !already {
				result[meta.ID] = full
			}
		}
	}
	return result
}

// readJarLangEntries читає assets/<modid>/lang/<lang>.json з jar.
func readJarLangEntries(jarPath, modID, lang string) map[string]string {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return nil
	}
	defer zr.Close()

	files := map[string]*zip.File{}
	prefix := "assets/" + modID + "/lang/"
	for _, f := range zr.File {
		lower := strings.ToLower(f.Name)
		if strings.HasPrefix(lower, prefix) {
			files[filepath.Base(lower)] = f
		}
	}
	if len(files) == 0 {
		return nil
	}

	result := map[string]string{}
	if f, ok := files["en_us.json"]; ok {
		mergeLangJSON(result, f)
	}
	if lang != "en_us" {
		if f, ok := files[lang+".json"]; ok {
			mergeLangJSON(result, f)
		}
	}
	return result
}

func mergeLangJSON(dst map[string]string, f *zip.File) {
	rc, err := f.Open()
	if err != nil {
		return
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	for k, v := range raw {
		dst[k] = v
	}
}

func fallbackBindLabel(bind, modID string) string {
	parts := strings.Split(bind, ".")
	rest := parts[2:]
	if len(rest) == 0 {
		return bind
	}
	joined := strings.Join(rest, " ")
	joined = camelSplit.ReplaceAllString(joined, "$1 $2")
	joined = strings.ReplaceAll(joined, "_", " ")
	joined = strings.ReplaceAll(joined, "-", " ")
	words := strings.Fields(joined)
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

var camelSplit = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// ReadModInfo — сумісний легкий читач метаданих (використовується AI-діагностикою консолі).
func (m *Manager) ReadModInfo(jarPath string) (modInfo, error) {
	meta := m.readJarCached(jarPath)
	if meta == nil {
		return modInfo{}, fmt.Errorf("no mod metadata found")
	}
	return modInfo{Name: meta.Name, Version: meta.Version}, nil
}

type modInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
