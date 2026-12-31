package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/safedel"
	"shaurma-launcher-backend/internal/worldbackup"
	"shaurma-launcher-backend/internal/worldparts"
)

// Світи в хмарі: кожна локальна копія світу з увімкненим «Також у хмару» відправляється окремим знімком.

type cloudWorld struct {
	Account string    `json:"account"`
	CloudID string    `json:"cloudId"`
	Base    string    `json:"base"`
	SentAt  time.Time `json:"sentAt"`
	// Pinned — акаунт вибрав гравець: замість нього інший не підставляється.
	Pinned bool `json:"pinned,omitempty"`
	// Copies — ID локальної копії -> знімок на Диску з тим самим вмістом.
	Copies map[string]string `json:"copies,omitempty"`
	// Past — куди світ уже відправлявся з інших акаунтів: повернення не плодить дублікатів.
	Past map[string]cloudWorld `json:"past,omitempty"`
}

// CloudWorldSetAccount — на який Google-акаунт відправляти копії цього світу.
func (a *App) CloudWorldSetAccount(kind, id, world, account string) error {
	if a.cloudEmail(account) == "" {
		return errors.New("цей Google-акаунт не підключено")
	}
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	worlds := loadCloudWorlds(t.Settings)
	old := worlds[world]
	if old.Account == account {
		old.Pinned = true
		worlds[world] = old
		return saveCloudWorlds(t.Settings, worlds)
	}
	past := old.Past
	if past == nil {
		past = map[string]cloudWorld{}
	}
	next := past[account]
	delete(past, account)
	if old.Account != "" && old.CloudID != "" {
		past[old.Account] = cloudWorld{CloudID: old.CloudID, Base: old.Base, SentAt: old.SentAt, Copies: old.Copies}
	}
	next.Account, next.Pinned, next.Past = account, true, past
	worlds[world] = next
	if err := saveCloudWorlds(t.Settings, worlds); err != nil {
		return err
	}
	a.emit("cloud:changed", nil)
	return nil
}

// Не частіше, ніж раз на годину: хмара повільніша за диск, а автокопії бувають щокілька хвилин.
const cloudWorldEvery = time.Hour

