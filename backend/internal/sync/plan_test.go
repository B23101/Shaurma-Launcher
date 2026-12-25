package sync

import (
	"testing"
)

func TestBuildPlanArchiveNotReplannedWhenTracked(t *testing.T) {
	manifest := &PackManifest{
		ID:          "test-pack",
		UpdatedAt:   "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{},
	}

	manifest.WorkerFiles = append(manifest.WorkerFiles, WorkerFile{
		Kind:        KindOverrideFolder,
		LocalPath:   "config/",
		Path:        "configs/my-config.zip",
		SHA256:      "aabb",
		ArchiveSize: 100,
		UpdatedAt:   "2026-08-01T10:00:00Z",
	})

	state := &InstallState{
		PackID: "test-pack",
		Files:  map[string]FileRecord{},
	}

	state.Files["configs/my-config.zip"] = FileRecord{
		Path:      "configs/my-config.zip",
		SHA:       "aabb",
		UpdatedAt: "2026-08-01T10:00:00Z",
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return destRelPath == "config/" },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.WorkerTasks) != 0 {
		t.Fatalf("архів, що вже розпакований і трекнутий, не має плануватись знову; отримали %d задач: %+v", len(plan.WorkerTasks), plan.WorkerTasks)
	}
}

func TestBuildPlanArchiveReplannedWhenFolderMissing(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{
			{
				Kind:        KindOverrideFolder,
				LocalPath:   "config/",
				Path:        "configs/my-config.zip",
				SHA256:      "aabb",
				ArchiveSize: 100,
				UpdatedAt:   "2026-08-01T10:00:00Z",
			},
		},
	}

	state := &InstallState{
		PackID: "test-pack",
		Files: map[string]FileRecord{
			"configs/my-config.zip": {
				Path:      "configs/my-config.zip",
				SHA:       "aabb",
				UpdatedAt: "2026-08-01T10:00:00Z",
			},
		},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.WorkerTasks) != 1 {
		t.Fatalf("архів має плануватись знову, коли теки немає; отримали %d задач", len(plan.WorkerTasks))
	}
	task := plan.WorkerTasks[0]
	if !task.IsArchive {
		t.Fatalf("задача має бути архівом (IsArchive=true), отримали: %+v", task)
	}
	if task.DestRelPath != "config/" {
		t.Fatalf("DestRelPath = %q, очікувалось config/", task.DestRelPath)
	}
}

// TestBuildPlanOnMissingFoldersPlannedWhenMissing: відсутні теки потрапляють у план.
func TestBuildPlanOnMissingFoldersPlannedWhenMissing(t *testing.T) {
	manifest := &PackManifest{
		ID:          "test-pack",
		UpdatedAt:   "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{},
		OnMissingFolders: []OnMissingFolder{
			{LocalPath: "config/", Path: "packs/test-pack/override-folders-once/config.zip", SHA256: "aabb", FileSize: 512},
		},
	}

	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{},
		InstalledOnMissing: map[string]bool{},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.OnMissingTasks) != 1 {
		t.Fatalf("onMissingFolder без теки має плануватись; отримали %d задач", len(plan.OnMissingTasks))
	}
	task := plan.OnMissingTasks[0]
	if !task.IsArchive {
		t.Fatalf("onMissingFolder має бути архівом (IsArchive=true), отримали: %+v", task)
	}
	if task.DestRelPath != "config/" {
		t.Fatalf("DestRelPath = %q, очікувалось config/", task.DestRelPath)
	}
	if task.SHA256 != "aabb" {
		t.Fatalf("SHA256 = %q, очікувалось aabb", task.SHA256)
	}
	if plan.TotalBytes != 512 {
		t.Fatalf("TotalBytes = %d, очікувалось 512 (FileSize архіву)", plan.TotalBytes)
	}
}

