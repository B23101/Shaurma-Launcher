package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldedit"
	"shaurma-launcher-backend/internal/worldparts"
)

// Резервні копії світів: одні методи для збірок (kind="pack") і серверів (kind="server").

const (
	worldKindPack   = "pack"
	worldKindServer = "server"
)

// WorldBackupWorld — один світ у вкладці «Світи».
type WorldBackupWorld struct {
	Name   string  `json:"name"`
	SizeMB float64 `json:"sizeMB"`
	// Measuring — розмір ще рахується: він прийде подією "world:measured".
	Measuring bool               `json:"measuring,omitempty"`
	Modified  time.Time          `json:"modified"`
	Active    bool               `json:"active"`
	Icon      string             `json:"icon,omitempty"`
	Config    worldbackup.Config `json:"config"`
	Dir       string             `json:"dir"`
	Count     int                `json:"count"`
	Last      *time.Time         `json:"last,omitempty"`
	Movable   int                `json:"movable"` // копії, що лежать не в чинній теці
	SameDisk  bool               `json:"sameDisk"`
	Offline   bool               `json:"offline"` // чинна тека недоступна
	Pending   bool               `json:"pending"` // копія чекає виходу з гри
	CloudAt   *time.Time         `json:"cloudAt,omitempty"`
	// CloudAccount — акаунт, на який ідуть копії цього світу ("" — основний).
	CloudAccount string `json:"cloudAccount,omitempty"`
	// Info — назва, версія й режим зі світу; nil — level.dat не читається.
	Info *worldedit.Info `json:"info,omitempty"`
	// Parts — сусідні теки того ж світу (Незер і Край на Paper).
	Parts []string `json:"parts,omitempty"`
}

// WorldBackupsView — усе для вкладки «Світи».
type WorldBackupsView struct {
	Worlds     []WorldBackupWorld `json:"worlds"`
	Running    bool               `json:"running"`
	DefaultDir string             `json:"defaultDir"`
}

// WorldRestoreResult — що зроблено під час відновлення.
type WorldRestoreResult struct {
	UndoID  string `json:"undoId,omitempty"`
	NewName string `json:"newName,omitempty"`
}

// BackupFolderChoice — вибрана тека копій.
type BackupFolderChoice struct {
	Path      string `json:"path"`
	FreeBytes int64  `json:"freeBytes"`
}

var (
	worldPendingMu sync.Mutex
	worldPending   = map[string]bool{} // packID + "\x00" + світ
	worldSettingMu sync.Mutex
)

func (a *App) worldSettingsPath() string { return filepath.Join(a.cfg.Dir(), "world-backups.json") }

// worldBackupBase — типова тека копій: вибрана гравцем або <тека лаунчера>/world-backups.
func (a *App) worldBackupBase() string {
	worldSettingMu.Lock()
	defer worldSettingMu.Unlock()
	var s struct {
		Dir string `json:"dir"`
	}
	if data, err := os.ReadFile(a.worldSettingsPath()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	if strings.TrimSpace(s.Dir) != "" {
		return s.Dir
	}
	return filepath.Join(a.cfg.Dir(), "world-backups")
}

// GetBackupDefaultDir — типова тека копій світів.
func (a *App) GetBackupDefaultDir() string { return a.worldBackupBase() }

// SetBackupDefaultDir змінює типову теку; "" повертає теку лаунчера. Наявні копії лишаються на місці.
func (a *App) SetBackupDefaultDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir != "" {
		if err := worldbackup.Probe(dir); err != nil {
			return err
		}
	}
	worldSettingMu.Lock()
	defer worldSettingMu.Unlock()
	return atomicfile.WriteJSONAtomic(a.worldSettingsPath(), map[string]string{"dir": dir})
}

func worldDeviceName() string {
	name, _ := os.Hostname()
	return name
}

// packWorldTarget — світи збірки (saves).
func (a *App) packWorldTarget(packID string) (worldbackup.Target, error) {
	if _, err := a.resolveLaunchBuild(packID); err != nil {
		return worldbackup.Target{}, err
	}
	game := a.gameDir(packID)
	return worldbackup.Target{
		Root:     filepath.Join(game, "saves"),
		Settings: game,
		Owner:    packID,
		Base:     a.worldBackupBase(),
		Device:   worldDeviceName(),
	}, nil
}

func (a *App) worldTargetFor(kind, id string) (worldbackup.Target, error) {
	switch kind {
	case worldKindPack:
		return a.packWorldTarget(id)
	case worldKindServer:
		return a.srvAPI.WorldTarget(id)
	}
	return worldbackup.Target{}, fmt.Errorf("невідомий тип: %s", kind)
}