func loadCloudWorlds(settings string) map[string]cloudWorld {
	m := map[string]cloudWorld{}
	if data, err := os.ReadFile(filepath.Join(settings, ".shaurma", "cloud-worlds.json")); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func saveCloudWorlds(settings string, m map[string]cloudWorld) error {
	path := filepath.Join(settings, ".shaurma", "cloud-worlds.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(path, m)
}

func (a *App) cloudWorldCopied(kind, id, world string) {
	t, err := a.worldTargetFor(kind, id)
	if err != nil || !t.Config(world).Cloud || len(a.loadCloudAccounts().Accounts) == 0 {
		return
	}
	// «Лише хмара» відправляє кожну копію: інакше вона залишилась би тільки на ПК.
	if !t.Config(world).CloudOnly && time.Since(loadCloudWorlds(t.Settings)[world].SentAt) < cloudWorldEvery {
		return
	}
	go func() {
		defer crashguard.Recover("cloudWorldCopied")
		if err := a.pushWorld(kind, id, world); err != nil {
			log.Printf("[cloud] світ «%s»: %v", world, err)
			a.emit("cloud:world-failed", map[string]any{"world": world, "error": cloudErr(err).Error()})
		}
	}()
}

// pushWorld відправляє найсвіжішу локальну копію: вона вже цілісна, навіть якщо сервер працює.
func (a *App) pushWorld(kind, id, world string) error { return a.pushWorldCopy(kind, id, world, false) }

// pushWorldCopy — keep: лишити локальну копію, навіть якщо світ зберігається «лише в хмарі».
func (a *App) pushWorldCopy(kind, id, world string, keep bool) (err error) {
	ctx, done, err := startJob("world/" + id + "/" + world)
	if err != nil {
		return err
	}
	defer done()
	task := id + "/" + world
	finish := a.beginCloudTask("world", task, actCloudUp, world)
	defer func() { finish(err, false) }()
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	copies := t.List(world)
	if len(copies) == 0 {
		return errors.New("ще немає жодної копії світу")
	}
	tmp, err := os.MkdirTemp("", "shaurma-cloud-world-")
	if err != nil {
		return err
	}
	defer func() { _ = safedel.RemoveAll(tmp) }()
	if err := worldbackup.Unzip(copies[0].Path, tmp); err != nil {
		return err
	}
	var items []cloud.Item
	err = filepath.WalkDir(tmp, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(tmp, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if cloudHidden(worldKindPack, rel) {
			return nil
		}
		items = append(items, cloud.Item{Path: rel, Abs: path})
		return nil
	})
	if err != nil {
		return err
	}
	if err := cloud.Hash(ctx, items); err != nil {
		return err
	}
	included := []string{world}
	for _, p := range worldparts.Parts { // Незер і Край світу Paper
		if pathExists(filepath.Join(tmp, world+p.Suffix)) {
			included = append(included, world+p.Suffix)
		}
	}
	worlds := loadCloudWorlds(t.Settings)
	w := worlds[world]
	repo, account, err := a.cloudRepo(ctx, w.Account)
	if err != nil && !w.Pinned {
		repo, account, err = a.cloudRepo(ctx, "")
	}
	if err != nil {
		return err
	}
	if w.Account != account {
		w = cloudWorld{Account: account, Past: w.Past}
	}
	if w.CloudID == "" {
		w.CloudID = cloud.NewCloudID()
	}
	device, deviceName := a.cloudDevice()
	snap, err := repo.Push(ctx, cloud.PushRequest{CloudID: w.CloudID, Kind: cloud.KindWorld, Name: world, Parent: w.Base,
		Device: device, DeviceName: deviceName, Meta: a.worldMeta(kind, id, world),
		Selection: cloud.Selection{Included: included}, Items: items},
		func(d, total int64) {
			a.cloudTaskProgress("world", task, "upload", d, total)
			a.cloudProgress(kind, id, "world", d, total)
		})
	if err != nil {
		return err
	}
	w.Base, w.SentAt = snap.ID, snap.At
	if w.Copies == nil {
		w.Copies = map[string]string{}
	}
	w.Copies[copies[0].ID] = snap.ID
	// «Скільки копій лишати» діє й у хмарі. Копія вже відправлена, тож невдале прибирання лише пишеться в журнал.
	rules := t.Config(world)
	removed, err := repo.Trim(ctx, w.CloudID, rules.KeepCount, rules.KeepDays, rules.CloudPurge)
	if err != nil {
		log.Printf("[cloud] старі копії світу «%s» не прибрано: %v", world, err)
	}
	maps.DeleteFunc(w.Copies, func(_, snapshot string) bool { return slices.Contains(removed, snapshot) })
	worlds = loadCloudWorlds(t.Settings)
	worlds[world] = w
	a.cloudProgress(kind, id, "done", 1, 1)
	if err := saveCloudWorlds(t.Settings, worlds); err != nil {
		return err
	}
	if c := t.Config(world); c.Cloud && c.CloudOnly && !keep {
		// Лише після вдалої відправки: якщо вона впала, копія лишається на ПК.
		if err := t.Delete(world, copies[0].ID); err != nil {
			return err
		}
	}
	a.emit("cloud:changed", nil)
	return nil
}

// worldMeta — паспорт копії: звідки світ, з якої збірки, версії й лаунчера. Його видно, навіть коли збірки вже немає.
// ownerCloud прив'язує копію до збірки на іншому ПК.
func (a *App) worldMeta(kind, id, world string) map[string]string {
	name, mc, loader, loaderVersion := a.worldOwner(kind, id)
	m := map[string]string{"owner": id, "ownerKind": kind, "ownerName": name, "mc": mc, "loader": loader, "loaderVersion": loaderVersion,
		"launcher": readLauncherVersion(backendInitConfig.InstallDir), "world": world}
	if link, err := a.loadLink(kind, id); err == nil && link != nil {
		m["ownerCloud"] = link.CloudID
	}
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return m
	}
	if info, err := w.ReadInfo(); err == nil {
		m["levelName"], m["gameVersion"], m["dataVersion"] = info.LevelName, info.Version, fmt.Sprint(info.DataVersion)
	}
	if icon, err := os.ReadFile(filepath.Join(w.Dir, "icon.png")); err == nil && len(icon) < 256<<10 {
		if url := assetThumbnail(pngDataURL(icon), 64); len(url) < 32<<10 {
			m["icon"] = url
		}
	}
	var mods []string
	for _, x := range a.worldMods(kind, id) {
		if len(mods) < 500 {
			mods = append(mods, x.ID)
		}
	}
	m["mods"] = strings.Join(mods, ",")
	return m
}

// CloudWorldSend відправляє останню копію світу зараз.
func (a *App) CloudWorldSend(kind, id, world string) error {
	return cloudErr(a.pushWorld(kind, id, world))
}

// CloudWorldCopy — копія світу в хмарі.
type CloudWorldCopy struct {
	CloudID    string    `json:"cloudId"`
	Snapshot   string    `json:"snapshot"`
	DeviceName string    `json:"deviceName"`
	At         time.Time `json:"at"`
	// CopyIDs — локальні копії з тим самим вмістом.
	CopyIDs []string `json:"copyIds,omitempty"`
}

// CloudWorldCopies — копії світу з усіх пристроїв: цього й тих, що мають таку саму збірку.
func (a *App) CloudWorldCopies(kind, id, world string) ([]CloudWorldCopy, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return nil, err
	}
	out := []CloudWorldCopy{}
	if len(a.loadCloudAccounts().Accounts) == 0 {
		return out, nil
	}
	repo, _, err := a.cloudRepo(ctx, loadCloudWorlds(t.Settings)[world].Account)
	if err != nil {
		return nil, cloudErr(err)
	}
	builds, err := repo.Builds(ctx)
	if err != nil {
		return nil, cloudErr(err)
	}
	stored := loadCloudWorlds(t.Settings)[world]
	mine := stored.CloudID
	local := map[string][]string{}
	for copyID, snapshot := range stored.Copies {
		local[snapshot] = append(local[snapshot], copyID)
	}
	// На іншому ПК у збірки інший ID, тому власника впізнаємо ще й за прив'язкою збірки до хмари.
	link, _ := a.loadLink(kind, id)
	for _, b := range builds {
		if b.Kind != cloud.KindWorld || b.Name != world {
			continue
		}
		same := b.ID == mine || b.Meta["owner"] == id || (link != nil && b.Meta["ownerCloud"] == link.CloudID)
		if !same {
			continue
		}
		history, err := repo.History(ctx, b.ID)
		if err != nil {
			return nil, cloudErr(err)
		}
		for _, h := range history {
			out = append(out, CloudWorldCopy{CloudID: b.ID, Snapshot: h.ID, DeviceName: b.DeviceName, At: h.At, CopyIDs: local[h.ID]})
		}
	}
	return out, nil
}