func TestBuildPlanOnMissingFoldersSkippedWhenExists(t *testing.T) {
	manifest := &PackManifest{
		ID:          "test-pack",
		UpdatedAt:   "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{},
		OnMissingFolders: []OnMissingFolder{
			{LocalPath: "config/", Path: "packs/test-pack/override-folders-once/config.zip", SHA256: "aabb"},
		},
	}

	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{"packs/test-pack/override-folders-once/config.zip": {SHA: "aabb"}},
		InstalledOnMissing: map[string]bool{},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return destRelPath == "config/" },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.OnMissingTasks) != 0 {
		t.Fatalf("теку, що існує, не має довстановлюватись; отримали %d задач", len(plan.OnMissingTasks))
	}
}

func TestBuildPlanOnMissingFoldersRestoredWhenFolderLost(t *testing.T) {
	manifest := &PackManifest{
		ID:          "test-pack",
		UpdatedAt:   "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{},
		OnMissingFolders: []OnMissingFolder{
			{LocalPath: "config/", Path: "packs/test-pack/override-folders-once/config.zip", SHA256: "aabb"},
		},
	}

	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{},
		InstalledOnMissing: map[string]bool{"config/": true},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.OnMissingTasks) != 1 {
		t.Fatalf("зниклу теку треба довстановити; отримали %d задач", len(plan.OnMissingTasks))
	}
	if task := plan.OnMissingTasks[0]; task.DestRelPath != "config/" || !task.IsArchive {
		t.Fatalf("задача має бути архівом для config/, отримали: %+v", task)
	}
	if len(plan.SkippedOnMissingFolders) != 0 {
		t.Fatalf("теки немає на диску — пропусків бути не має; отримали %v", plan.SkippedOnMissingFolders)
	}
}

// TestBuildPlanStrictModsRemovesForeignJars: у суворому режимі зайві моди видаляються.
func TestBuildPlanStrictModsRemovesForeignJars(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		HashMods: []HashMod{
			{FileName: "from-modrinth.jar", SHA1: "aabb", UpdatedAt: "2026-08-01T10:00:00Z"},
		},
		WorkerFiles: []WorkerFile{
			{Kind: KindBundledMod, FileName: "from-worker.jar", Path: "packs/test-pack/mods/from-worker.jar", SHA256: "ccdd", UpdatedAt: "2026-08-01T10:00:00Z"},
		},
	}
	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{},
		InstalledOnMissing: map[string]bool{},
	}

	plan := buildPlanWithMods(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
		func() []string { return []string{"from-modrinth.jar", "from-worker.jar", "player-added.jar"} },
	)

	found := false
	for _, o := range plan.OrphansToRemove {
		if o == "mods/player-added.jar" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("чужий мод player-added.jar має бути в OrphansToRemove; отримали: %v", plan.OrphansToRemove)
	}
	for _, o := range plan.OrphansToRemove {
		if o == "mods/from-modrinth.jar" || o == "mods/from-worker.jar" {
			t.Fatalf("мод з маніфесту (%s) не має видалятись; orphans: %v", o, plan.OrphansToRemove)
		}
	}
}

// TestBuildPlanWhitelistProtectsForeignJars: моди з білого списку не видаляються.
func TestBuildPlanWhitelistProtectsForeignJars(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		HashMods: []HashMod{
			{FileName: "from-modrinth.jar", SHA1: "aabb", UpdatedAt: "2026-08-01T10:00:00Z"},
		},
	}
	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{},
		InstalledOnMissing: map[string]bool{},
	}

	plan := buildPlanWithModsAndWhitelist(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
		func() []string { return []string{"from-modrinth.jar", "player-added.jar", "another-foreign.jar"} },
		func(fileName string) bool { return fileName == "player-added.jar" },
	)

	whitelisted, foreign := false, false
	for _, o := range plan.OrphansToRemove {
		if o == "mods/player-added.jar" {
			whitelisted = true
		}
		if o == "mods/another-foreign.jar" {
			foreign = true
		}
	}
	if whitelisted {
		t.Fatalf("player-added.jar у білому списку — НЕ має бути в OrphansToRemove; отримали: %v", plan.OrphansToRemove)
	}
	if !foreign {
		t.Fatalf("another-foreign.jar НЕ у білому списку — має бути в OrphansToRemove; отримали: %v", plan.OrphansToRemove)
	}
}