// OpenWorldsFolder відкриває теку зі світами збірки або сервера.
func (a *App) OpenWorldsFolder(kind, id string) error {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.Root, 0o755); err != nil {
		return err
	}
	return openDirInExplorer(t.Root)
}

func (a *App) worldsRunning(kind, id string) bool {
	if kind == worldKindServer {
		return a.srvAPI.Manager().IsRunning(id)
	}
	return a.sessionsM != nil && a.sessionsM.RunningOnBuild(id) != nil
}

// packWorlds — світи збірки без розмірів, нещодавні першими.
func packWorlds(savesDir string) []servers.WorldInfo {
	entries, err := os.ReadDir(savesDir)
	if err != nil {
		return nil
	}
	var out []servers.WorldInfo
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || worldparts.Owner(savesDir, e.Name()) != "" {
			continue
		}
		w := servers.WorldInfo{Name: e.Name(), Path: filepath.Join(savesDir, e.Name()), Parts: worldparts.Companions(savesDir, e.Name())}
		// level.dat гра переписує з кожним збереженням світу.
		if info, err := os.Stat(filepath.Join(w.Path, "level.dat")); err == nil {
			w.Modified = info.ModTime()
		} else if info, err := e.Info(); err == nil {
			w.Modified = info.ModTime()
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

const measureWait = 150 * time.Millisecond

// measureWorlds рахує розміри світів і повертає ті, що встигли за measureWait. Решта приходить подією: список не
// повинен чекати, поки диск обійде тисячі файлів.
func (a *App) measureWorlds(kind, id string, worlds []servers.WorldInfo) map[string]float64 {
	var mu sync.Mutex
	ready, late := map[string]float64{}, false
	var wg sync.WaitGroup
	for _, w := range worlds {
		wg.Go(func() {
			defer crashguard.Recover("measureWorlds")
			w.Measure()
			mu.Lock()
			ready[w.Name] = w.SizeMB
			tell := late
			mu.Unlock()
			if tell {
				a.emit("world:measured", map[string]any{"kind": kind, "id": id, "world": w.Name, "sizeMB": w.SizeMB})
			}
		})
	}
	all := make(chan struct{})
	go func() { wg.Wait(); close(all) }()
	select {
	case <-all:
	case <-time.After(measureWait):
	}
	mu.Lock()
	defer mu.Unlock()
	late = true
	return maps.Clone(ready)
}

// GetWorldBackups — світи з налаштуваннями копій.
func (a *App) GetWorldBackups(kind, id string) (WorldBackupsView, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return WorldBackupsView{}, err
	}
	var worlds []servers.WorldInfo
	if kind == worldKindServer {
		worlds = servers.FindWorlds(t.Root)
	} else {
		worlds = packWorlds(t.Root)
	}
	view := WorldBackupsView{Worlds: []WorldBackupWorld{}, Running: a.worldsRunning(kind, id), DefaultDir: t.Base}
	sent := loadCloudWorlds(t.Settings)
	sizes := a.measureWorlds(kind, id, worlds)
	view.Worlds = make([]WorldBackupWorld, len(worlds))
	fill := func(i int, w servers.WorldInfo) {
		c := t.Config(w.Name)
		dir := t.Dir(w.Name, c)
		size, measured := sizes[w.Name]
		item := WorldBackupWorld{Name: w.Name, SizeMB: size, Measuring: !measured, Modified: w.Modified, Active: w.Active, Parts: w.Parts, Config: c, Dir: dir,
			SameDisk: strings.EqualFold(filepath.VolumeName(dir), filepath.VolumeName(t.Root)) && filepath.VolumeName(dir) != ""}
		if c.Dir != "" {
			item.Offline = worldbackup.Probe(c.Dir) != nil
		}
		for _, b := range t.List(w.Name) {
			item.Count++
			if item.Last == nil {
				created := b.Created
				item.Last = &created
			}
			if filepath.Clean(filepath.Dir(b.Path)) != filepath.Clean(dir) {
				item.Movable++
			}
		}
		if icon, err := os.ReadFile(filepath.Join(t.Root, w.Name, "icon.png")); err == nil && len(icon) < 256<<10 {
			item.Icon = pngDataURL(icon)
		}
		if info, err := (worldedit.World{Dir: filepath.Join(t.Root, w.Name)}).ReadInfo(); err == nil {
			item.Info = &info
		}
		item.CloudAccount = sent[w.Name].Account
		if at := sent[w.Name].SentAt; !at.IsZero() {
			item.CloudAt = &at
		}
		worldPendingMu.Lock()
		item.Pending = worldPending[id+"\x00"+w.Name]
		worldPendingMu.Unlock()
		view.Worlds[i] = item
	}
	var wg sync.WaitGroup
	for i, w := range worlds {
		wg.Go(func() { fill(i, w) })
	}
	wg.Wait()
	return view, nil
}

// SetWorldBackupConfig зберігає налаштування копій світу.
func (a *App) SetWorldBackupConfig(kind, id, world string, c worldbackup.Config) error {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	c = c.Clean()
	if c.Dir != "" {
		if err := worldbackup.Probe(c.Dir); err != nil {
			return err
		}
	}
	return t.Save(world, c)
}

// BackupWorldNow робить копію зараз. Світ збірки під час гри копіювати небезпечно: копія чекає виходу
// (повертає true).
func (a *App) BackupWorldNow(kind, id, world string) (bool, error) {
	if err := worldbackup.CheckName(world); err != nil {
		return false, err
	}
	if kind == worldKindServer {
		_, err := a.srvAPI.CreateWorldBackup(id, world)
		return false, err
	}
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return false, err
	}
	if a.worldsRunning(kind, id) {
		worldPendingMu.Lock()
		worldPending[id+"\x00"+world] = true
		worldPendingMu.Unlock()
		return true, nil
	}
	_, err = a.packWorldCopy(t, id, world, worldbackup.KindManual)
	return false, err
}

