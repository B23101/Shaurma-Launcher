package shaurmpack

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/export"
	"shaurma-launcher-backend/internal/fsutil"
)

// ExportOptions — параметри експорту в .shaurmpack.
type ExportOptions struct {
	GameDir string

	IconFile string

	PackID      string
	Name        string
	VersionID   string
	Description string
	Authors     []string
	License     string
	Changelog   string
	ProjectURL  string
	Color       string
	Icon        string

	GameVersion   string
	Loader        string
	LoaderVersion string

	LauncherName    string
	LauncherVersion string
	LauncherBuild   int

	IncludePaths []string
	ExcludePaths []string

	ResolveCurseForge func(sha1hex string, fileName string, fileSize int64) *CurseForgeSource
	ResolveModrinth   func(sha1hex string, fileName string, fileSize int64) *ModrinthSource

	ResolveModrinthBatch   ModrinthBatchResolver
	ResolveCurseForgeBatch CurseForgeBatchResolver

	SHA1Of func(absPath string) (string, error)

	Context context.Context

	Personalization *Personalization

	OutPath string

	Progress func(done int, total int, fileName string)
}

// ExportResult — результат експорту.
type ExportResult struct {
	OutPath       string
	TotalFiles    int
	BundledFiles  int
	ResolvedFiles int
	TotalSize     int64
	Hash          string
}

// Export створює .shaurmpack файл з вказаної збірки. Файл з'являється лише після успішного пакування.
func Export(opts ExportOptions) (*ExportResult, error) {
	if opts.OutPath == "" {
		return exportTo(opts)
	}
	final := opts.OutPath
	var res *ExportResult
	err := atomicfile.WriteVia(final, func(tmp string) error {
		opts.OutPath = tmp
		var err error
		res, err = exportTo(opts)
		return err
	})
	if err != nil {
		return nil, err
	}
	res.OutPath = final
	return res, nil
}

// exportTo пакує збірку у файл opts.OutPath.
func exportTo(opts ExportOptions) (*ExportResult, error) {
	if opts.GameDir == "" {
		return nil, fmt.Errorf("gameDir порожній")
	}
	if opts.OutPath == "" {
		return nil, fmt.Errorf("outPath порожній")
	}
	if opts.Name == "" {
		opts.Name = "Unnamed Pack"
	}
	if opts.VersionID == "" {
		opts.VersionID = "1.0.0"
	}
	if opts.LauncherName == "" {
		opts.LauncherName = "Shaurma Launcher"
	}
	if opts.LauncherVersion == "" {
		opts.LauncherVersion = "dev"
	}

	filter := export.NewPathFilter(opts.IncludePaths, opts.ExcludePaths)

	var manifest Manifest
	manifest.Version = FormatVersion
	manifest.PackID = opts.PackID
	manifest.Name = opts.Name
	manifest.Description = opts.Description
	manifest.VersionID = opts.VersionID
	manifest.Authors = opts.Authors
	manifest.License = opts.License
	manifest.Changelog = opts.Changelog
	manifest.ProjectURL = opts.ProjectURL
	manifest.Color = opts.Color
	manifest.GameVersion = opts.GameVersion
	manifest.Loader = opts.Loader
	manifest.LoaderVersion = opts.LoaderVersion
	manifest.Icon = opts.Icon
	manifest.Launcher = LauncherMeta{
		Name:    opts.LauncherName,
		Version: opts.LauncherVersion,
		Build:   opts.LauncherBuild,
	}
	manifest.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	cands := collectCandidates(opts.GameDir, filter)
	totalFiles := len(cands)

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	if opts.Progress != nil && totalFiles > 0 {
		opts.Progress(0, totalFiles, "")
	}

	rs := resolverSet{
		modrinth:        opts.ResolveModrinth,
		curseforge:      opts.ResolveCurseForge,
		modrinthBatch:   opts.ResolveModrinthBatch,
		curseforgeBatch: opts.ResolveCurseForgeBatch,
		sha1Of:          opts.SHA1Of,
	}
	planned := planFiles(ctx, cands, rs, func(done int, name string) {
		if opts.Progress != nil && done < totalFiles {
			opts.Progress(done, totalFiles, name)
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("експорт скасовано: %w", err)
	}
	for _, pl := range planned {
		if pl.err != nil {
			return nil, pl.err
		}
	}

	outFile, err := os.Create(opts.OutPath)
	if err != nil {
		return nil, fmt.Errorf("створення файлу: %w", err)
	}
	defer outFile.Close()

	zipWriter := zip.NewWriter(outFile)
	defer zipWriter.Close()

	var totalSize int64
	var bundledCount, resolvedCount, overrideCount int
	manifest.Files = make([]PackFile, 0, len(planned))
	for _, pl := range planned {
		totalSize += pl.size
		switch pl.dest {
		case destSource:
			resolvedCount++
		case destBundled:
			bundledCount++
			if err := addFileToZip(zipWriter, pl.abs, BundledDir+pl.rel); err != nil {
				return nil, fmt.Errorf("додавання bundled %s: %w", pl.rel, err)
			}
		default:
			overrideCount++
			if err := addFileToZip(zipWriter, pl.abs, OverridesDir+pl.rel); err != nil {
				return nil, fmt.Errorf("додавання override %s: %w", pl.rel, err)
			}
		}
		manifest.Files = append(manifest.Files, pl.pf)
	}
	if opts.Progress != nil && totalFiles > 0 {
		opts.Progress(totalFiles, totalFiles, "")
	}

	manifest.OverrideCount = overrideCount
	manifest.BundledCount = bundledCount
	manifest.ResolvedCount = resolvedCount

	if opts.Personalization != nil {
		if err := addJSONToZip(zipWriter, MetadataDir+"personalization.json", opts.Personalization); err != nil {
			return nil, fmt.Errorf("додавання personalization: %w", err)
		}
	}

	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("маніфест JSON: %w", err)
	}
	if err := addBytesToZip(zipWriter, ManifestFile, manifestData); err != nil {
		return nil, fmt.Errorf("додавання manifest: %w", err)
	}

	if opts.IconFile != "" {
		if st, err := os.Stat(opts.IconFile); err == nil && !st.IsDir() && st.Size() > 0 && st.Size() <= 2*1024*1024 {
			if data, rerr := os.ReadFile(opts.IconFile); rerr == nil {
				_ = addBytesToZip(zipWriter, "icon.png", data)
			}
		}
	}

	if err := zipWriter.Close(); err != nil {
		return nil, fmt.Errorf("закриття ZIP: %w", err)
	}
	outFile.Close()

	fileHash, err := fsutil.SHA1File(opts.OutPath)
	if err != nil {
		return nil, err
	}

	return &ExportResult{
		OutPath:       opts.OutPath,
		TotalFiles:    len(manifest.Files),
		BundledFiles:  bundledCount,
		ResolvedFiles: resolvedCount,
		TotalSize:     totalSize,
		Hash:          fileHash,
	}, nil
}

// resolvableFile — чи має сенс питати Modrinth/CurseForge про цей файл.
func resolvableFile(fileType FileType, relPath string) bool {
	switch fileType {
	case FileTypeMod, FileTypeResourcePack, FileTypeShaderPack:
	default:
		return false
	}
	switch strings.ToLower(filepath.Ext(relPath)) {
	case ".jar", ".zip", ".litemod":
		return true
	}
	return false
}

func addFileToZip(zw *zip.Writer, srcPath, destPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}

	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = destPath
	header.Method = zipMethodFor(srcPath)

	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, f)
	return err
}