// TestBuildPlanHashModDestPath: мод за хешем отримує правильний шлях.
func TestBuildPlanHashModDestPath(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		HashMods: []HashMod{
			{FileName: "SomeShader.zip", DestPath: "shaderpacks/SomeShader.zip", SHA1: "aabb", UpdatedAt: "2026-08-01T10:00:00Z"},
			{FileName: "regular-mod.jar", SHA1: "ccdd", UpdatedAt: "2026-08-01T10:00:00Z"},
		},
	}
	state := &InstallState{
		PackID:             "test-pack",
		Files:              map[string]FileRecord{},
		InstalledOnMissing: map[string]bool{},
	}

	plan := buildPlanWithMods(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
		func() []string { return []string{"regular-mod.jar"} },
	)

	var shaderTask, modTask *Task
	for i := range plan.HashModTasks {
		switch plan.HashModTasks[i].ManifestKey {
		case "SomeShader.zip":
			shaderTask = &plan.HashModTasks[i]
		case "regular-mod.jar":
			modTask = &plan.HashModTasks[i]
		}
	}
	if shaderTask == nil {
		t.Fatal("задача для SomeShader.zip не знайдена")
	}
	if shaderTask.DestRelPath != "shaderpacks/SomeShader.zip" {
		t.Fatalf("шейдер має якатись у shaderpacks/, отримали DestRelPath=%q", shaderTask.DestRelPath)
	}
	if modTask == nil {
		t.Fatal("задача для regular-mod.jar не знайдена")
	}
	if modTask.DestRelPath != "mods/regular-mod.jar" {
		t.Fatalf("звичайний мод (без DestPath) має якатись у mods/, отримали DestRelPath=%q", modTask.DestRelPath)
	}

	for _, o := range plan.OrphansToRemove {
		if o == "mods/regular-mod.jar" {
			t.Fatalf("regular-mod.jar є в маніфесті — не має бути orphan; orphans: %v", plan.OrphansToRemove)
		}
	}
}

// TestBuildPlanOrphansUseLocalPath: зайві файли шукаються за локальним шляхом.
func TestBuildPlanOrphansUseLocalPath(t *testing.T) {
	manifest := &PackManifest{ID: "test-pack", UpdatedAt: "2026-08-01T10:00:00Z"}
	state := &InstallState{
		PackID:             "test-pack",
		InstalledOnMissing: map[string]bool{},
		Files: map[string]FileRecord{
			"packs/test-pack/mods/gone.jar": {
				Path: "packs/test-pack/mods/gone.jar", LocalPath: "mods/gone.jar", SHA: "x",
			},
			"packs/test-pack/mods/old.jar": {
				Path: "packs/test-pack/mods/old.jar", SHA: "y",
			},
		},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return false },
		func(destRelPath, expectedHash string) bool { return false },
	)

	hasLocal := false
	hasFallback := false
	for _, o := range plan.OrphansToRemove {
		if o == "mods/gone.jar" {
			hasLocal = true
		}
		if o == "mods/old.jar" {
			hasFallback = true
		}
	}
	if !hasLocal {
		t.Fatalf("LocalPath-orphan не потрапив у OrphansToRemove: %v", plan.OrphansToRemove)
	}
	if !hasFallback {
		t.Fatalf("fallback-orphan (R2-ключ → mods/) не потрапив: %v", plan.OrphansToRemove)
	}
}

