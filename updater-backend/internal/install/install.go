// Package install переносить завантажені компоненти з тимчасової теки в installDir.
package install

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shrm-updater-backend/internal/download"
	"shrm-updater-backend/internal/manifest"
)

const (
	replaceRetryInterval = 300 * time.Millisecond
	replaceMaxWait       = 15 * time.Second
)

// BackupSuffix — куди відкладається попередня версія файлу перед тим, як на її місце стає нова.
const BackupSuffix = ".previous"

const backupSuffix = BackupSuffix

// PendingSuffix — суфікс тимчасового файлу для нової версії компонента.
const PendingSuffix = ".new"

const pendingSuffix = PendingSuffix

// Apply переносить кожен DownloadedComponent з temp у installDir, записує новий launcher-version.json.
func Apply(ctx context.Context, installDir string, downloaded []download.DownloadedComponent, remote *manifest.Manifest, lang string, onStatus func(string)) error {
	fs, err := openInstallFS(installDir)
	if err != nil {
		return err
	}
	defer fs.Close()

	if remote == nil {
		return fmt.Errorf("missing update manifest")
	}
	if err := remote.Validate(); err != nil {
		return err
	}
	for _, dc := range downloaded {
		found := false
		for _, c := range remote.Components {
			if c == dc.Component {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("component is not in update manifest: %s", dc.Path)
		}
		if err := download.VerifyFile(dc.Component, dc.TempPath); err != nil {
			return err
		}
	}
	applied := make([]manifest.Component, 0, len(downloaded))

	for _, dc := range downloaded {
		if err := download.VerifyFile(dc.Component, dc.TempPath); err != nil {
			if lang == "en" {
				return fmt.Errorf("integrity check failed for %s: %w", dc.Path, err)
			}
			return fmt.Errorf("перевірка цілісності %s: %w", dc.Path, err)
		}

		if manifest.IsLockedComponent(dc.Path) {
			pendingPath := filepath.Join(installDir, filepath.Base(dc.Path)+pendingSuffix)
			if remote.Proof != nil {
				proof, err := json.Marshal(remote.Proof)
				if err != nil {
					return err
				}
				if err := fs.WriteFile(pendingPath+".proof.tmp", proof, 0600); err != nil {
					return err
				}
				if err := fs.Rename(pendingPath+".proof.tmp", pendingPath+".proof"); err != nil {
					return err
				}
			}
			if onStatus != nil {
				if lang == "en" {
					onStatus("Preparing component update...")
				} else {
					onStatus("Підготовка оновлення компонента...")
				}
			}
			fs.Remove(pendingPath)
			err := fs.Rename(dc.TempPath, pendingPath)
			if err != nil {
				err = copyFileRoot(fs, dc.TempPath, pendingPath)
			}
			if err != nil {
				if lang == "en" {
					return fmt.Errorf("failed to stage component update: %w", err)
				}
				return fmt.Errorf("не вдалось підготувати оновлення компонента: %w", err)
			}
			applied = append(applied, dc.Component)
			continue
		}

		if dc.Kind == "archive" {
			if onStatus != nil {
				if lang == "en" {
					onStatus(fmt.Sprintf("Installing %s...", dc.Path))
				} else {
					onStatus(fmt.Sprintf("Встановлення %s...", dc.Path))
				}
			}
			if err := extractArchiveRoot(fs, dc.TempPath, filepath.Join(installDir, filepath.FromSlash(dc.ExtractTo))); err != nil {
				if lang == "en" {
					return fmt.Errorf("failed to extract %s: %w", dc.Path, err)
				}
				return fmt.Errorf("не вдалось розпакувати %s: %w", dc.Path, err)
			}
			zipPath := filepath.Join(installDir, filepath.FromSlash(dc.Path))
			_ = fs.Remove(zipPath)
			_ = fs.Remove(zipPath + backupSuffix)
			_ = os.Remove(dc.TempPath)
			applied = append(applied, dc.Component)
			continue
		}

		destPath := filepath.Join(installDir, filepath.FromSlash(dc.Path))
		if onStatus != nil {
			if lang == "en" {
				onStatus(fmt.Sprintf("Installing %s...", dc.Path))
			} else {
				onStatus(fmt.Sprintf("Встановлення %s...", dc.Path))
			}
		}

		if err := replaceFileRoot(fs, ctx, dc.TempPath, destPath); err != nil {
			if lang == "en" {
				return fmt.Errorf("failed to install %s: %w", dc.Path, err)
			}
			return fmt.Errorf("не вдалось встановити %s: %w", dc.Path, err)
		}
		applied = append(applied, dc.Component)
	}

	newLocal := &manifest.Manifest{
		Version:      remote.Version,
		ReleaseNotes: remote.ReleaseNotes,
		Components:   remote.Components,
	}
	localData, err := json.MarshalIndent(newLocal, "", "  ")
	if err != nil {
		return err
	}
	localPath := filepath.Join(installDir, "launcher-version.json")
	if err := fs.WriteFile(localPath+".tmp", localData, 0644); err != nil {
		return err
	}
	if err := fs.Rename(localPath+".tmp", localPath); err != nil {
		if lang == "en" {
			return fmt.Errorf("writing launcher-version.json: %w", err)
		}
		return fmt.Errorf("запис launcher-version.json: %w", err)
	}

	_ = applied
	return nil
}

// replaceFile замінює destPath на srcPath атомарно (наскільки дозволяє файлова система).
func replaceFile(ctx context.Context, srcPath, destPath string) error {
	fs, err := openInstallFS(filepath.Dir(destPath))
	if err != nil {
		return err
	}
	defer fs.Close()
	return replaceFileRoot(fs, ctx, srcPath, destPath)
}

func replaceFileRoot(fs *installFS, ctx context.Context, srcPath, destPath string) error {
	if err := fs.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	if _, err := fs.Stat(destPath); os.IsNotExist(err) {
		if err := fs.Rename(srcPath, destPath); err == nil {
			return nil
		}
		return copyFileRoot(fs, srcPath, destPath)
	}

	backupPath := destPath + backupSuffix

	deadline := time.Now().Add(replaceMaxWait)
	var lastErr error
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		fs.Remove(backupPath)

		if err := fs.Rename(destPath, backupPath); err != nil {
			lastErr = err
			time.Sleep(replaceRetryInterval)
			continue
		}

		if err := fs.Rename(srcPath, destPath); err != nil {
			lastErr = err
			if cerr := copyFileRoot(fs, srcPath, destPath); cerr == nil {
				return nil
			}
			_ = fs.Rename(backupPath, destPath)
			time.Sleep(replaceRetryInterval)
			continue
		}

		return nil
	}

	return fmt.Errorf("file still locked after %s wait: %w", replaceMaxWait, lastErr)
}

