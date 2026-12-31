package sync

import (
	"path/filepath"
	"strings"
	"time"
)

func parseTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

// Task — одне завдання завантаження в межах однієї з двох черг.
type Task struct {
	Queue       QueueKind
	Kind        WorkerFileKind
	URL         string
	DestRelPath string
	IsArchive   bool
	SHA1        string
	SHA256      string
	SHA512      string
	SizeBytes   int64
	UpdatedAt   string
	ManifestKey string
	OnlyMissing bool // з архіву теки — лише файли, яких у гравця немає
}

type QueueKind string

const (
	QueueHashMods QueueKind = "hash-mods"
	QueueWorker   QueueKind = "worker"
)

// SyncPlan — результат обчислення дельти.
type SyncPlan struct {
	HashModTasks            []Task
	WorkerTasks             []Task
	OnMissingTasks          []Task
	OrphansToRemove         []string
	TotalBytes              int64
	SkippedOnMissingFolders []string
}

// BuildPlan порівнює маніфест збірки з файлами на диску й вирішує, що завантажити, а що прибрати.
func BuildPlan(manifest *PackManifest, state *InstallState, localExists func(destRelPath string) bool,
	localHashMatches func(destRelPath, expectedHash string) bool) *SyncPlan {
	return buildPlanWithMods(manifest, state, localExists, localHashMatches, nil)
}

// buildPlanWithMods — BuildPlan + сканування папки mods/ для строгого видалення чужих модів.
func buildPlanWithMods(manifest *PackManifest, state *InstallState, localExists func(destRelPath string) bool,
	localHashMatches func(destRelPath, expectedHash string) bool, localMods func() []string) *SyncPlan {
	return buildPlanWithModsAndWhitelist(manifest, state, localExists, localHashMatches, localMods, nil)
}