func TestBuildPlanArchiveReplannedWhenUpdated(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		WorkerFiles: []WorkerFile{
			{
				Kind:        KindOverrideFolder,
				LocalPath:   "config/",
				Path:        "configs/my-config.zip",
				SHA256:      "newhash",
				ArchiveSize: 100,
				UpdatedAt:   "2026-08-02T10:00:00Z",
			},
		},
	}

	state := &InstallState{
		PackID: "test-pack",
		Files: map[string]FileRecord{
			"configs/my-config.zip": {
				Path:      "configs/my-config.zip",
				SHA:       "aabb",
				UpdatedAt: "2026-08-01T10:00:00Z",
			},
		},
	}

	plan := BuildPlan(manifest, state,
		func(destRelPath string) bool { return true },
		func(destRelPath, expectedHash string) bool { return false },
	)

	if len(plan.WorkerTasks) != 1 {
		t.Fatalf("оновлений архів має перекачатись; отримали %d задач", len(plan.WorkerTasks))
	}
}

// TestBuildPlanDoesNotRemoveServersDatAsOrphan: оновлення збірки не видаляє servers.dat.
func TestBuildPlanDoesNotRemoveServersDatAsOrphan(t *testing.T) {
	manifest := &PackManifest{
		ID:        "test-pack",
		UpdatedAt: "2026-08-01T10:00:00Z",
		OnMissingFiles: []OnMissingFile{
			{LocalPath: "servers.dat", Path: "packs/test-pack/overrides/servers.dat", SHA256: "aa"},
		},
	}
	state := &InstallState{
		PackID: "test-pack",
		Files: map[string]FileRecord{
			"packs/test-pack/overrides/servers.dat": {Path: "packs/test-pack/overrides/servers.dat", LocalPath: "servers.dat"},
			"packs/test-pack/old/servers.dat":       {Path: "packs/test-pack/old/servers.dat", LocalPath: "servers.dat"},
			"packs/test-pack/old/options.txt":       {Path: "packs/test-pack/old/options.txt", LocalPath: "options.txt"},
			"packs/test-pack/old/config.zip":        {Path: "packs/test-pack/old/config.zip", LocalPath: "config/foo.toml"},
			"packs/test-pack/old/gone.txt":          {Path: "packs/test-pack/old/gone.txt", LocalPath: "kubejs/gone.txt"},
		},
		InstalledOnMissing: map[string]bool{},
	}
	plan := BuildPlan(manifest, state,
		func(string) bool { return true },
		func(string, string) bool { return true },
	)
	for _, o := range plan.OrphansToRemove {
		switch o {
		case "servers.dat", "options.txt":
			t.Fatalf("файл гравця %q не має видалятись як осиротілий: %v", o, plan.OrphansToRemove)
		}
	}
	found := false
	for _, o := range plan.OrphansToRemove {
		if o == "kubejs/gone.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("звичайний осиротілий файл має лишитись у OrphansToRemove: %v", plan.OrphansToRemove)
	}
}

func TestBuildPlanOverrideFileKeepsPlayerEditWhenAuthorUnchanged(t *testing.T) {
	wf := WorkerFile{
		Kind: KindOverrideFile, LocalPath: "config/mod.toml", Path: "packs/p/overrides/config/mod.toml",
		SHA256: "aaaa", UpdatedAt: "2026-11-20T10:00:00Z",
	}
	state := &InstallState{Files: map[string]FileRecord{
		wf.Path: {Path: wf.Path, LocalPath: "config/mod.toml", SHA: "aaaa", UpdatedAt: "2026-11-01T10:00:00Z"},
	}}
	exists := func(string) bool { return true }
	edited := func(string, string) bool { return false }

	plan := BuildPlan(&PackManifest{WorkerFiles: []WorkerFile{wf}}, state, exists, edited)
	if len(plan.WorkerTasks) != 0 {
		t.Fatalf("незмінений автором конфіг не мав перекачуватись: %+v", plan.WorkerTasks)
	}

	wf.SHA256 = "bbbb"
	plan = BuildPlan(&PackManifest{WorkerFiles: []WorkerFile{wf}}, state, exists, edited)
	if len(plan.WorkerTasks) != 1 {
		t.Fatalf("змінений автором конфіг мав оновитись, задач: %d", len(plan.WorkerTasks))
	}
}
