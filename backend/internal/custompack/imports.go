// Імпорт готового модпаку у кастомну збірку.
package custompack

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/netproxy"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/config"
	"shaurma-launcher-backend/internal/launchlog"
	shsync "shaurma-launcher-backend/internal/sync"
)

// ImportFormat — розпізнаний формат архіву модпаку.
type ImportFormat string

const (
	FormatMrpack     ImportFormat = "mrpack"
	FormatCurseForge ImportFormat = "curseforge"
	FormatGeneric    ImportFormat = "generic"
)

// Ті самі рядкові стадії, що й internal/sync.Stage.
const (
	StageReadingManifest = "manifest_fetched"
	StageDownloading     = "downloading"
	StageExtracting      = "extracting"
	StageFinalizing      = "finalizing"
	StageComplete        = "complete"
)

// ImportProgress — той самий набір полів.
type ImportProgress struct {
	PackID          string
	FilesTotal      int
	FilesCompleted  int
	BytesTotal      int64
	BytesDownloaded int64
	CurrentFile     string
	SpeedBPS        float64
	Stage           string
	Done            bool
	Error           error
	SkippedPaths    []string
}

type ImportProgressFunc func(ImportProgress)

// BlockedCFMod — один мод.
type BlockedCFMod struct {
	ProjectID  int    `json:"projectId"`
	FileID     int    `json:"fileId"`
	FileName   string `json:"fileName"`
	SHA1       string `json:"sha1"`
	WebsiteURL string `json:"websiteUrl"`
	Required   bool   `json:"required"`
}

// BlockedModsDecision — вибір користувача у діалозі заблокованих модів.
type BlockedModsDecision string

const (
	BlockedDecisionModrinth BlockedModsDecision = "modrinth"
	BlockedDecisionSkip     BlockedModsDecision = "skip"
	BlockedDecisionManual   BlockedModsDecision = "manual"
	BlockedDecisionCancel   BlockedModsDecision = "cancel"
)

// BlockedHandlerFunc — колбек, який викликається після резолву, якщо знайдено заблоковані моди.
type BlockedHandlerFunc func(ctx context.Context, blocked []BlockedCFMod, allowModrinth bool) (BlockedModsDecision, error)

// mrpackFile — один запис files[] у modrinth.index.json.
type mrpackFile struct {
	Path      string            `json:"path"`
	Hashes    map[string]string `json:"hashes"`
	Env       map[string]string `json:"env,omitempty"`
	Downloads []string          `json:"downloads"`
	FileSize  int64             `json:"fileSize"`
}

// mrpackIndex — modrinth.index.json (розділ "Modrinth Modpack Format").
type mrpackIndex struct {
	FormatVersion int               `json:"formatVersion"`
	Game          string            `json:"game"`
	VersionID     string            `json:"versionId"`
	Name          string            `json:"name"`
	Summary       string            `json:"summary"`
	Files         []mrpackFile      `json:"files"`
	Dependencies  map[string]string `json:"dependencies"`
}

// cfModLoader — один запис minecraft.modLoaders[] у CurseForge manifest.json.
type cfModLoader struct {
	ID      string `json:"id"`
	Primary bool   `json:"primary"`
}

// cfManifestFile — один запис files[] у CurseForge manifest.json.
type cfManifestFile struct {
	ProjectID int  `json:"projectID"`
	FileID    int  `json:"fileID"`
	Required  bool `json:"required"`
}

// cfManifest — CurseForge manifest.json.
type cfManifest struct {
	Minecraft struct {
		Version    string        `json:"version"`
		ModLoaders []cfModLoader `json:"modLoaders"`
	} `json:"minecraft"`
	ManifestType string           `json:"manifestType"`
	Name         string           `json:"name"`
	Version      string           `json:"version"`
	Author       string           `json:"author"`
	Files        []cfManifestFile `json:"files"`
	Overrides    string           `json:"overrides"`
}

// DetectedPack — результат розпізнавання архіву ще ДО завантаження файлів.
type DetectedPack struct {
	Format            ImportFormat `json:"format"`
	SuggestedName     string       `json:"suggestedName"`
	MCVersion         string       `json:"mcVersion"`
	Loader            Loader       `json:"loader"`
	LoaderVersion     string       `json:"loaderVersion"`
	ModCount          int          `json:"modCount"`
	HasOverrides      bool         `json:"hasOverrides"`
	UnresolvedCFCount int          `json:"unresolvedCFCount"`
	IconDataURL       string       `json:"iconDataUrl,omitempty"`
}

// DetectArchive відкриває .mrpack/.zip і розпізнає формат та базові параметри без завантаження файлів модів.
func DetectArchive(archivePath string) (*DetectedPack, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("не вдалося відкрити архів: %w", err)
	}
	defer zr.Close()

	baseName := strings.TrimSuffix(filepath.Base(archivePath), filepath.Ext(archivePath))

	if f := findZipFile(&zr.Reader, "modrinth.index.json"); f != nil {
		idx, err := readMrpackIndex(f)
		if err != nil {
			return nil, err
		}
		loader, loaderVer := detectMrpackLoader(idx.Dependencies)
		name := idx.Name
		if name == "" {
			name = baseName
		}
		return &DetectedPack{
			Format:        FormatMrpack,
			SuggestedName: name,
			MCVersion:     idx.Dependencies["minecraft"],
			Loader:        loader,
			LoaderVersion: loaderVer,
			ModCount:      len(idx.Files),
			HasOverrides:  findZipDir(&zr.Reader, "overrides/") || findZipDir(&zr.Reader, "client-overrides/"),
			IconDataURL:   embeddedIconDataURL(&zr.Reader),
		}, nil
	}

	if f := findZipFile(&zr.Reader, "manifest.json"); f != nil {
		m, err := readCFManifest(f)
		if errors.Is(err, errCFManifestTooLarge) {
			return nil, err
		}
		if err == nil && strings.EqualFold(m.ManifestType, "minecraftModpack") {
			loader, loaderVer := detectCFLoader(m.Minecraft.ModLoaders)
			name := m.Name
			if name == "" {
				name = baseName
			}
			cf := NewCurseForgeClient()
			unresolved := 0
			if !cf.HasAPIKey() {
				unresolved = len(m.Files)
			}
			return &DetectedPack{
				Format:            FormatCurseForge,
				SuggestedName:     name,
				MCVersion:         m.Minecraft.Version,
				Loader:            loader,
				LoaderVersion:     loaderVer,
				ModCount:          len(m.Files),
				HasOverrides:      m.Overrides != "" && findZipDir(&zr.Reader, m.Overrides+"/"),
				UnresolvedCFCount: unresolved,
			}, nil
		}
	}

	hasMods := findZipDir(&zr.Reader, "mods/") || findZipDir(&zr.Reader, "minecraft/mods/") || findZipDir(&zr.Reader, ".minecraft/mods/")
	modCount := 0
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".jar") && strings.Contains(f.Name, "mods/") {
			modCount++
		}
	}
	return &DetectedPack{
		Format:        FormatGeneric,
		SuggestedName: baseName,
		ModCount:      modCount,
		HasOverrides:  hasMods,
	}, nil
}

