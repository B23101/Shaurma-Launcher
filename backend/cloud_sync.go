package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/activity"
	"shaurma-launcher-backend/internal/crashguard"
)

// Фонова синхронізація: черга відправлень, прогрес у завданнях і заборона запуску, поки вона триває.

var errCloudBusy = errors.New("триває синхронізація з хмарою — дочекайтесь завершення або скасуйте її в завданнях")

// cloudHeld — чиї файли саме зараз читаються для відправлення: їх не можна міняти.
var cloudHeld sync.Map // kind/id -> struct{}

func cloudHold(kind, id string) func() {
	key := kind + "/" + id
	cloudHeld.Store(key, struct{}{})
	return func() { cloudHeld.Delete(key) }
}

func cloudHolds(packID string) bool {
	_, held := cloudHeld.Load(worldKindPack + "/" + packID)
	return held
}

// cloudLockErr — збірка чи сервер зайняті хмарою. kind тут як у передачі друзям: build або server.
func cloudLockErr(kind, id string) error {
	if kind == "build" {
		kind = worldKindPack
	}
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cloudJobs.cancel[kind+"/"+id] != nil {
		return errCloudBusy
	}
	return nil
}

func (a *App) cloudTargetRunning(kind, id string) bool {
	return a.worldsRunning(kind, id) || (kind == worldKindPack && a.isLaunchTracked(id))
}

func (a *App) cloudTargetName(kind, id string) string {
	if kind == worldKindServer {
		return a.activityServerName(id)
	}
	return a.activityPackName(id)
}

// ── Завдання ──────────────────────────────────────────────────────────────

func cloudTaskID(kind, id string) string { return "cloud:" + kind + "/" + id }

// beginCloudTask показує роботу в завданнях. finish прибирає її; quiet — без підсумку.
func (a *App) beginCloudTask(kind, id, act, title string) (finish func(err error, quiet bool)) {
	task := cloudTaskID(kind, id)
	target := id
	if kind == "install" || kind == "world" { // не збірка: її кнопки це не блокує
		target = ""
	}
	a.actUpdate(activity.Activity{ID: task, Kind: act, Title: title, Target: target, Percent: -1})
	stop := make(chan struct{})
	go func() {
		defer crashguard.Recover("cloudTask")
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				activities.Touch(task)
			}
		}
	}()
	return func(err error, quiet bool) {
		close(stop)
		switch {
		case quiet || isCloudCancelled(err):
			a.actRemove(task)
		case err != nil:
			a.actFinish(task, err.Error())
		default:
			a.actFinish(task, "")
		}
	}
}

func isCloudCancelled(err error) bool {
	return err != nil && (errors.Is(err, context.Canceled) || err.Error() == cloudErr(context.Canceled).Error())
}

func (a *App) cloudTaskProgress(kind, id, stage string, done, total int64) {
	task := cloudTaskID(kind, id)
	if !slices.Contains([]string{"scan", "upload", "download"}, stage) || !activities.Has(task) {
		return
	}
	pct := -1
	if total > 0 && stage != "scan" {
		pct = int(done * 100 / total)
	}
	target := id
	if kind == "install" || kind == "world" { // не збірка: її кнопки це не блокує
		target = ""
	}
	a.actUpdate(activity.Activity{ID: task, Target: target, Percent: pct})
}

// ── Черга ─────────────────────────────────────────────────────────────────

// CloudPushDone — підсумок одного відправлення (подія cloud:push-done).
type CloudPushDone struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // sent, same, newer, cancelled, error
	CloudPushResult
	Error string `json:"error,omitempty"`
	Left  int    `json:"left"` // скільки ще в цій черзі
}