// CloudWorldDelete прибирає одну копію світу з Диска; локальні копії не чіпаються.
func (a *App) CloudWorldDelete(kind, id, world, cloudID, snapshot string) error {
	ctx, done, err := startJob("world/" + id + "/" + world)
	if err != nil {
		return err
	}
	defer done()
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return err
	}
	repo, _, err := a.cloudRepo(ctx, loadCloudWorlds(t.Settings)[world].Account)
	if err != nil {
		return cloudErr(err)
	}
	snap, err := repo.Snapshot(ctx, cloudID, snapshot)
	if err != nil {
		return cloudErr(err)
	}
	if snap.Kind != cloud.KindWorld || snap.Name != world {
		return errors.New("це копія іншого світу")
	}
	newest, err := repo.DeleteSnapshot(ctx, cloudID, snapshot)
	if err != nil {
		return cloudErr(err)
	}
	// Позначка «у хмарі» на світі має відповідати тому, що там лишилось.
	worlds := loadCloudWorlds(t.Settings)
	if w, ok := worlds[world]; ok && w.CloudID == cloudID {
		w.SentAt = newest
		if newest.IsZero() {
			w.Base = ""
		}
		worlds[world] = w
		if err := saveCloudWorlds(t.Settings, worlds); err != nil {
			return err
		}
	}
	a.emit("cloud:changed", nil)
	return nil
}

// CloudWorldDownload скачує копію світу з Диска в локальні копії; відновлюється вона звичайним шляхом.
func (a *App) CloudWorldDownload(kind, id, world, cloudID, snapshot string) (worldbackup.Info, error) {
	var none worldbackup.Info
	if err := worldbackup.CheckName(world); err != nil {
		return none, err
	}
	ctx, done, err := startJob("world/" + id + "/" + world)
	if err != nil {
		return none, err
	}
	defer done()
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return none, err
	}
	repo, _, err := a.cloudRepo(ctx, loadCloudWorlds(t.Settings)[world].Account)
	if err != nil {
		return none, cloudErr(err)
	}
	snap, err := repo.Snapshot(ctx, cloudID, snapshot)
	if err != nil {
		return none, cloudErr(err)
	}
	if snap.Kind != cloud.KindWorld || snap.Name != world {
		return none, errors.New("це копія іншого світу")
	}
	tmp := filepath.Join(a.cloudDir(), "world", cloudID)
	total, got := snap.Size(), int64(0)
	for _, f := range snap.Files {
		if f.Path[0] == '@' {
			continue
		}
		if err := repo.Fetch(ctx, f, filepath.Join(tmp, filepath.FromSlash(f.Path))); err != nil {
			return none, cloudErr(err)
		}
		got += f.Size
		a.cloudProgress(kind, id, "download", got, total)
	}
	c := t.Config(world)
	info, err := worldbackup.Create(tmp, world, t.Dir(world, c), worldbackup.KindImported, snap.DeviceName, nil)
	if err != nil {
		return none, err
	}
	_ = os.Chtimes(info.Path, snap.At, snap.At)
	worlds := loadCloudWorlds(t.Settings)
	w := worlds[world]
	if w.Copies == nil {
		w.Copies = map[string]string{}
	}
	w.Copies[info.ID] = snapshot
	worlds[world] = w
	if err := saveCloudWorlds(t.Settings, worlds); err != nil {
		return none, err
	}
	a.cloudProgress(kind, id, "done", 1, 1)
	return info, safedel.RemoveAll(tmp)
}