// zipMethodFor — Store для вже стиснутих форматів (jar/zip/png/ogg…).
func zipMethodFor(name string) uint16 {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jar", ".zip", ".litemod", ".png", ".jpg", ".jpeg", ".gif", ".ogg", ".mp3", ".mp4", ".gz", ".7z", ".mrpack":
		return zip.Store
	}
	return zip.Deflate
}

func addBytesToZip(zw *zip.Writer, name string, data []byte) error {
	header := &zip.FileHeader{
		Name:   name,
		Method: zip.Deflate,
	}
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

func addJSONToZip(zw *zip.Writer, name string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return addBytesToZip(zw, name, data)
}

func detectFileType(path string) FileType {
	lower := strings.ToLower(path)
	switch {
	case strings.HasPrefix(lower, "mods/") && strings.HasSuffix(lower, ".jar"):
		return FileTypeMod
	case strings.HasPrefix(lower, "mods/") && strings.HasSuffix(lower, ".zip"):
		return FileTypeMod
	case strings.HasPrefix(lower, "resourcepacks/") || strings.HasPrefix(lower, "resourcepacks\\"):
		return FileTypeResourcePack
	case strings.HasPrefix(lower, "shaderpacks/") || strings.HasPrefix(lower, "shaderpacks\\"):
		return FileTypeShaderPack
	case strings.HasPrefix(lower, "config/"):
		return FileTypeConfig
	default:
		return FileTypeOther
	}
}

func shouldSkipFile(relPath string) bool {
	lower := strings.ToLower(relPath)

	skipPrefixes := []string{
		"logs/",
		"crash-reports/",
		"libraries/",
		"versions/",
		"assets/",
		"bin/",
		"caches/",
		".fabric/",
		".shaurma/",
	}
	for _, p := range skipPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}

	skipFiles := []string{
		"server-icon.png",
		"options.txt",
		"usercache.json",
		"usernamecache.json",
		"launcher_profiles.json",
	}
	for _, ext := range []string{".shaurmpack", ".shaurmbundle", ".mrpack", ".zip"} {
		if strings.HasSuffix(lower, ext) && !strings.HasPrefix(lower, "mods/") && !strings.HasPrefix(lower, "resourcepacks/") && !strings.HasPrefix(lower, "shaderpacks/") {
			return true
		}
	}
	base := filepath.Base(relPath)
	for _, f := range skipFiles {
		if strings.ToLower(base) == f {
			return true
		}
	}

	return false
}