// CloudPushStart ставить відправлення в чергу й одразу повертається. Уся черга закріплюється відразу:
// жодну з цих збірок не можна запустити, доки її не відправлено.
func (a *App) CloudPushStart(list []CloudPushRequest) error {
	type job struct {
		q    CloudPushRequest
		name string
		ctx  context.Context
		done func()
		// taken — роботу вже забрала черга або скасування.
		taken atomic.Bool
	}
	var jobs []*job
	release := func() {
		for _, j := range jobs {
			j.done()
		}
	}
	for _, q := range list {
		if q.Kind != worldKindPack && q.Kind != worldKindServer {
			release()
			return errors.New("невідомий тип")
		}
		name := a.cloudTargetName(q.Kind, q.ID)
		if err := installingErr(a.cloudGroupOf(q.Kind, q.ID)); err != nil {
			release()
			return err
		}
		ctx, done, err := startJob(q.Kind + "/" + q.ID)
		if err != nil {
			release()
			return err
		}
		jobs = append(jobs, &job{q: q, name: name, ctx: ctx, done: done})
		if a.cloudTargetRunning(q.Kind, q.ID) {
			release()
			return errors.New("зупиніть «" + name + "» перед відправленням")
		}
	}
	if len(jobs) == 0 {
		return errors.New("нічого не вибрано")
	}
	a.emit("cloud:changed", nil)
	for _, j := range jobs {
		a.actUpdate(activity.Activity{ID: cloudTaskID(j.q.Kind, j.q.ID), Kind: actCloudUp, Title: j.name, Target: j.q.ID,
			Percent: -1, State: activity.StateWaiting})
		// Скасоване в черзі звільняє збірку одразу, не чекаючи на попередні.
		context.AfterFunc(j.ctx, func() {
			if j.taken.CompareAndSwap(false, true) {
				a.actRemove(cloudTaskID(j.q.Kind, j.q.ID))
				j.done()
			}
		})
	}
	stop := make(chan struct{})
	go func() {
		defer crashguard.Recover("cloudQueueTouch")
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				for _, j := range jobs {
					if j.taken.Load() {
						continue
					}
					activities.Touch(cloudTaskID(j.q.Kind, j.q.ID))
				}
			}
		}
	}()
	go func() {
		defer crashguard.Recover("CloudPushStart")
		defer close(stop)
		marks := a.newBusyMarks()
		defer marks.clear()
		defer release() // повторний виклик безпечний: паніка не лишить збірку замкненою
		for _, j := range jobs {
			if !j.taken.CompareAndSwap(false, true) {
				continue
			}
			marks.mark(j.ctx, j.q.Kind, j.q.ID, j.q.Account)
			res, err := a.cloudPush(j.ctx, j.q)
			j.done()
			if left := slices.ContainsFunc(jobs, func(x *job) bool { return !x.taken.Load() }); left {
				marks.mark(context.Background(), j.q.Kind, j.q.ID, j.q.Account) // після першого відправлення копію вже видно
			} else {
				marks.clear()
			}
			out := CloudPushDone{Kind: j.q.Kind, ID: j.q.ID, Name: j.name, CloudPushResult: res, Status: "sent"}
			switch {
			case isCloudCancelled(err):
				out.Status = "cancelled"
			case err != nil:
				out.Status, out.Error = "error", err.Error()
			case res.NeedsUpdate:
				out.Status = "newer"
			case res.Same:
				out.Status = "same"
			}
			for _, x := range jobs {
				if !x.taken.Load() {
					out.Left++
				}
			}
			a.actFinish(cloudTaskID(j.q.Kind, j.q.ID), out.Error) // якщо до самої роботи не дійшло
			a.emit("cloud:push-done", out)
			if out.Left == 0 {
				a.emit("cloud:changed", nil)
			}
		}
	}()
	return nil
}

// CloudSync — відправити зміни одним кліком, з тим самим вибором, що й минулого разу. Разом із головною
// збіркою йдуть варіанти її хмарної мультизбірки. false — збірка ще не в хмарі, треба вибрати, що відправляти.
func (a *App) CloudSync(kind, id string) (bool, error) {
	accounts := a.loadCloudAccounts().Accounts
	linked := func(id string) *cloudLink {
		link, err := a.loadLink(kind, id)
		if err != nil || link == nil || !slices.ContainsFunc(accounts, func(x storedCloudAccount) bool { return x.ID == link.Account }) {
			return nil
		}
		return link
	}
	main := linked(id)
	if main == nil {
		return false, nil
	}
	ids := []string{id}
	if kind == worldKindPack {
		if p, ok := a.customPacks.Get(id); ok && p.Multi != nil && p.Multi.Root {
			ids = append(ids, a.variantsParentsFirst(id)...)
		}
	}
	var list []CloudPushRequest
	for _, x := range ids {
		link := linked(x)
		if link == nil || link.Account != main.Account || (x != id && link.Group != main.CloudID) {
			continue
		}
		list = append(list, CloudPushRequest{Kind: kind, ID: x, Account: link.Account, Included: link.Selection.Included,
			Excluded: link.Selection.Excluded, Look: link.Look, Settings: link.Settings, Together: x != id, quick: true})
	}
	return true, a.CloudPushStart(list)
}

// variantsParentsFirst — варіанти головної збірки, основа завжди раніше за тих, хто від неї залежить.
func (a *App) variantsParentsFirst(root string) []string {
	var out []string
	depth := map[string]int{}
	for _, m := range a.multiMembers(root) {
		if m.ID == root {
			continue
		}
		chain, err := a.ancestors(m.ID)
		if err != nil {
			continue
		}
		depth[m.ID] = len(chain)
		out = append(out, m.ID)
	}
	slices.SortStableFunc(out, func(x, y string) int { return depth[x] - depth[y] })
	return out
}