// copyFile копіює srcPath у destPath.
func copyFile(srcPath, destPath string) error {
	fs, err := openInstallFS(filepath.Dir(destPath))
	if err != nil {
		return err
	}
	defer fs.Close()
	return copyFileRoot(fs, srcPath, destPath)
}

func copyFileRoot(fs *installFS, srcPath, destPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	tmpPath := destPath + ".tmp"
	if err := fs.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := fs.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		fs.Remove(tmpPath)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		fs.Remove(tmpPath)
		return err
	}
	if err := out.Close(); err != nil {
		fs.Remove(tmpPath)
		return err
	}
	_ = fs.Remove(destPath)
	if err := fs.Rename(tmpPath, destPath); err != nil {
		fs.Remove(tmpPath)
		return err
	}
	return nil
}

// Ліміти розпаковки (захист від zip-бомби): frontend.zip — це кілька десятків МБ статики, тож з великим запасом.
const (
	maxArchiveFiles      = 20000
	maxArchiveFileBytes  = 256 << 20
	maxArchiveTotalBytes = 1024 << 20
)

// extractArchive розпаковує zip у destDir (перестворюючи теку).
func extractArchive(zipPath, destDir string) error {
	fs, err := openInstallFS(filepath.Dir(destDir))
	if err != nil {
		return err
	}
	defer fs.Close()
	return extractArchiveRoot(fs, zipPath, destDir)
}

func extractArchiveRoot(fs *installFS, zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	if len(r.File) > maxArchiveFiles {
		return fmt.Errorf("archive has too many files (%d)", len(r.File))
	}

	tmp := destDir + ".new"
	if err := fs.RemoveAll(tmp); err != nil {
		return err
	}
	if err := fs.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	cleanup := func(e error) error { _ = fs.RemoveAll(tmp); return e }

	var total int64
	for _, f := range r.File {
		rel := filepath.Clean(filepath.FromSlash(f.Name))
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
			filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.Contains(f.Name, ":") {
			return cleanup(fmt.Errorf("unsafe path in archive: %s", f.Name))
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !f.FileInfo().IsDir()) {
			return cleanup(fmt.Errorf("unsupported entry type in archive: %s", f.Name))
		}
		target := filepath.Join(tmp, rel)

		if f.FileInfo().IsDir() {
			if err := fs.MkdirAll(target, 0o755); err != nil {
				return cleanup(err)
			}
			continue
		}
		if f.UncompressedSize64 > maxArchiveFileBytes {
			return cleanup(fmt.Errorf("archive entry too large: %s", f.Name))
		}
		if err := fs.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return cleanup(err)
		}
		in, err := f.Open()
		if err != nil {
			return cleanup(err)
		}
		out, err := fs.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			in.Close()
			return cleanup(err)
		}
		n, cerr := io.Copy(out, io.LimitReader(in, maxArchiveFileBytes+1))
		if serr := out.Sync(); cerr == nil {
			cerr = serr
		}
		if xerr := out.Close(); cerr == nil {
			cerr = xerr
		}
		in.Close()
		if cerr != nil {
			return cleanup(cerr)
		}
		total += n
		if n > maxArchiveFileBytes || total > maxArchiveTotalBytes {
			return cleanup(fmt.Errorf("archive exceeds size limit"))
		}
	}

	old := destDir + ".old"
	_ = fs.RemoveAll(old)
	hadOld := false
	if _, err := fs.Stat(destDir); err == nil {
		hadOld = true
		var rerr error
		for i := 0; i < 20; i++ {
			if rerr = fs.Rename(destDir, old); rerr == nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if rerr != nil {
			return cleanup(rerr)
		}
	}
	if err := fs.Rename(tmp, destDir); err != nil {
		if hadOld {
			_ = fs.Rename(old, destDir)
		}
		return cleanup(err)
	}
	if hadOld {
		_ = fs.RemoveAll(old)
	}
	return nil
}

// Rollback повертає попередню версію компонента з .previous.
func Rollback(installDir, componentPath string) error {
	fs, err := openInstallFS(installDir)
	if err != nil {
		return err
	}
	defer fs.Close()
	if !manifest.SafeRelPath(componentPath) {
		return ErrUnsafePath
	}
	destPath := filepath.Join(installDir, filepath.FromSlash(componentPath))
	backupPath := destPath + backupSuffix
	if _, err := fs.Stat(backupPath); err != nil {
		return fmt.Errorf("no saved previous version: %w", err)
	}
	tmp := destPath + ".rollback-tmp"
	if err := fs.Rename(destPath, tmp); err != nil {
		return err
	}
	if err := fs.Rename(backupPath, destPath); err != nil {
		_ = fs.Rename(tmp, destPath)
		return err
	}
	fs.Remove(tmp)
	return nil
}
