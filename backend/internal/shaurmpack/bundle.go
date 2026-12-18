package shaurmpack

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/fsutil"
	"strings"
	"sync"
	"time"
)

const (
	BundleExtension = ".shaurmbundle"

	BundleManifestFile = "bundle.json"

	BundleFilesFile = "files.json"
)

// BundleManifest — головний маніфест .shaurmbundle файлу.
type BundleManifest struct {
	Format string `json:"format"`

	Packs []BundlePackInfo `json:"packs"`

	Launcher    LauncherMeta `json:"launcher"`
	CreatedAt   string       `json:"createdAt"`
	Description string       `json:"description,omitempty"`
}

// BundlePackInfo — інформація про одну збірку в бандлі.
type BundlePackInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Color          string `json:"color,omitempty"`
	MCVersion      string `json:"mcVersion"`
	Loader         string `json:"loader"`
	LoaderVersion  string `json:"loaderVersion,omitempty"`
	IconPath       string `json:"iconPath,omitempty"`
	BackgroundPath string `json:"backgroundPath,omitempty"`
	FileCount      int    `json:"fileCount"`
	BundledCount   int    `json:"bundledCount"`
	ResolvedCount  int    `json:"resolvedCount"`
}

// BundleFiles — вміст packs/<id>/files.json.
type BundleFiles struct {
	Files []PackFile `json:"files"`
}

// BundleExportOptions — параметри експорту бандла.
type BundleExportOptions struct {
	Packs []BundlePackExport

	LauncherName    string
	LauncherVersion string
	LauncherBuild   int

	ResolveCurseForge func(sha1hex string, fileName string, fileSize int64) *CurseForgeSource
	ResolveModrinth   func(sha1hex string, fileName string, fileSize int64) *ModrinthSource

	ResolveModrinthBatch   ModrinthBatchResolver
	ResolveCurseForgeBatch CurseForgeBatchResolver
	SHA1Of                 func(absPath string) (string, error)

	Context context.Context

	Description string

	Progress func(done, total int, packID string)

	OutPath string
}

// BundlePackExport — дані однієї збірки для експорту в бандл.
type BundlePackExport struct {
	PackData []byte
	PackID   string
	GameDir  string

	IconFile       string
	BackgroundFile string
}

// BundleExportResult — результат експорту бандла.
type BundleExportResult struct {
	OutPath    string
	PackCount  int
	TotalFiles int
	TotalSize  int64
	Hash       string
}

// BundleImportOptions — параметри імпорту бандла.
type BundleImportOptions struct {
	ShaurmBundlePath string

	TargetBaseDir string

	IDMap map[string]string

	Progress func(done, total int, packID string)

	ResolveDownload func(destPath string, pf PackFile) error

	ResolveDownloadHashed func(destPath string, pf PackFile) (sha1Hex string, err error)
}

// BundleImportResult — результат імпорту бандла.
type BundleImportResult struct {
	Packs      []BundleImportPack
	TotalFiles int
}

// BundleImportPack — результат імпорту однієї збірки з бандла.
type BundleImportPack struct {
	PackID       string
	Name         string
	GameDir      string
	FilesTotal   int
	FilesCopied  int
	FilesLinked  int
	FilesMissing int
}

const maxBundlePacks = 1024

// ExportBundle експортує кілька збірок в .shaurmbundle файл. Файл з'являється лише після успішного експорту.
func ExportBundle(opts BundleExportOptions) (*BundleExportResult, error) {
	if opts.OutPath == "" {
		return exportBundleTo(opts)
	}
	final := opts.OutPath
	var res *BundleExportResult
	err := atomicfile.WriteVia(final, func(tmp string) error {
		opts.OutPath = tmp
		var err error
		res, err = exportBundleTo(opts)
		return err
	})
	if err != nil {
		return nil, err
	}
	res.OutPath = final
	return res, nil
}

