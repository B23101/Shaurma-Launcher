package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/packdir"
	"shaurma-launcher-backend/internal/safedel"
)

// Створення варіанта у фоні: прогрес видно на збірці, а запустити чи змінити її можна лише після завершення.

// variantUnfinished — файл у теці варіанта, поки його створюють.
const variantUnfinished = ".creating"

// variantMode — режим прогресу: за ним інтерфейс відрізняє створення від завантаження.
const variantMode = "variant"

var errVariantBusy = errors.New("варіант ще створюється")

type variantJob struct {
	cancel context.CancelFunc
	done   chan struct{}
}

var variantJobs sync.Map // ID -> *variantJob

func variantJobErr(id string) error {
	if _, busy := variantJobs.Load(id); busy {
		return errVariantBusy
	}
	return nil
}

// variantCreating — чи створюється зараз якийсь варіант цієї групи.
func (a *App) variantCreating(group string) bool {
	busy := false
	variantJobs.Range(func(id, _ any) bool {
		busy = a.groupOf(id.(string)) == group
		return !busy
	})
	return busy
}

// cancelVariant скасовує створення й чекає, поки приберуться файли. false — варіант не створюється.
func cancelVariant(id string) bool {
	v, ok := variantJobs.Load(id)
	if !ok {
		return false
	}
	job := v.(*variantJob)
	job.cancel()
	<-job.done
	return true
}

// VariantCreated — підсумок створення (подія multi:created).
type VariantCreated struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Cancelled bool   `json:"cancelled,omitempty"`
	Error     string `json:"error,omitempty"`
}

// CreateVariant заводить варіант і наповнює його у фоні. Помилки запиту повертаються одразу,
// решта — подією multi:created.
func (a *App) CreateVariant(req CreateVariantRequest) (string, error) {
	ctx, cancel := context.WithCancel(context.Background())
	id := ""
	last, at := -1, time.Time{}
	progress := func(done, total int, path string) {
		pct := done * 100 / max(total, 1)
		if pct == last && time.Since(at) < 300*time.Millisecond {
			return
		}
		last, at = pct, time.Now()
		a.variantProgress(id, pct, filepath.Base(path))
	}
	id, fill, err := a.createVariant(ctx, req, progress)
	if err != nil {
		cancel()
		return "", err
	}
	job := &variantJob{cancel: cancel, done: make(chan struct{})}
	variantJobs.Store(id, job)
	a.variantProgress(id, 0, "")
	a.emit("builds:changed", id)
	go func() {
		defer crashguard.Recover("CreateVariant")
		defer cancel()
		out := VariantCreated{ID: id, Label: a.variantLabel(id)}
		err := errors.New("створення обірвалося")
		defer func() {
			a.dlTransientMu.Lock()
			delete(a.dlTransient, id)
			a.dlTransientMu.Unlock()
			variantJobs.Delete(id)
			close(job.done)
			switch {
			case errors.Is(err, context.Canceled):
				out.Cancelled = true
			case err != nil:
				out.Error = err.Error()
			}
			a.activityNotify()
			a.emit("builds:changed", id)
			a.emit("multi:changed", a.groupOf(id))
			a.emit("multi:created", out)
		}()
		err = fill()
	}()
	return id, nil
}

// createVariantNow — те саме, але з очікуванням: для відновлення з хмари.
func (a *App) createVariantNow(req CreateVariantRequest) (string, error) {
	id, fill, err := a.createVariant(context.Background(), req, nil)
	if err != nil {
		return "", err
	}
	return id, fill()
}

func (a *App) variantProgress(id string, pct int, file string) {
	p := &builds.Progress{Percent: pct, CurrentFile: file, Mode: variantMode}
	a.dlTransientMu.Lock()
	a.dlTransient[id] = p
	a.dlTransientMu.Unlock()
	a.activityNotify()
	a.emit("multi:progress", map[string]any{"id": id, "progress": p})
}

func (a *App) variantSpace() int64 { return shareFreeSpace(a.cfg.InstancesDir()) }

// runAssemble оновлює варіант з основи. Якщо це триває довше за мить, прогрес видно на самій збірці.
func (a *App) runAssemble(id string, v multibuild.Variant) (multibuild.Report, error) {
	rep, err := a.runAssembleNow(id, v)
	a.rememberVariantErr(id, err)
	return rep, err
}

func (a *App) runAssembleNow(id string, v multibuild.Variant) (multibuild.Report, error) {
	if v.Progress != nil || variantJobErr(id) != nil || a.dlTransient == nil {
		return v.Assemble()
	}
	started, last, at := time.Now(), -1, time.Time{}
	v.Progress = func(done, total int, path string) {
		pct := done * 100 / max(total, 1)
		if time.Since(started) < 400*time.Millisecond || (pct == last && time.Since(at) < 300*time.Millisecond) {
			return
		}
		last, at = pct, time.Now()
		a.variantProgress(id, pct, filepath.Base(path))
	}
	defer func() {
		if last < 0 {
			return
		}
		a.dlTransientMu.Lock()
		delete(a.dlTransient, id)
		a.dlTransientMu.Unlock()
		a.activityNotify()
		a.emit("multi:synced", id)
		a.emit("builds:changed", id)
	}()
	return v.Assemble()
}

// unfinishedPacks — збірки, роботу над якими перерве закриття лаунчера.
func (a *App) unfinishedPacks() []string {
	var ids []string
	if a.syncMgr != nil && a.syncMgr.HasActive() {
		ids = append(ids, a.syncMgr.ActivePackIDs()...)
	}
	variantJobs.Range(func(id, _ any) bool {
		ids = append(ids, id.(string))
		return true
	})
	return ids
}

func (a *App) dropVariant(id, dir string) {
	_ = a.customPacks.Delete(id)
	_ = a.cfg.DeleteInstanceConfig(id)
	_ = safedel.RemoveAll(dir)
	_ = safedel.RemoveIfEmpty(filepath.Dir(dir))
}

// dropUnfinishedVariants прибирає варіанти, створення яких обірвало вимкнення ПК: у них лише копії з основи.
func (a *App) dropUnfinishedVariants() {
	for _, p := range slices.Clone(a.customPacks.List()) {
		if p.Multi == nil || p.Multi.Root || a.buildsReg.Exists(p.ID) || variantJobErr(p.ID) != nil {
			continue
		}
		dir := a.packDir(p.ID, "")
		marker := filepath.Join(dir, variantUnfinished)
		if _, err := os.Stat(marker); err != nil {
			continue
		}
		// У ньому вже грали: мітка лишилась помилково, а всередині світи гравця.
		if pathExists(filepath.Join(dir, ".minecraft", "logs")) {
			a.buildsReg.SetInstalled(p.ID, builds.KindCustom, "")
			_ = os.Remove(marker)
			continue
		}
		a.dropVariant(p.ID, dir)
	}
}

// saveLostVariants переносить у кошик теки варіантів, яких лаунчер не впізнав (наприклад, їхній instance.json
// пошкоджено): разом зі збіркою зникли б і їхні світи.
func (a *App) saveLostVariants(packID, packDir string) error {
	src := filepath.Join(packDir, packdir.VariantsDir)
	entries, err := os.ReadDir(src)
	if err != nil || !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() }) {
		return nil
	}
	dst := filepath.Join(a.multiStore().TrashDir(), fmt.Sprintf("%s-variants~%d", packID, time.Now().UnixNano()))
	return movePackDir(src, dst)
}