func (a *App) packWorldCopy(t worldbackup.Target, packID, world, kind string) (worldbackup.Info, error) {
	last := -1
	emit := func(stage string, pct int, message string) {
		a.emit("world:backup-progress", map[string]any{"packId": packID, "world": world, "stage": stage, "percent": pct, "error": message})
	}
	info, err := t.Backup(world, kind, func(done, total int) {
		if total <= 0 {
			return
		}
		if pct := done * 100 / total; pct != last {
			last = pct
			emit("packing", pct, "")
		}
	})
	if err != nil {
		emit("error", -1, err.Error())
		return info, err
	}
	emit("done", 100, "")
	a.cloudWorldCopied(worldKindPack, packID, world)
	return info, nil
}

// backupPackWorlds — копії світів збірки перед запуском або після виходу з гри.
func (a *App) backupPackWorlds(packID string, trigger worldbackup.Trigger, buf *console.Buffer) {
	t, err := a.packWorldTarget(packID)
	if err != nil || a.worldsRunning(worldKindPack, packID) {
		return
	}
	for _, w := range packWorlds(t.Root) {
		key := packID + "\x00" + w.Name
		worldPendingMu.Lock()
		pending := trigger == worldbackup.TriggerExit && worldPending[key]
		delete(worldPending, key)
		worldPendingMu.Unlock()
		kind := worldbackup.KindAuto
		if pending {
			kind = worldbackup.KindManual
		} else if !t.Wants(w.Name, trigger) {
			continue
		}
		if _, err := a.packWorldCopy(t, packID, w.Name, kind); err != nil {
			log.Printf("[worlds] копія «%s» не вдалася: %v", w.Name, err)
			if buf != nil {
				buf.AppendLevel(console.LevelWarn, fmt.Sprintf("Копію світу «%s» не зроблено: %v", w.Name, err))
			}
			a.emit("world:backup-failed", map[string]any{"world": w.Name, "error": err.Error()})
		}
	}
}

func (a *App) backupPackWorldsAfterExit(packID string) {
	go func() {
		defer crashguard.Recover("backupPackWorldsAfterExit")
		// Грі потрібна мить, щоб відпустити файли, а сесії — зникнути зі списку.
		time.Sleep(time.Second)
		a.backupPackWorlds(packID, worldbackup.TriggerExit, nil)
	}()
}

// PreviewPackWorldImport — що знайдено в zip/теці для імпорту в збірку.
func (a *App) PreviewPackWorldImport(packID, srcPath string) (servers.WorldImportPreview, error) {
	t, err := a.packWorldTarget(packID)
	if err != nil {
		return servers.WorldImportPreview{}, err
	}
	if err := os.MkdirAll(t.Root, 0o755); err != nil {
		return servers.WorldImportPreview{}, err
	}
	return servers.PreviewWorldImport(t.Root, srcPath)
}