// exportBundleTo пише бандл у файл opts.OutPath.
func exportBundleTo(opts BundleExportOptions) (*BundleExportResult, error) {
	if opts.OutPath == "" {
		return nil, fmt.Errorf("outPath порожній")
	}
	if len(opts.Packs) == 0 {
		return nil, fmt.Errorf("немає збірок для експорту")
	}
	if opts.LauncherName == "" {
		opts.LauncherName = "Shaurma Launcher"
	}
	if opts.LauncherVersion == "" {
		opts.LauncherVersion = "dev"
	}

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	rs := resolverSet{
		modrinth:        opts.ResolveModrinth,
		curseforge:      opts.ResolveCurseForge,
		modrinthBatch:   opts.ResolveModrinthBatch,
		curseforgeBatch: opts.ResolveCurseForgeBatch,
		sha1Of:          opts.SHA1Of,
	}

	bundle := BundleManifest{
		Format:      "shaurmbundle",
		Description: opts.Description,
		Launcher: LauncherMeta{
			Name:    opts.LauncherName,
			Version: opts.LauncherVersion,
			Build:   opts.LauncherBuild,
		},
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	exportable := 0
	for _, p := range opts.Packs {
		if len(p.PackData) > 0 && p.GameDir != "" {
			exportable++
		}
	}

	if exportable > maxBundlePacks {
		return nil, fmt.Errorf("у бандлі дозволено до %d збірок", maxBundlePacks)
	}

	outFile, err := os.Create(opts.OutPath)
	if err != nil {
		return nil, fmt.Errorf("створення файлу: %w", err)
	}
	defer outFile.Close()
	zipWriter := zip.NewWriter(outFile)
	defer zipWriter.Close()

	var totalFiles int
	var totalSize int64

	if opts.Progress != nil && exportable > 0 {
		opts.Progress(0, exportable, "")
	}

	for _, pack := range opts.Packs {
		if len(pack.PackData) == 0 || pack.GameDir == "" {
			continue
		}

		var packFields struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Description    string `json:"description"`
			Color          string `json:"color"`
			MCVersion      string `json:"mcVersion"`
			Loader         string `json:"loader"`
			LoaderVersion  string `json:"loaderVersion"`
			IconPath       string `json:"iconPath"`
			BackgroundPath string `json:"backgroundPath"`
		}
		if err := json.Unmarshal(pack.PackData, &packFields); err != nil {
			continue
		}

		packID := pack.PackID
		if packID == "" {
			packID = packFields.ID
		}
		if packID == "" {
			packID = "unknown"
		}

		packPrefix := "packs/" + packID + "/"
		info := BundlePackInfo{
			ID:            packID,
			Name:          packFields.Name,
			Description:   packFields.Description,
			Color:         packFields.Color,
			MCVersion:     packFields.MCVersion,
			Loader:        packFields.Loader,
			LoaderVersion: packFields.LoaderVersion,
		}

		if err := addBytesToZip(zipWriter, packPrefix+"instance.json", pack.PackData); err != nil {
			return nil, fmt.Errorf("instance.json %s: %w", packID, err)
		}

		iconSrc := pack.IconFile
		if iconSrc == "" && packFields.IconPath != "" {
			iconSrc = filepath.Join(pack.GameDir, filepath.FromSlash(packFields.IconPath))
		}
		if iconSrc != "" {
			if data, err := os.ReadFile(iconSrc); err == nil {
				if err := addBytesToZip(zipWriter, packPrefix+"icon.png", data); err == nil {
					info.IconPath = "icon.png"
				}
			}
		}
		bgSrc := pack.BackgroundFile
		if bgSrc == "" && packFields.BackgroundPath != "" {
			bgSrc = filepath.Join(pack.GameDir, filepath.FromSlash(packFields.BackgroundPath))
		}
		if bgSrc != "" {
			if data, err := os.ReadFile(bgSrc); err == nil {
				if err := addBytesToZip(zipWriter, packPrefix+"background.png", data); err == nil {
					info.BackgroundPath = "background.png"
				}
			}
		}

		cands := collectCandidates(pack.GameDir, nil)
		planned := planFiles(ctx, cands, rs, nil)
		if cerr := ctx.Err(); cerr != nil {
			return nil, fmt.Errorf("експорт скасовано: %w", cerr)
		}

		var sourced []PackFile
		for _, pl := range planned {
			if pl.err != nil {
				continue
			}
			totalSize += pl.size
			switch pl.dest {
			case destSource:
				info.ResolvedCount++
				sourced = append(sourced, pl.pf)
			case destBundled:
				info.BundledCount++
				if err := addFileToZip(zipWriter, pl.abs, packPrefix+BundledDir+pl.rel); err != nil {
					return nil, fmt.Errorf("сканування %s: %w", packID, err)
				}
			default:
				if err := addFileToZip(zipWriter, pl.abs, packPrefix+OverridesDir+pl.rel); err != nil {
					return nil, fmt.Errorf("сканування %s: %w", packID, err)
				}
			}
			info.FileCount++
			totalFiles++
		}
		if len(sourced) > 0 {
			if err := addJSONToZip(zipWriter, packPrefix+BundleFilesFile, BundleFiles{Files: sourced}); err != nil {
				return nil, fmt.Errorf("files.json %s: %w", packID, err)
			}
		}

		bundle.Packs = append(bundle.Packs, info)
		if opts.Progress != nil {
			opts.Progress(len(bundle.Packs), exportable, packID)
		}
	}

	bundleData, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("маніфест JSON: %w", err)
	}
	if err := addBytesToZip(zipWriter, BundleManifestFile, bundleData); err != nil {
		return nil, fmt.Errorf("додавання bundle.json: %w", err)
	}

	if err := zipWriter.Close(); err != nil {
		return nil, fmt.Errorf("закриття ZIP: %w", err)
	}
	outFile.Close()

	hash, err := fsutil.SHA1File(opts.OutPath)
	if err != nil {
		return nil, err
	}

	return &BundleExportResult{
		OutPath:    opts.OutPath,
		PackCount:  len(bundle.Packs),
		TotalFiles: totalFiles,
		TotalSize:  totalSize,
		Hash:       hash,
	}, nil
}