func findZipFile(zr *zip.Reader, name string) *zip.File {
	for _, f := range zr.File {
		trimmed := f.Name
		if idx := strings.Index(trimmed, "/"); idx >= 0 {
			rest := trimmed[idx+1:]
			if rest == name {
				return f
			}
		}
		if trimmed == name {
			return f
		}
	}
	return nil
}

func findZipDir(zr *zip.Reader, prefix string) bool {
	for _, f := range zr.File {
		if strings.Contains(f.Name, prefix) {
			return true
		}
	}
	return false
}

// embeddedIconCandidates — типові імена іконки модпаку.
var embeddedIconCandidates = []string{"icon.png", "pack.png", "modpack.png"}

// findEmbeddedIconFile шукає вбудовану іконку модпаку в архіві.
func findEmbeddedIconFile(zr *zip.Reader) *zip.File {
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		rel := stripArchiveWrapper(name)
		for _, cand := range embeddedIconCandidates {
			if rel == cand {
				return f
			}
			for _, prefix := range []string{"overrides/", "client-overrides/"} {
				if strings.HasPrefix(rel, prefix) && rel[len(prefix):] == cand {
					return f
				}
			}
		}
	}
	return nil
}

// embeddedIconDataURL читає вбудовану іконку архіву як data URL.
func embeddedIconDataURL(zr *zip.Reader) string {
	f := findEmbeddedIconFile(zr)
	if f == nil || f.UncompressedSize64 > 2*1024*1024 {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil || len(data) == 0 {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// extractEmbeddedIcon виймає вбудовану іконку архіву у packDir як <packDir>/icon.<ext>.
func extractEmbeddedIcon(zr *zip.Reader, packDir string) string {
	f := findEmbeddedIconFile(zr)
	if f == nil {
		return ""
	}
	ext := filepath.Ext(f.Name)
	if ext == "" {
		ext = ".png"
	}
	dst := filepath.Join(packDir, "icon"+ext)
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return ""
	}
	defer out.Close()
	if _, err := io.Copy(out, rc); err != nil {
		os.Remove(dst)
		return ""
	}
	return "icon" + ext
}

func readMrpackIndex(f *zip.File) (*mrpackIndex, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, (16<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 16<<20 {
		return nil, fmt.Errorf("mrpack index too large")
	}
	var idx mrpackIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("modrinth.index.json пошкоджено: %w", err)
	}
	if err := validateMrpackIndex(&idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

var errCFManifestTooLarge = errors.New("manifest.json перевищує ліміт 16 МіБ")

func readCFManifest(f *zip.File) (*cfManifest, error) {
	const maxManifestBytes = 16 << 20
	if f.UncompressedSize64 > maxManifestBytes {
		return nil, errCFManifestTooLarge
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxManifestBytes {
		return nil, errCFManifestTooLarge
	}
	var m cfManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("manifest.json пошкоджено: %w", err)
	}
	return &m, nil
}

func detectMrpackLoader(deps map[string]string) (Loader, string) {
	if v, ok := deps["fabric-loader"]; ok {
		return LoaderFabric, v
	}
	if v, ok := deps["quilt-loader"]; ok {
		return LoaderQuilt, v
	}
	if v, ok := deps["neoforge"]; ok {
		return LoaderNeoForge, v
	}
	if v, ok := deps["forge"]; ok {
		return LoaderForge, v
	}
	return LoaderVanilla, ""
}

func detectCFLoader(loaders []cfModLoader) (Loader, string) {
	pick := ""
	for _, l := range loaders {
		if l.Primary {
			pick = l.ID
			break
		}
	}
	if pick == "" && len(loaders) > 0 {
		pick = loaders[0].ID
	}
	if pick == "" {
		return LoaderVanilla, ""
	}
	parts := strings.SplitN(pick, "-", 2)
	name := strings.ToLower(parts[0])
	ver := ""
	if len(parts) == 2 {
		ver = parts[1]
	}
	switch name {
	case "forge":
		return LoaderForge, ver
	case "fabric":
		return LoaderFabric, ver
	case "quilt":
		return LoaderQuilt, ver
	case "neoforge":
		return LoaderNeoForge, ver
	default:
		return LoaderVanilla, ""
	}
}

// ImportParams — параметри.
type ImportParams struct {
	Name              string
	Color             string
	IconSrcPath       string
	Icon              string
	BackgroundSrcPath string

	Source            string
	SourceProjectID   string
	SourceVersionID   string
	SourceProjectSlug string
	SourceArchiveURL  string

	ExistingID string

	ArchivePath string

	PreassignedID string

	BlockedHandler BlockedHandlerFunc

	UseModrinthForBlocked bool
}

// importTask — один файл, що потребує довантаження.
type importTask struct {
	relPath  string
	url      string
	sha1     string
	sha512   string
	mrpack   bool
	fileSize int64
}

// planImport планує імпорт архіву.
func planImport(zr *zip.Reader, detected *DetectedPack) (tasks []importTask, overridesPrefixes []string, cfFiles []cfManifestFile, err error) {
	switch detected.Format {
	case FormatMrpack:
		f := findZipFile(zr, "modrinth.index.json")
		if f == nil {
			return nil, nil, nil, fmt.Errorf("modrinth.index.json не знайдено в архіві")
		}
		idx, err := readMrpackIndex(f)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, mf := range mrpackClientFiles(idx.Files) {
			tasks = append(tasks, importTask{
				relPath:  mf.Path,
				url:      firstNonEmptyStr(mf.Downloads),
				sha1:     mf.Hashes["sha1"],
				sha512:   mf.Hashes["sha512"],
				mrpack:   true,
				fileSize: mf.FileSize,
			})
		}
		return tasks, []string{"overrides/", "client-overrides/"}, nil, nil

	case FormatCurseForge:
		f := findZipFile(zr, "manifest.json")
		if f == nil {
			return nil, nil, nil, fmt.Errorf("manifest.json не знайдено в архіві")
		}
		m, err := readCFManifest(f)
		if err != nil {
			return nil, nil, nil, err
		}
		if m.Overrides != "" {
			overridesPrefixes = []string{m.Overrides + "/"}
		} else {
			overridesPrefixes = []string{"overrides/"}
		}
		return nil, overridesPrefixes, m.Files, nil

	case FormatGeneric:
		return nil, []string{""}, nil, nil

	default:
		return nil, nil, nil, fmt.Errorf("невідомий формат архіву")
	}
}

// ImportArchive виконує повний конвеєр.
func ImportArchive(ctx context.Context, store *Store, instanceDir, archivePath string, detected *DetectedPack, p ImportParams, maxConcurrent int, onProgress ImportProgressFunc) (Pack, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = detected.SuggestedName
	}
	if name == "" {
		return Pack{}, fmt.Errorf("не вдалося визначити назву збірки")
	}
	if maxConcurrent < 1 {
		maxConcurrent = 4
	}

	id := strings.TrimSpace(p.ExistingID)
	if id == "" {
		id = strings.TrimSpace(p.PreassignedID)
	}
	if id == "" {
		id = store.UniqueID(name)
	}
	packDir := filepath.Join(instanceDir, id)
	gameDir := filepath.Join(packDir, ".minecraft")
	if err := os.MkdirAll(gameDir, 0755); err != nil {
		return Pack{}, fmt.Errorf("не вдалося створити теку збірки: %w", err)
	}
	config.MarkNotIndexed(packDir)
	config.MarkNotIndexed(gameDir)

	source := strings.TrimSpace(p.Source)
	if source == "" {
		source = "import"
	}

	placeholder := Pack{
		ID:                id,
		Name:              name,
		Icon:              p.Icon,
		Color:             p.Color,
		MCVersion:         detected.MCVersion,
		Loader:            string(detected.Loader),
		LoaderVersion:     detected.LoaderVersion,
		Source:            source,
		ImportFile:        filepath.Base(archivePath),
		ArchivePath:       p.ArchivePath,
		SourceProjectID:   p.SourceProjectID,
		SourceVersionID:   p.SourceVersionID,
		SourceProjectSlug: p.SourceProjectSlug,
		SourceArchiveURL:  p.SourceArchiveURL,
	}
	if p.IconSrcPath != "" {
		placeholder.IconPath = p.IconSrcPath
	}
	if p.BackgroundSrcPath != "" {
		placeholder.BackgroundPath = p.BackgroundSrcPath
	}
	if err := store.Save(placeholder); err != nil {
		return Pack{}, fmt.Errorf("не вдалося зареєструвати збірку: %w", err)
	}

	committed := false
	defer func() {
		if !committed && p.ExistingID == "" && ctx.Err() == nil {
			_ = store.Delete(id)
		}
	}()

	report := func(pr ImportProgress) {
		pr.PackID = id
		if onProgress != nil {
			onProgress(pr)
		}
	}
	report(ImportProgress{Stage: StageReadingManifest})

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, fmt.Errorf("не вдалося відкрити архів: %w", err)
	}
	defer zr.Close()

	iconSrc := p.IconSrcPath
	if iconSrc == "" {
		iconSrc = extractEmbeddedIcon(&zr.Reader, packDir)
		if iconSrc != "" {
			placeholder.IconPath = iconSrc
			if err := store.Save(placeholder); err != nil {
				return Pack{}, fmt.Errorf("не вдалося оновити збірку: %w", err)
			}
		}
	}

	var (
		tasks             []importTask
		overridesPrefixes []string
		cfFiles           []cfManifestFile
	)
	tasks, overridesPrefixes, cfFiles, err = planImport(&zr.Reader, detected)
	if err != nil {
		return Pack{}, err
	}

	if ctx.Err() != nil {
		return Pack{}, ctx.Err()
	}
	report(ImportProgress{Stage: StageExtracting})
	if _, err := extractOverrides(ctx, &zr.Reader, overridesPrefixes, gameDir, false, report); err != nil {
		return Pack{}, fmt.Errorf("не вдалося розпакувати вміст архіву: %w", err)
	}

	var blockedModsSkipped []BlockedModInfo
	if detected.Format == FormatCurseForge && len(cfFiles) > 0 {
		cf := NewCurseForgeClient()
		if !cf.HasAPIKey() {
			return Pack{}, fmt.Errorf("модпак використовує CurseForge (%d модів), але API-ключ CurseForge не налаштовано в цій збірці лаунчера — довантаження модів неможливе. Overrides вже розпаковано, теку можна доповнити модами вручну", len(cfFiles))
		}
		report(ImportProgress{
			Stage:       StageReadingManifest,
			CurrentFile: fmt.Sprintf("Отримання даних про моди CurseForge (%d)…", len(cfFiles)),
		})
		resolved, blocked, err := resolveCFFiles(ctx, cf, cfFiles, maxConcurrent, report)
		if err != nil {
			return Pack{}, err
		}
		tasks = append(tasks, resolved...)
		tasks, blockedModsSkipped, err = resolveBlockedMods(ctx, p.BlockedHandler, p.UseModrinthForBlocked, blocked, tasks, report)
		if err != nil {
			if len(blockedModsSkipped) > 0 {
				minimalPack := Pack{
					ID:          id,
					Name:        name,
					MCVersion:   detected.MCVersion,
					Loader:      string(detected.Loader),
					Source:      source,
					BlockedMods: blockedModsSkipped,
				}
				_ = store.Save(minimalPack)
			}
			return Pack{}, err
		}
	}

	if len(tasks) > 0 {
		if err := downloadImportTasks(ctx, tasks, gameDir, maxConcurrent, id, report); err != nil {
			return Pack{}, err
		}
	}

	report(ImportProgress{Stage: StageFinalizing})

	if iconSrc == "" {
		iconSrc = findExtractedIcon(gameDir)
	}

	manifestFiles := collectManifestPaths(tasks, overridesPrefixes, &zr.Reader, detected.Format)

	pack := Pack{
		ID:                id,
		Name:              name,
		Icon:              p.Icon,
		Color:             p.Color,
		MCVersion:         detected.MCVersion,
		Loader:            string(detected.Loader),
		LoaderVersion:     detected.LoaderVersion,
		Source:            source,
		ImportFile:        filepath.Base(archivePath),
		ArchivePath:       p.ArchivePath,
		SourceProjectID:   p.SourceProjectID,
		SourceVersionID:   p.SourceVersionID,
		SourceProjectSlug: p.SourceProjectSlug,
		SourceArchiveURL:  p.SourceArchiveURL,
		SourceFiles:       manifestFiles,
		BlockedMods:       blockedModsSkipped,
	}
	if iconSrc != "" {
		if !filepath.IsAbs(iconSrc) {
			pack.IconPath = iconSrc
		} else if dst, err := copyAssetInto(packDir, "icon", iconSrc); err == nil {
			pack.IconPath = dst
		}
	}
	if p.BackgroundSrcPath != "" {
		if samePathWithin(p.BackgroundSrcPath, packDir) {
			pack.BackgroundPath = filepath.Base(p.BackgroundSrcPath)
		} else if dst, err := copyAssetInto(packDir, "background", p.BackgroundSrcPath); err == nil {
			pack.BackgroundPath = dst
		}
	}
	if err := store.Save(pack); err != nil {
		return Pack{}, err
	}
	committed = true

	report(ImportProgress{Stage: StageComplete, Done: true})
	return pack, nil
}

// mrpackClientFiles фільтрує файли маніфесту за env.client.
func mrpackClientFiles(files []mrpackFile) []mrpackFile {
	out := make([]mrpackFile, 0, len(files))
	for _, f := range files {
		if f.Env != nil && f.Env["client"] == "unsupported" {
			continue
		}
		out = append(out, f)
	}
	return out
}

// resolveCFFiles резолвить список.
func resolveCFFiles(ctx context.Context, cf *CurseForgeClient, cfFiles []cfManifestFile, maxConcurrent int, report func(ImportProgress)) ([]importTask, []BlockedCFMod, error) {
	tasks := make([]importTask, len(cfFiles))
	resolved := make([]bool, len(cfFiles))
	type fail struct {
		idx int
		err error
	}
	failCh := make(chan fail, 1)
	var done int32
	var blockedMu sync.Mutex
	var blocked []BlockedCFMod

	rctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ids := make([]int, 0, len(cfFiles))
	for _, mf := range cfFiles {
		ids = append(ids, mf.FileID)
	}
	prefetched, _ := cf.GetModFilesBatchCtx(rctx, ids, func(n int) {
		if report != nil && rctx.Err() == nil {
			report(ImportProgress{Stage: StageReadingManifest, CurrentFile: fmt.Sprintf("Отримання даних про моди CurseForge: %d/%d", n, len(cfFiles))})
		}
	})
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	for i, mf := range cfFiles {
		if rctx.Err() != nil {
			break
		}
		if pi := prefetched[mf.FileID]; pi != nil && pi.DownloadURL != "" && pi.FileName != "" {
			tasks[i] = importTask{
				relPath:  "mods/" + pi.FileName,
				url:      pi.DownloadURL,
				sha1:     pi.SHA1,
				fileSize: pi.FileLength,
			}
			resolved[i] = true
			atomic.AddInt32(&done, 1)
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, mf cfManifestFile) {
			defer crashguard.Recover("resolveCFFiles")
			defer wg.Done()
			defer func() { <-sem }()
			var (
				info *CFFileInfo
				err  error
			)
			if pi := prefetched[mf.FileID]; pi != nil && pi.FileName != "" {
				cp := *pi
				info = &cp
				if u, uerr := cf.resolveDownloadURLCtx(rctx, mf.ProjectID, mf.FileID); uerr == nil && u != "" {
					info.DownloadURL = u
				} else {
					info.Blocked = true
				}
			} else {
				info, err = cf.GetModFileCtx(rctx, mf.ProjectID, mf.FileID)
			}
			if err != nil {
				if rctx.Err() != nil {
					return
				}
				if mf.Required {
					select {
					case failCh <- fail{idx: idx, err: fmt.Errorf("обов'язковий мод (проєкт %d, файл %d): %w", mf.ProjectID, mf.FileID, err)}:
						cancel()
					default:
					}
					return
				}
				if report != nil {
					report(ImportProgress{
						Stage:       StageReadingManifest,
						CurrentFile: fmt.Sprintf("Мод %d/%d (пропущено): проєкт %d, файл %d", atomic.AddInt32(&done, 1), len(cfFiles), mf.ProjectID, mf.FileID),
					})
				}
				return
			}
			if info.Blocked {
				websiteURL := cf.GetProjectWebsiteURL(rctx, mf.ProjectID)
				if websiteURL == "" {
					websiteURL = fmt.Sprintf("https://www.curseforge.com/minecraft/mc-mods/%d", mf.ProjectID)
				}
				blockedMu.Lock()
				blocked = append(blocked, BlockedCFMod{
					ProjectID:  mf.ProjectID,
					FileID:     mf.FileID,
					FileName:   info.FileName,
					SHA1:       info.SHA1,
					WebsiteURL: fmt.Sprintf("%s/download/%d", websiteURL, mf.FileID),
					Required:   mf.Required,
				})
				blockedMu.Unlock()
				if report != nil && rctx.Err() == nil {
					report(ImportProgress{
						Stage:       StageReadingManifest,
						CurrentFile: fmt.Sprintf("Мод %d/%d: %s (заблоковано автором)", atomic.AddInt32(&done, 1), len(cfFiles), info.FileName),
					})
				}
				return
			}
			tasks[idx] = importTask{
				relPath:  "mods/" + info.FileName,
				url:      info.DownloadURL,
				sha1:     info.SHA1,
				fileSize: info.FileLength,
			}
			resolved[idx] = true
			if report != nil && rctx.Err() == nil {
				report(ImportProgress{
					Stage:       StageReadingManifest,
					CurrentFile: fmt.Sprintf("Мод %d/%d: %s", atomic.AddInt32(&done, 1), len(cfFiles), info.FileName),
				})
			}
		}(i, mf)
	}
	wg.Wait()

	select {
	case e := <-failCh:
		cancel()
		return nil, nil, e.err
	default:
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	out := make([]importTask, 0, len(tasks))
	for i, t := range tasks {
		if resolved[i] {
			out = append(out, t)
		}
	}
	return out, blocked, nil
}

// tryModrinthBlockedFallback шукає заблокований CurseForge-мод на Modrinth за sha1.
func tryModrinthBlockedFallback(ctx context.Context, sha1hex string) (*ModrinthMirror, error) {
	if sha1hex == "" || modrinthResolver == nil {
		return nil, nil
	}
	return modrinthResolver(ctx, sha1hex)
}

// resolveBlockedMods застосовує рішення по заблокованих модах.
func resolveBlockedMods(ctx context.Context, handler BlockedHandlerFunc, useModrinthForBlocked bool, blocked []BlockedCFMod, tasks []importTask, report func(ImportProgress)) ([]importTask, []BlockedModInfo, error) {
	if len(blocked) == 0 {
		return tasks, nil, nil
	}
	decision := BlockedDecisionModrinth
	if handler != nil && !useModrinthForBlocked {
		d, err := handler(ctx, blocked, true)
		if err != nil {
			var skipped []BlockedModInfo
			for _, b := range blocked {
				skipped = append(skipped, BlockedModInfo{
					FileName:   b.FileName,
					WebsiteURL: b.WebsiteURL,
					Required:   b.Required,
					Sha1:       b.SHA1,
				})
			}
			return nil, skipped, err
		}
		decision = d
	}
	switch decision {
	case BlockedDecisionCancel:
		var skipped []BlockedModInfo
		for _, b := range blocked {
			skipped = append(skipped, BlockedModInfo{
				FileName:   b.FileName,
				WebsiteURL: b.WebsiteURL,
				Required:   b.Required,
				Sha1:       b.SHA1,
			})
		}
		return nil, skipped, nil
	case BlockedDecisionSkip, BlockedDecisionManual:
		var skipped []BlockedModInfo
		for _, b := range blocked {
			skipped = append(skipped, BlockedModInfo{
				FileName:   b.FileName,
				WebsiteURL: b.WebsiteURL,
				Required:   b.Required,
				Sha1:       b.SHA1,
			})
		}
		return tasks, skipped, nil
	default:
		var stillBlocked []BlockedCFMod
		for i, b := range blocked {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if report != nil {
				report(ImportProgress{
					Stage:          StageDownloading,
					CurrentFile:    fmt.Sprintf("Пошук на Modrinth: %s (%d/%d)", b.FileName, i+1, len(blocked)),
					FilesTotal:     len(blocked),
					FilesCompleted: i,
				})
			}
			mirror, merr := tryModrinthBlockedFallback(ctx, b.SHA1)
			if merr == nil && mirror != nil && mirror.URL != "" {
				tasks = append(tasks, importTask{
					relPath: "mods/" + mirror.Filename,
					url:     mirror.URL,
					sha1:    b.SHA1,
				})
				continue
			}
			stillBlocked = append(stillBlocked, b)
		}
		if len(stillBlocked) == 0 {
			return tasks, nil, nil
		}
		if handler != nil {
			d2, err := handler(ctx, stillBlocked, false)
			if err != nil {
				var skipped []BlockedModInfo
				for _, b := range stillBlocked {
					skipped = append(skipped, BlockedModInfo{
						FileName:   b.FileName,
						WebsiteURL: b.WebsiteURL,
						Required:   b.Required,
						Sha1:       b.SHA1,
					})
				}
				return nil, skipped, err
			}
			switch d2 {
			case BlockedDecisionCancel:
				var skipped []BlockedModInfo
				for _, b := range stillBlocked {
					skipped = append(skipped, BlockedModInfo{
						FileName:   b.FileName,
						WebsiteURL: b.WebsiteURL,
						Required:   b.Required,
						Sha1:       b.SHA1,
					})
				}
				return nil, skipped, nil
			case BlockedDecisionManual, BlockedDecisionSkip:
				var skipped []BlockedModInfo
				for _, b := range stillBlocked {
					skipped = append(skipped, BlockedModInfo{
						FileName:   b.FileName,
						WebsiteURL: b.WebsiteURL,
						Required:   b.Required,
						Sha1:       b.SHA1,
					})
				}
				return tasks, skipped, nil
			default:
				return tasks, nil, nil
			}
		}
		for _, b := range stillBlocked {
			if b.Required {
				return nil, nil, fmt.Errorf("обов'язковий мод «%s»: автор заборонив сторонні завантаження, а Modrinth-дублікат за sha1 не знайдено. Скачай його вручну зі сторінки %s і поклади у теку mods", b.FileName, b.WebsiteURL)
			}
		}
		var skipped []BlockedModInfo
		for _, b := range stillBlocked {
			skipped = append(skipped, BlockedModInfo{
				FileName:   b.FileName,
				WebsiteURL: b.WebsiteURL,
				Required:   b.Required,
				Sha1:       b.SHA1,
			})
		}
		return tasks, skipped, nil
	}
}

func firstNonEmptyStr(list []string) string {
	for _, s := range list {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

var protectedOverridePaths = []string{
	"config/",
	"resourcepacks/",
	"shaderpacks/",
	"options.txt",
	"servers.dat",
}

func isProtectedOverridePath(rel string) bool {
	relSlash := filepath.ToSlash(rel)
	for _, p := range protectedOverridePaths {
		if strings.HasSuffix(p, "/") {
			if relSlash == strings.TrimSuffix(p, "/") || strings.HasPrefix(relSlash, p) {
				return true
			}
		} else if relSlash == p {
			return true
		}
	}
	return false
}

// extractOverrides розпаковує overrides/ (mrpack) чи еквівалент.
func extractOverrides(ctx context.Context, zr *zip.Reader, prefixes []string, gameDir string, isUpdate bool, report func(ImportProgress)) ([]string, error) {
	type entry struct {
		f   *zip.File
		rel string
	}
	var entries []entry
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		rel := ""
		matched := false
		for _, prefix := range prefixes {
			if prefix == "" {
				base := filepath.Base(name)
				if base == "modrinth.index.json" || base == "manifest.json" || base == "modlist.html" {
					continue
				}
				rel = stripArchiveWrapper(name)
				matched = true
				break
			}
			idx := strings.Index(name, prefix)
			if idx < 0 {
				continue
			}
			rel = name[idx+len(prefix):]
			matched = true
			break
		}
		if !matched || rel == "" {
			continue
		}
		entries = append(entries, entry{f: f, rel: rel})
	}

	var skipped []string
	for i, e := range entries {
		if ctx != nil {
			select {
			case <-ctx.Done():
				return skipped, ctx.Err()
			default:
			}
		}
		dest := filepath.Join(gameDir, filepath.FromSlash(e.rel))
		if isUpdate && isProtectedOverridePath(e.rel) {
			if fi, err := os.Stat(dest); err == nil && !fi.IsDir() {
				skipped = append(skipped, e.rel)
				launchlog.Info("Sync", "не чіпаю (файл гравця, вже на диску): %s", e.rel)
				continue
			}
		}
		if fi, err := os.Stat(dest); err == nil && !fi.IsDir() && fi.Size() == int64(e.f.UncompressedSize64) && fileMatchesCRC32(dest, e.f.CRC32) {
			continue
		}
		if report != nil {
			report(ImportProgress{
				Stage:          StageExtracting,
				CurrentFile:    filepath.Base(e.f.Name),
				FilesTotal:     len(entries),
				FilesCompleted: i,
			})
		}
		if err := extractZipEntryTo(e.f, gameDir, e.rel); err != nil {
			return skipped, err
		}
	}
	if report != nil {
		report(ImportProgress{Stage: StageExtracting, FilesTotal: len(entries), FilesCompleted: len(entries)})
	}
	return skipped, nil
}

// UpdatePackFromSource оновлює «інтернет-збірку» новою версією модпаку з джерела.
func UpdatePackFromSource(ctx context.Context, store *Store, instanceDir string, p Pack, archivePath string, detected *DetectedPack, newVersionID string, maxConcurrent int, blockedHandler BlockedHandlerFunc, useModrinthForBlocked bool, onProgress ImportProgressFunc) (result Pack, retErr error) {
	id := p.ID
	if id == "" {
		return Pack{}, fmt.Errorf("порожній ID збірки")
	}
	packDir := filepath.Join(instanceDir, id)
	gameDir := filepath.Join(packDir, ".minecraft")
	if err := os.MkdirAll(gameDir, 0755); err != nil {
		return Pack{}, fmt.Errorf("не вдалося створити теку збірки: %w", err)
	}
	config.MarkNotIndexed(packDir)
	config.MarkNotIndexed(gameDir)

	report := func(pr ImportProgress) {
		pr.PackID = id
		if onProgress != nil {
			onProgress(pr)
		}
	}
	report(ImportProgress{Stage: StageReadingManifest})

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, fmt.Errorf("не вдалося відкрити архів: %w", err)
	}
	defer zr.Close()

	tasks, overridesPrefixes, cfFiles, err := planImport(&zr.Reader, detected)
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, err
	}

	var blockedModsSkipped []BlockedModInfo
	if detected.Format == FormatCurseForge && len(cfFiles) > 0 {
		cf := NewCurseForgeClient()
		if !cf.HasAPIKey() {
			report(ImportProgress{Stage: "", Done: true, Error: err})
			return Pack{}, fmt.Errorf("модпак використовує CurseForge (%d модів), але API-ключ CurseForge не налаштовано в цій збірці лаунчера — оновлення неможливе", len(cfFiles))
		}
		report(ImportProgress{
			Stage:       StageReadingManifest,
			CurrentFile: fmt.Sprintf("Отримання даних про моди CurseForge (%d)…", len(cfFiles)),
		})
		resolved, blocked, err := resolveCFFiles(ctx, cf, cfFiles, maxConcurrent, report)
		if err != nil {
			report(ImportProgress{Stage: "", Done: true, Error: err})
			return Pack{}, err
		}
		tasks = append(tasks, resolved...)
		tasks, blockedModsSkipped, err = resolveBlockedMods(ctx, blockedHandler, useModrinthForBlocked, blocked, tasks, report)
		if err != nil {
			if len(blockedModsSkipped) > 0 {
				_, _, _ = store.Update(id, func(c *Pack) error {
					c.BlockedMods = blockedModsSkipped
					return nil
				})
			}
			report(ImportProgress{Stage: "", Done: true, Error: err})
			return Pack{}, err
		}
	}

	newManifestFiles := collectManifestPaths(tasks, overridesPrefixes, &zr.Reader, detected.Format)

	report(ImportProgress{Stage: StageExtracting, CurrentFile: "diff"})
	guard, err := beginUpdate(packDir, gameDir, p, append(append([]string{}, p.SourceFiles...), newManifestFiles...))
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, fmt.Errorf("не вдалося зберегти поточну версію, оновлення скасовано: %w", err)
	}
	defer func() {
		if retErr == nil {
			return
		}
		if rerr := guard.restore(store); rerr != nil {
			launchlog.Info("Sync", "[%s] відкат оновлення не завершено, повторю після перезапуску: %v", id, rerr)
			retErr = fmt.Errorf("%w (попередню версію буде відновлено після перезапуску лаунчера)", retErr)
			return
		}
		retErr = &RolledBackError{retErr}
	}()

	removed := 0
	for _, oldPath := range p.SourceFiles {
		if containsPath(newManifestFiles, oldPath) || shsync.ValidateRelPath(oldPath) != nil {
			continue
		}
		oldAbs := filepath.Join(gameDir, filepath.FromSlash(oldPath))
		if fileExists(oldAbs) {
			if err := os.Remove(oldAbs); err == nil {
				removed++
			}
		}
	}

	if ctx.Err() != nil {
		report(ImportProgress{Stage: "", Done: true, Error: ctx.Err()})
		return Pack{}, ctx.Err()
	}
	skippedPaths, err := extractOverrides(ctx, &zr.Reader, overridesPrefixes, gameDir, true, report)
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, fmt.Errorf("не вдалося розпакувати вміст архіву: %w", err)
	}
	if len(skippedPaths) > 0 {
		launchlog.Info("Sync", "[%s] оновлення з джерела: НЕ чіпаю %d файл(ів) гравця: %s",
			id, len(skippedPaths), strings.Join(skippedPaths, ", "))
	}

	if len(tasks) > 0 {
		if err := downloadImportTasks(ctx, tasks, gameDir, maxConcurrent, id, report); err != nil {
			report(ImportProgress{Stage: "", Done: true, Error: err})
			return Pack{}, err
		}
	}

	report(ImportProgress{Stage: StageFinalizing})

	updated, found, err := store.Update(id, func(c *Pack) error {
		c.MCVersion = detected.MCVersion
		c.Loader = string(detected.Loader)
		c.LoaderVersion = detected.LoaderVersion
		c.SourceVersionID = newVersionID
		c.SourceFiles = newManifestFiles
		c.BlockedMods = blockedModsSkipped
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf("збірку %s видалено під час оновлення", id)
	}
	if err != nil {
		report(ImportProgress{Stage: "", Done: true, Error: err})
		return Pack{}, err
	}

	guard.commit()

	report(ImportProgress{Stage: StageComplete, Done: true, SkippedPaths: skippedPaths})
	return updated, nil
}

func containsPath(list []string, p string) bool {
	p = strings.TrimPrefix(strings.TrimPrefix(p, "./"), "/")
	for _, x := range list {
		if strings.TrimPrefix(strings.TrimPrefix(x, "./"), "/") == p {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// fileMatchesSHA1 перевіряє, чи файл на диску відповідає очікуваному SHA1-хешу.
func fileMatchesSHA1(path, wantSHA1 string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return strings.EqualFold(sum, wantSHA1)
}

// collectManifestPaths збирає повний список файлів, що прийшли з маніфесту модпаку.
func collectManifestPaths(tasks []importTask, overridesPrefixes []string, zr *zip.Reader, format ImportFormat) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimPrefix(p, "./")
		p = strings.TrimPrefix(p, "/")
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, t := range tasks {
		add(t.relPath)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		rel := ""
		matched := false
		for _, prefix := range overridesPrefixes {
			if prefix == "" {
				base := filepath.Base(name)
				if base == "modrinth.index.json" || base == "manifest.json" || base == "modlist.html" {
					continue
				}
				rel = stripArchiveWrapper(name)
				matched = true
				break
			}
			idx := strings.Index(name, prefix)
			if idx < 0 {
				continue
			}
			rel = name[idx+len(prefix):]
			matched = true
			break
		}
		if !matched || rel == "" {
			continue
		}
		add(rel)
	}
	return out
}

// stripArchiveWrapper прибирає єдину провідну теку-обгортку в шляху generic-архіву.
func stripArchiveWrapper(name string) string {
	idx := strings.Index(name, "/")
	if idx < 0 {
		return name
	}
	return name[idx+1:]
}

func extractZipEntryTo(f *zip.File, destRoot, relPath string) error {
	cleanRel := filepath.Clean(relPath)
	if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return nil
	}
	if shsync.ValidateRelPath(relPath) != nil {
		return nil
	}
	destPath := filepath.Join(destRoot, cleanRel)
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	// Через тимчасовий файл: обірваний запис не псує наявний, а жорсткі посилання копії не змінюються.
	return atomicfile.WriteVia(destPath, func(tmp string) error {
		out, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(rc, 2<<30))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

// fileMatchesCRC32 — чи вміст файлу збігається із записом архіву (однаковий розмір ще не означає той самий файл).
func fileMatchesCRC32(path string, want uint32) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return h.Sum32() == want
}

// findExtractedIcon шукає типове ім'я іконки модпаку в розпакованому gameDir.
func findExtractedIcon(gameDir string) string {
	for _, name := range []string{"icon.png", "pack.png", "modpack.png"} {
		p := filepath.Join(gameDir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// downloadImportTasks завантажує список файлів модів у modsDir паралельно (maxConcurrent воркерів).
func downloadImportTasks(ctx context.Context, tasks []importTask, gameDir string, maxConcurrent int, packID string, report func(ImportProgress)) error {
	var bytesTotal int64
	for _, t := range tasks {
		bytesTotal += t.fileSize
	}

	var (
		filesDone   int32
		bytesDone   int64
		mu          sync.Mutex
		firstErr    error
		speedWindow = time.Now()
		speedBytes  int64
	)

	dctx, dcancel := context.WithCancel(ctx)
	defer dcancel()

	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	client := &http.Client{
		CheckRedirect: protectDownloadRedirect,
		Timeout:       5 * time.Minute,
		Transport: &http.Transport{
			Proxy: netproxy.Func,
			DialContext: (&net.Dialer{
				Timeout:   20 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: downloadResponseHeaderTimeout,
			IdleConnTimeout:       90 * time.Second,
			ForceAttemptHTTP2:     true,
		},
	}

	for _, t := range tasks {
		if dctx.Err() != nil {
			break
		}
		if t.url == "" {
			mu.Lock()
			if firstErr == nil {
				firstErr = fmt.Errorf("файл %s не має посилання на завантаження", t.relPath)
			}
			mu.Unlock()
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(task importTask) {
			defer crashguard.Recover("downloadImportTasks")
			defer wg.Done()
			defer func() { <-sem }()

			mu.Lock()
			if firstErr != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()
			if dctx.Err() != nil {
				return
			}

			report(ImportProgress{
				Stage:           StageDownloading,
				CurrentFile:     task.relPath,
				FilesTotal:      len(tasks),
				FilesCompleted:  int(atomic.LoadInt32(&filesDone)),
				BytesTotal:      bytesTotal,
				BytesDownloaded: atomic.LoadInt64(&bytesDone),
			})

			lastReport := time.Now()
			onBytes := func(delta int64) {
				atomic.AddInt64(&bytesDone, delta)
				atomic.AddInt64(&speedBytes, delta)
				if time.Since(lastReport) < 150*time.Millisecond {
					return
				}
				lastReport = time.Now()
				mu.Lock()
				elapsed := time.Since(speedWindow).Seconds()
				var speed float64
				if elapsed > 0 {
					speed = float64(atomic.LoadInt64(&speedBytes)) / elapsed
				}
				if elapsed > 1 {
					speedWindow = time.Now()
					atomic.StoreInt64(&speedBytes, 0)
				}
				mu.Unlock()
				report(ImportProgress{
					Stage:           StageDownloading,
					CurrentFile:     task.relPath,
					FilesTotal:      len(tasks),
					FilesCompleted:  int(atomic.LoadInt32(&filesDone)),
					BytesTotal:      bytesTotal,
					BytesDownloaded: atomic.LoadInt64(&bytesDone),
					SpeedBPS:        speed,
				})
			}

			var counted int64
			countedBytes := func(delta int64) {
				counted += delta
				onBytes(delta)
			}
			_, err := downloadOneFile(dctx, client, task, gameDir, countedBytes)
			if err == nil && task.fileSize > 0 && counted != task.fileSize {
				atomic.AddInt64(&bytesDone, task.fileSize-counted)
			}
			if err != nil {
				if dctx.Err() != nil {
					return
				}
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", task.relPath, err)
					dcancel()
				}
				mu.Unlock()
				return
			}
			newDone := atomic.AddInt32(&filesDone, 1)

			mu.Lock()
			elapsed := time.Since(speedWindow).Seconds()
			var speed float64
			if elapsed > 0 {
				speed = float64(atomic.LoadInt64(&speedBytes)) / elapsed
			}
			if elapsed > 1 {
				speedWindow = time.Now()
				atomic.StoreInt64(&speedBytes, 0)
			}
			mu.Unlock()

			report(ImportProgress{
				Stage:           StageDownloading,
				CurrentFile:     task.relPath,
				FilesTotal:      len(tasks),
				FilesCompleted:  int(newDone),
				BytesTotal:      bytesTotal,
				BytesDownloaded: atomic.LoadInt64(&bytesDone),
				SpeedBPS:        speed,
			})
		}(t)
	}
	wg.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if firstErr != nil {
		report(ImportProgress{Stage: StageDownloading, Done: true, Error: firstErr})
		return firstErr
	}
	return nil
}

// progressReader — обгортка io.Reader.
type progressReader struct {
	r       io.Reader
	onBytes func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 && p.onBytes != nil {
		p.onBytes(int64(n))
	}
	return n, err
}

func (p *progressReader) Close() error {
	if c, ok := p.r.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

var downloadResponseHeaderTimeout = 20 * time.Second

var downloadStallTimeout = 15 * time.Second

var downloadMaxAttempts = 3

// retryableDownloadError — тимчасова помилка завантаження (стіл з'єднання, обрив, 5xx, 429).
type retryableDownloadError struct{ msg string }

func (e *retryableDownloadError) Error() string { return e.msg }

// fatalDownloadError — постійна помилка (404, 401/403, битий SHA1): повторювати безглуздо.
type fatalDownloadError struct{ msg string }

func (e *fatalDownloadError) Error() string { return e.msg }

// stallReader обриває читання з'єднання, якщо за stallTimeout не прийшло жодного байта.
type stallReader struct {
	r         io.ReadCloser
	timer     *time.Timer
	timeout   time.Duration
	mu        sync.Mutex
	stalled   bool
	done      chan struct{}
	closeOnce sync.Once
}

func newStallReader(ctx context.Context, r io.ReadCloser, timeout time.Duration) *stallReader {
	s := &stallReader{r: r, timeout: timeout, done: make(chan struct{})}
	s.timer = time.AfterFunc(timeout, s.stall)
	go func() {
		defer crashguard.Recover("newStallReader")
		select {
		case <-ctx.Done():
		case <-s.done:
			return
		}
		s.mu.Lock()
		if !s.stalled {
			s.stalled = true
			s.r.Close()
		}
		s.mu.Unlock()
	}()
	return s
}

func (s *stallReader) stall() {
	s.mu.Lock()
	if !s.stalled {
		s.stalled = true
		s.r.Close()
	}
	s.mu.Unlock()
}

func (s *stallReader) Read(b []byte) (int, error) {
	s.mu.Lock()
	stalled := s.stalled
	s.mu.Unlock()
	if stalled {
		return 0, &retryableDownloadError{msg: fmt.Sprintf("з'єднання завмерло (жодного байта за %s)", s.timeout)}
	}
	n, rerr := s.r.Read(b)
	if n > 0 {
		s.timer.Stop()
		s.timer = time.AfterFunc(s.timeout, s.stall)
	}
	if rerr != nil {
		s.mu.Lock()
		stalled = s.stalled
		s.mu.Unlock()
		if stalled {
			return n, &retryableDownloadError{msg: fmt.Sprintf("з'єднання завмерло (жодного байта за %s)", s.timeout)}
		}
	}
	return n, rerr
}

func (s *stallReader) Close() error {
	s.timer.Stop()
	s.closeOnce.Do(func() { close(s.done) })
	return s.r.Close()
}

// downloadOneFile качає один файл модпаку з retry-циклом.
func downloadOneFile(ctx context.Context, client *http.Client, task importTask, gameDir string, onBytes func(int64)) (int64, error) {
	if task.mrpack {
		if err := mrpackDownloadURL(task.url, false); err != nil {
			return 0, err
		}
		cp := *client
		previous := client.CheckRedirect
		cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if err := mrpackDownloadURL(req.URL.String(), true); err != nil {
				return err
			}
			if err := protectDownloadRedirect(req, via); err != nil {
				return err
			}
			if previous != nil {
				return previous(req, via)
			}
			return nil
		}
		client = &cp
	}
	cleanRel := filepath.Clean(task.relPath)
	if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return 0, &fatalDownloadError{msg: fmt.Sprintf("недопустимий шлях файлу в маніфесті: %s", task.relPath)}
	}
	if err := shsync.ValidateRelPath(task.relPath); err != nil {
		return 0, &fatalDownloadError{msg: fmt.Sprintf("небезпечний файл у збірці: %v", err)}
	}
	dest := filepath.Join(gameDir, cleanRel)
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return 0, err
	}

	if task.sha1 != "" && fileExists(dest) && fileMatchesImportTask(dest, task) {
		if onBytes != nil {
			onBytes(task.fileSize)
		}
		return task.fileSize, nil
	}

	var lastErr error
	for attempt := 1; attempt <= downloadMaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if attempt > 1 {
			select {
			case <-time.After(time.Duration(attempt-1) * 2 * time.Second):
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
		n, err := downloadOneAttempt(ctx, client, task, dest, onBytes)
		if err == nil {
			return n, nil
		}
		lastErr = err
		var retry *retryableDownloadError
		if !errors.As(err, &retry) {
			return 0, err
		}
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	return 0, fmt.Errorf("%d спроби завантаження не вдалися: %w", downloadMaxAttempts, lastErr)
}

// downloadOneAttempt — одна спроба завантаження файлу з Range-докачкою, stall-детектором і перевіркою SHA1.
func downloadOneAttempt(ctx context.Context, client *http.Client, task importTask, dest string, onBytes func(int64)) (int64, error) {
	tmp := dest + ".part"
	var resumeFrom int64
	if fi, err := os.Stat(tmp); err == nil {
		resumeFrom = fi.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "shaurma-team/shaurma-launcher/2.0 (+custompack-import; +https://github.com/B23101/Shaurma-Launcher)")
	if IsCurseForgeCDNURL(task.url) && HasCurseForgeAPIKey() {
		req.Header.Set("x-api-key", CurseForgeAPIKeyValue())
	}
	if resumeFrom > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
	}

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, &retryableDownloadError{msg: fmt.Sprintf("помилка з'єднання: %v", err)}
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case 200:
		resumeFrom = 0
	case 206:
	case 416:
		if task.sha1 != "" && fileExists(tmp) && fileMatchesImportTask(tmp, task) {
			if err := os.Rename(tmp, dest); err == nil {
				return 0, nil
			}
		}
		os.Remove(tmp)
		return 0, &retryableDownloadError{msg: "Range-запит не задоволено (HTTP 416)"}
	case 429:
		return 0, &retryableDownloadError{msg: "HTTP 429 (забагато запитів до CDN)"}
	default:
		if resp.StatusCode >= 500 {
			return 0, &retryableDownloadError{msg: fmt.Sprintf("HTTP %d (серверна помилка CDN)", resp.StatusCode)}
		}
		os.Remove(tmp)
		return 0, &fatalDownloadError{msg: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resumeFrom == 0 {
		flags |= os.O_TRUNC
	}
	out, err := os.OpenFile(tmp, flags, 0644)
	if err != nil {
		return 0, err
	}
	if resumeFrom > 0 {
		if _, err := out.Seek(resumeFrom, io.SeekStart); err != nil {
			out.Close()
			return 0, err
		}
	}

	hasher := sha1.New()
	var writer io.Writer = out
	if task.sha1 != "" {
		writer = io.MultiWriter(out, hasher)
		if resumeFrom > 0 {
			if pf, err := os.Open(tmp); err == nil {
				io.Copy(hasher, io.LimitReader(pf, resumeFrom))
				pf.Close()
			}
		}
	}

	body := resp.Body
	if onBytes != nil {
		body = &progressReader{r: resp.Body, onBytes: onBytes}
	}
	body = newStallReader(ctx, body, downloadStallTimeout)
	defer body.Close()

	var input io.Reader = body
	if task.mrpack {
		if resumeFrom > task.fileSize {
			out.Close()
			os.Remove(tmp)
			return 0, &fatalDownloadError{msg: "partial file exceeds expected size"}
		}
		input = io.LimitReader(body, task.fileSize-resumeFrom+1)
	}
	n, copyErr := io.Copy(writer, input)
	closeErr := out.Close()
	if copyErr != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, &retryableDownloadError{msg: fmt.Sprintf("обрив під час завантаження: %v", copyErr)}
	}
	if closeErr != nil {
		return 0, &retryableDownloadError{msg: fmt.Sprintf("помилка запису файлу: %v", closeErr)}
	}
	if task.sha1 != "" {
		sum := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(sum, task.sha1) {
			os.Remove(tmp)
			return 0, &fatalDownloadError{msg: fmt.Sprintf("SHA1 не збігається (очікувано %s, отримано %s)", task.sha1, sum)}
		}
	}
	if task.mrpack && !fileMatchesImportTask(tmp, task) {
		os.Remove(tmp)
		return 0, &fatalDownloadError{msg: "mrpack SHA512 or size mismatch"}
	}
	if err := os.Rename(tmp, dest); err != nil {
		return 0, err
	}
	return n, nil
}

func fileMatchesImportTask(name string, task importTask) bool {
	if task.sha1 != "" && !fileMatchesSHA1(name, task.sha1) {
		return false
	}
	if task.sha512 == "" {
		return true
	}
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha512.New()
	n, err := io.Copy(h, f)
	return err == nil && (!task.mrpack || n == task.fileSize) && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), task.sha512)
}