// buildPlanWithModsAndWhitelist — те саме, що buildPlanWithMods, плюс isWhitelisted.
func buildPlanWithModsAndWhitelist(manifest *PackManifest, state *InstallState, localExists func(destRelPath string) bool,
	localHashMatches func(destRelPath, expectedHash string) bool, localMods func() []string,
	isWhitelisted func(fileName string) bool) *SyncPlan {
	plan := &SyncPlan{}
	seenKeys := map[string]bool{}

	for _, hm := range manifest.HashMods {
		seenKeys[hm.FileName] = true
		destRel := "mods/" + hm.FileName
		if hm.DestPath != "" {
			destRel = hm.DestPath
		}
		rec, hasRec := state.Files[hm.FileName]

		needsCheck := hm.needed(rec, hasRec, localExists(destRel))
		if !needsCheck {
			continue
		}

		expectedHash := hm.SHA1
		if localExists(destRel) && expectedHash != "" && localHashMatches(destRel, expectedHash) {
			continue
		}

		plan.HashModTasks = append(plan.HashModTasks, Task{
			Queue:       QueueHashMods,
			URL:         hm.DownloadURL,
			DestRelPath: destRel,
			SHA1:        hm.SHA1,
			SHA512:      hm.SHA512,
			SizeBytes:   hm.FileSize,
			UpdatedAt:   hm.UpdatedAt,
			ManifestKey: hm.FileName,
		})
		plan.TotalBytes += hm.FileSize
	}

	for _, wf := range manifest.WorkerFiles {
		seenKeys[wf.Path] = true
		destRel := wf.DestPath()
		rec, hasRec := state.Files[wf.Path]

		existsCheck := localExists(destRel)
		needsCheck := !hasRec || isNewer(wf.UpdatedAt, rec.UpdatedAt) || !existsCheck
		if !needsCheck {
			continue
		}

		if wf.Kind == KindOverrideFile && hasRec && existsCheck && wf.SHA256 != "" &&
			strings.EqualFold(rec.SHA, wf.SHA256) {
			continue
		}

		if wf.Kind != KindOverrideFolder && wf.SHA256 != "" && localExists(destRel) &&
			localHashMatches(destRel, wf.SHA256) {
			continue
		}

		size := wf.FileSize
		if wf.Kind == KindOverrideFolder {
			size = wf.ArchiveSize
		}

		plan.WorkerTasks = append(plan.WorkerTasks, Task{
			Queue:       QueueWorker,
			Kind:        wf.Kind,
			URL:         wf.Path,
			DestRelPath: destRel,
			IsArchive:   wf.Kind == KindOverrideFolder,
			SHA256:      wf.SHA256,
			SizeBytes:   size,
			UpdatedAt:   wf.UpdatedAt,
			ManifestKey: wf.Path,
		})
		plan.TotalBytes += size
	}

	for _, omf := range manifest.OnMissingFiles {
		if localExists(omf.LocalPath) || omf.First && state.InstalledOnMissing[omf.LocalPath] {
			continue
		}
		plan.OnMissingTasks = append(plan.OnMissingTasks, Task{
			Queue:       QueueWorker,
			Kind:        KindOverrideFile,
			URL:         omf.Path,
			DestRelPath: omf.LocalPath,
			SHA256:      omf.SHA256,
			ManifestKey: omf.Path,
		})
	}

	for _, omf := range manifest.OnMissingFolders {
		exists := localExists(omf.LocalPath)
		rec := state.Files[omf.Path]
		done := omf.First && (exists || state.InstalledOnMissing[omf.LocalPath])
		if done || exists && strings.EqualFold(rec.SHA, omf.SHA256) { // та сама версія теки вже розкладена
			plan.SkippedOnMissingFolders = append(plan.SkippedOnMissingFolders, omf.LocalPath)
			continue
		}
		plan.OnMissingTasks = append(plan.OnMissingTasks, Task{
			Queue:       QueueWorker,
			Kind:        KindOverrideFolder,
			URL:         omf.Path,
			DestRelPath: omf.LocalPath,
			IsArchive:   true,
			SHA256:      omf.SHA256,
			SizeBytes:   omf.FileSize,
			ManifestKey: omf.Path,
			OnlyMissing: true,
		})
		plan.TotalBytes += omf.FileSize
	}

	protected := map[string]bool{}
	for _, omf := range manifest.OnMissingFiles {
		seenKeys[omf.Path] = true
		protected[normProtectedPath(omf.LocalPath)] = true
	}
	for _, omf := range manifest.OnMissingFolders {
		seenKeys[omf.Path] = true
		protected[normProtectedPath(omf.LocalPath)] = true
	}

	for key, rec := range state.Files {
		if seenKeys[key] {
			continue
		}
		local := rec.LocalPath
		if local == "" {
			if strings.HasPrefix(rec.Path, "mods/") {
				local = rec.Path
			} else if strings.HasSuffix(rec.Path, ".jar") {
				local = "mods/" + filepath.Base(rec.Path)
			} else {
				local = rec.Path
			}
		}
		if isProtectedUserPath(local, protected) {
			continue
		}
		plan.OrphansToRemove = append(plan.OrphansToRemove, local)
	}

	if localMods != nil {
		modNames := map[string]bool{}
		for _, hm := range manifest.HashMods {
			if hm.DestPath != "" {
				continue
			}
			modNames[strings.ToLower(hm.FileName)] = true
		}
		for _, wf := range manifest.WorkerFiles {
			if wf.Kind == KindBundledMod && wf.FileName != "" {
				modNames[strings.ToLower(wf.FileName)] = true
			}
		}
		for _, name := range localMods() {
			if modNames[strings.ToLower(name)] {
				continue
			}
			if isWhitelisted != nil && isWhitelisted(name) {
				continue
			}
			plan.OrphansToRemove = append(plan.OrphansToRemove, "mods/"+name)
		}
	}

	return plan
}

// isNewer — порівняння двох ISO-8601 рядків часу як рядків працює коректно для RFC3339.
func isNewer(remote, local string) bool {
	if remote == "" {
		return false
	}
	if local == "" {
		return true
	}
	rt, err1 := parseTime(remote)
	lt, err2 := parseTime(local)
	if err1 != nil || err2 != nil {
		return remote > local
	}
	return rt.After(lt)
}

// userDataFiles — файли, які створює/редагує сама гра чи гравець.
var userDataFiles = map[string]bool{
	"servers.dat":        true,
	"servers.dat_old":    true,
	"options.txt":        true,
	"optionsof.txt":      true,
	"optionsshaders.txt": true,
}

func normProtectedPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return strings.ToLower(strings.TrimRight(p, "/"))
}

// isProtectedUserPath — true, якщо локальний шлях не можна видаляти як осиротілий.
func isProtectedUserPath(local string, protected map[string]bool) bool {
	n := normProtectedPath(local)
	if n == "" {
		return false
	}
	if userDataFiles[n] || protected[n] {
		return true
	}
	for pr := range protected {
		if pr != "" && strings.HasPrefix(n, pr+"/") {
			return true
		}
	}
	return false
}