// ReadBundleManifest читає bundle.json з .shaurmbundle файлу.
func ReadBundleManifest(path string) (*BundleManifest, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("відкриття .shaurmbundle: %w", err)
	}
	defer r.Close()
	if err := validatePackArchive(r.File, 64<<30); err != nil {
		return nil, err
	}

	return readBundleManifest(r)
}

func readBundleManifest(r *zip.ReadCloser) (*BundleManifest, error) {
	for _, f := range r.File {
		if f.Name == BundleManifestFile {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			var bundle BundleManifest
			if err := json.NewDecoder(io.LimitReader(rc, 16<<20)).Decode(&bundle); err != nil {
				return nil, fmt.Errorf("парсинг bundle.json: %w", err)
			}
			if len(bundle.Packs) > maxBundlePacks {
				return nil, fmt.Errorf("у бандлі дозволено до %d збірок", maxBundlePacks)
			}
			return &bundle, nil
		}
	}
	return nil, fmt.Errorf("bundle.json не знайдено в архіві")
}

// readBundleFiles читає packs/<id>/files.json (nil, якщо його немає/битий).
func readBundleFiles(files []*zip.File, packPrefix string) []PackFile {
	want := packPrefix + BundleFilesFile
	for _, f := range files {
		if f.Name != want {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		defer rc.Close()
		var bf BundleFiles
		if err := json.NewDecoder(io.LimitReader(rc, 16<<20)).Decode(&bf); err != nil {
			return nil
		}
		return bf.Files
	}
	return nil
}

// ImportBundle розпаковує .shaurmbundle та створює папки збірок.
func ImportBundle(opts BundleImportOptions) (*BundleImportResult, error) {
	if opts.ShaurmBundlePath == "" {
		return nil, fmt.Errorf("shaurmBundlePath порожній")
	}
	if opts.TargetBaseDir == "" {
		return nil, fmt.Errorf("targetBaseDir порожній")
	}

	r, err := zip.OpenReader(opts.ShaurmBundlePath)
	if err != nil {
		return nil, fmt.Errorf("відкриття .shaurmbundle: %w", err)
	}
	defer r.Close()
	if err := validatePackArchive(r.File, 64<<30); err != nil {
		return nil, err
	}

	bundle, err := readBundleManifest(r)
	if err != nil {
		return nil, err
	}

	entries := make(map[string][]*zip.File)
	for _, f := range r.File {
		rel := strings.TrimSuffix(f.Name, "/")
		if rel == "" {
			continue
		}
		if _, err := safeDestination(opts.TargetBaseDir, rel); err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("bundle symlink")
		}
		if rest, ok := strings.CutPrefix(f.Name, "packs/"); ok {
			if id, _, ok := strings.Cut(rest, "/"); ok {
				entries[id] = append(entries[id], f)
			}
		}
	}
	result := &BundleImportResult{}

	total := len(bundle.Packs)
	done := 0
	for _, packInfo := range bundle.Packs {
		destID := packInfo.ID
		if opts.IDMap != nil {
			if mapped, ok := opts.IDMap[packInfo.ID]; ok && mapped != "" {
				destID = mapped
			}
		}
		if destID == "" {
			destID = "pack"
		}

		if strings.ContainsAny(packInfo.ID, "/\\:") || packInfo.ID == "." || packInfo.ID == ".." {
			return nil, fmt.Errorf("invalid bundle pack ID")
		}
		if strings.ContainsAny(destID, "/\\:") {
			return nil, fmt.Errorf("invalid destination ID")
		}
		if err := os.MkdirAll(opts.TargetBaseDir, 0755); err != nil {
			return nil, err
		}
		baseID := destID
		var packDir string
		for suffix := 2; ; suffix++ {
			packDir, err = safeDestination(opts.TargetBaseDir, destID)
			if err != nil {
				return nil, err
			}
			err = os.Mkdir(packDir, 0755)
			if err == nil {
				break
			}
			if !os.IsExist(err) {
				return nil, err
			}
			destID = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		gameDir := filepath.Join(packDir, ".minecraft")
		if err := os.MkdirAll(gameDir, 0755); err != nil {
			return nil, fmt.Errorf("створення теки %s: %w", destID, err)
		}

		packResult := BundleImportPack{
			PackID:  destID,
			Name:    packInfo.Name,
			GameDir: gameDir,
		}

		packPrefix := "packs/" + packInfo.ID + "/"

		var toDownload []PackFile
		for _, pf := range readBundleFiles(entries[packInfo.ID], packPrefix) {
			if _, err := safeDestination(gameDir, pf.Path); err != nil {
				return nil, err
			}
			if pf.HasWorkingSource() {
				toDownload = append(toDownload, pf)
			}
		}

		for _, f := range entries[packInfo.ID] {
			relInPack := strings.TrimPrefix(f.Name, packPrefix)

			switch {
			case strings.HasPrefix(relInPack, OverridesDir):
				relPath := strings.TrimPrefix(relInPack, OverridesDir)
				if relPath == "" {
					continue
				}
				if err := extractFile(f, gameDir, relPath); err != nil {
					return nil, err
				} else {
					packResult.FilesCopied++
					packResult.FilesTotal++
				}

			case strings.HasPrefix(relInPack, BundledDir):
				relPath := strings.TrimPrefix(relInPack, BundledDir)
				if relPath == "" {
					continue
				}
				if err := extractFile(f, gameDir, relPath); err != nil {
					return nil, err
				} else {
					packResult.FilesCopied++
					packResult.FilesTotal++
				}

			case relInPack == "instance.json":
				if err := importInstanceMetadata(f, packDir, destID); err != nil {
					return nil, fmt.Errorf("instance.json %s: %w", packInfo.ID, err)
				}

			case relInPack == "icon.png":
				if err := extractFile(f, packDir, "icon.png"); err != nil {
					return nil, err
				}

			case relInPack == "background.png":
				if err := extractFile(f, packDir, "background.png"); err != nil {
					return nil, err
				}
			}
		}

		if len(toDownload) > 0 {
			var mu sync.Mutex
			runPool(context.Background(), len(toDownload), func(i int) {
				pf := toDownload[i]
				var err error
				if opts.ResolveDownload == nil && opts.ResolveDownloadHashed == nil {
					err = fmt.Errorf("немає ResolveDownload")
				} else {
					err = resolveVerified(ImportOptions{TargetGameDir: gameDir, ResolveDownload: opts.ResolveDownload, ResolveDownloadHashed: opts.ResolveDownloadHashed}, pf)
				}
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					packResult.FilesMissing++
					return
				}
				packResult.FilesLinked++
				packResult.FilesTotal++
			})
		}

		result.Packs = append(result.Packs, packResult)
		result.TotalFiles += packResult.FilesTotal
		done++
		if opts.Progress != nil {
			opts.Progress(done, total, destID)
		}
	}

	return result, nil
}