// ImportPackWorld імпортує світ у saves збірки; прогрес — "world:import-progress".
func (a *App) ImportPackWorld(packID, srcPath, name string) (servers.WorldInfo, error) {
	t, err := a.packWorldTarget(packID)
	if err != nil {
		return servers.WorldInfo{}, err
	}
	if err := os.MkdirAll(t.Root, 0o755); err != nil {
		return servers.WorldInfo{}, err
	}
	defer t.Lock(name)()
	emit := func(stage string, pct int, message, failure string) {
		a.emit("world:import-progress", map[string]any{"packId": packID, "world": name, "stage": stage, "percent": pct, "message": message, "error": failure})
	}
	emit("importing", -1, "Підготовка…", "")
	last := -1
	w, err := servers.ImportWorld(t.Root, srcPath, name, func(done, total int) {
		if total <= 0 {
			return
		}
		if pct := done * 100 / total; pct != last {
			last = pct
			emit("importing", pct, fmt.Sprintf("Імпорт… %d/%d", done, total), "")
		}
	})
	if err != nil {
		emit("error", -1, "", err.Error())
		return servers.WorldInfo{}, err
	}
	if err := a.bringBakerMap(packID, w.Path); err != nil {
		log.Printf("[worlds] %v", err)
	}
	emit("done", 100, "Світ імпортовано", "")
	return w, nil
}

// ListWorldCopies — копії одного світу.
func (a *App) ListWorldCopies(kind, id, world string) ([]worldbackup.Info, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return nil, err
	}
	list := t.List(world)
	if kind == worldKindServer {
		for i := range list {
			list[i].CreatedBy = a.aiProvenanceOf("server-backup", id+"|"+list[i].ID)
		}
	}
	if list == nil {
		list = []worldbackup.Info{}
	}
	return list, nil
}

func (a *App) findWorldCopy(kind, id, world, copyID string) (worldbackup.Info, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return worldbackup.Info{}, err
	}
	for _, b := range t.List(world) {
		if b.ID == copyID {
			return b, nil
		}
	}
	return worldbackup.Info{}, fmt.Errorf("копію не знайдено")
}

// InspectWorldCopy — назва, дата гри та іконка з копії.
func (a *App) InspectWorldCopy(kind, id, world, copyID string) (worldbackup.Preview, error) {
	b, err := a.findWorldCopy(kind, id, world, copyID)
	if err != nil {
		return worldbackup.Preview{}, err
	}
	return worldbackup.Inspect(b.Path)
}

// RestoreWorldCopy відновлює копію: asNewName != "" — поруч як новий світ.
func (a *App) RestoreWorldCopy(kind, id, world, copyID, asNewName string) (WorldRestoreResult, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return WorldRestoreResult{}, err
	}
	if a.worldsRunning(kind, id) {
		if kind == worldKindServer {
			return WorldRestoreResult{}, fmt.Errorf("зупиніть сервер перед відновленням")
		}
		return WorldRestoreResult{}, fmt.Errorf("закрийте гру перед відновленням")
	}
	undo, name, err := t.Restore(world, copyID, strings.TrimSpace(asNewName))
	if err != nil {
		return WorldRestoreResult{}, err
	}
	return WorldRestoreResult{UndoID: undo, NewName: name}, nil
}

// DeleteWorldCopy видаляє копію.
func (a *App) DeleteWorldCopy(kind, id, world, copyID string) error {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	return t.Delete(world, copyID)
}

// ExportWorldCopy копіює zip у вибрану теку. "" — гравець скасував.
func (a *App) ExportWorldCopy(kind, id, world, copyID string) (string, error) {
	b, err := a.findWorldCopy(kind, id, world, copyID)
	if err != nil {
		return "", err
	}
	dir := bridgeDialogOpenFile("Куди зберегти копію", true, nil)
	if dir == "" {
		return "", nil
	}
	dst := filepath.Join(dir, b.Name)
	in, err := os.Open(b.Path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return dst, nil
}

// PickBackupFolder — вікно вибору теки копій із вільним місцем. Порожній шлях — скасовано.
func (a *App) PickBackupFolder() (BackupFolderChoice, error) {
	dir := bridgeDialogOpenFile("Куди класти копії світів", true, nil)
	if dir == "" {
		return BackupFolderChoice{}, nil
	}
	if err := worldbackup.Probe(dir); err != nil {
		return BackupFolderChoice{}, err
	}
	return BackupFolderChoice{Path: dir, FreeBytes: shareFreeSpace(dir)}, nil
}

// MoveWorldBackups переносить старі копії світу в чинну теку.
func (a *App) MoveWorldBackups(kind, id, world string) (int, error) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return 0, err
	}
	return t.Move(world)
}

func pngDataURL(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