// BundleToShaurmaPack конвертує один пак з бандла в .shaurmpack.
func BundleToShaurmaPack(bundlePath string, packID string, outPath string) error {
	return atomicfile.WriteVia(outPath, func(tmp string) error { return bundleToShaurmaPack(bundlePath, packID, tmp) })
}

func bundleToShaurmaPack(bundlePath string, packID string, outPath string) error {
	r, err := zip.OpenReader(bundlePath)
	if err != nil {
		return err
	}
	defer r.Close()

	bundle, err := ReadBundleManifest(bundlePath)
	if err != nil {
		return err
	}

	var packInfo *BundlePackInfo
	for i := range bundle.Packs {
		if bundle.Packs[i].ID == packID {
			packInfo = &bundle.Packs[i]
			break
		}
	}
	if packInfo == nil {
		return fmt.Errorf("збірку %q не знайдено в бандлі", packID)
	}

	outFile, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	zipWriter := zip.NewWriter(outFile)
	defer zipWriter.Close()

	packPrefix := "packs/" + packID + "/"
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, packPrefix) {
			continue
		}
		relInPack := strings.TrimPrefix(f.Name, packPrefix)

		var destName string
		switch {
		case strings.HasPrefix(relInPack, OverridesDir):
			destName = relInPack
		case strings.HasPrefix(relInPack, BundledDir):
			destName = relInPack
		case relInPack == "instance.json":
			destName = ManifestFile
		case relInPack == "icon.png":
			destName = relInPack
		case relInPack == "background.png":
			destName = relInPack
		default:
			continue
		}

		src, err := f.Open()
		if err != nil {
			continue
		}
		header, err := zip.FileInfoHeader(f.FileInfo())
		if err != nil {
			src.Close()
			continue
		}
		header.Name = destName
		header.Method = zip.Deflate
		dst, err := zipWriter.CreateHeader(header)
		if err != nil {
			src.Close()
			continue
		}
		io.Copy(dst, src)
		src.Close()
	}

	instancePath := packPrefix + "instance.json"
	for _, f := range r.File {
		if f.Name == instancePath {
			src, _ := f.Open()
			if src != nil {
				var inst map[string]interface{}
				json.NewDecoder(src).Decode(&inst)
				src.Close()
				if _, ok := inst["versionId"]; !ok {
					inst["versionId"] = "1.0.0"
				}
				if sourced := readBundleFiles(r.File, packPrefix); len(sourced) > 0 {
					inst["files"] = sourced
				}
				data, _ := json.MarshalIndent(inst, "", "  ")
				addBytesToZip(zipWriter, ManifestFile, data)
			}
			break
		}
	}

	return nil
}

var presetIconName = regexp.MustCompile(`^ti-[a-z0-9-]{1,60}$`)

// Imported instance settings are data, never permission to execute commands or use local paths.
func importInstanceMetadata(f *zip.File, packDir, id string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	var input map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&input); err != nil {
		return err
	}
	output := map[string]json.RawMessage{}
	for _, key := range []string{"name", "description", "color", "mcVersion", "loader", "loaderVersion", "useCustomRam", "minRamMb", "maxRamMb", "fullscreenOverride", "windowWidthOverride", "windowHeightOverride"} {
		if value, ok := input[key]; ok {
			output[key] = value
		}
	}
	// Пресет-іконка — лише назва класу; приймаємо тільки такий вигляд.
	var icon string
	if json.Unmarshal(input["icon"], &icon) == nil && presetIconName.MatchString(icon) {
		output["icon"], _ = json.Marshal(icon)
	}
	output["id"], _ = json.Marshal(id)
	output["source"] = json.RawMessage(`"import"`)
	for key, name := range map[string]string{"iconPath": "icon.png", "backgroundPath": "background.png"} {
		var original string
		if json.Unmarshal(input[key], &original) == nil && original != "" {
			output[key], _ = json.Marshal(filepath.Join(packDir, name))
		}
	}
	data, err := json.Marshal(output)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(packDir)
	if err != nil {
		return err
	}
	defer root.Close()
	out, err := root.OpenFile("instance.json", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
