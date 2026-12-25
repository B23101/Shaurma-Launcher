package main

import (
	"sync"
	"time"

	"shaurma-launcher-backend/internal/minecraft"
	syncengine "shaurma-launcher-backend/internal/sync"
)

// progressGap — події прогресу однієї роботи йдуть в інтерфейс не частіше. Дрібні файли завершуються сотнями на
// секунду, а кожна подія змушує перемалювати списки збірок.
const progressGap = 200 * time.Millisecond

// progressGate пропускає першу подію роботи, а решту — раз на progressGap, завжди з найсвіжішими даними.
// Зміна етапу та завершення проходять одразу.
type progressGate struct {
	mu   sync.Mutex
	jobs map[string]*gatedJob
}

type gatedJob struct {
	at      time.Time
	state   string
	pending func()
	timer   *time.Timer
}

var progressEvents progressGate

// offer надсилає подію зараз або відкладає її. final — робота завершилась: відкладене вже неактуальне.
func (g *progressGate) offer(key, state string, final bool, send func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	job := g.jobs[key]
	if final {
		if job != nil && job.timer != nil {
			job.timer.Stop()
		}
		delete(g.jobs, key)
		send()
		return
	}
	if job == nil {
		if g.jobs == nil {
			g.jobs = map[string]*gatedJob{}
		}
		job = &gatedJob{}
		g.jobs[key] = job
	}
	wait := progressGap - time.Since(job.at)
	if job.state != state || wait <= 0 {
		job.at, job.state, job.pending = time.Now(), state, nil
		send()
		return
	}
	if job.pending == nil {
		job.timer = time.AfterFunc(wait, func() { g.flush(key, job) })
	}
	job.pending = send
}

func (g *progressGate) flush(key string, job *gatedJob) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.jobs[key] != job || job.pending == nil {
		return
	}
	send := job.pending
	job.at, job.pending = time.Now(), nil
	send()
}

// progressOf розпізнає подію прогресу: яка це робота, на якому вона етапі та чи завершилась. key "" — звичайна подія.
func progressOf(name string, payload any) (key, state string, final bool) {
	switch p := payload.(type) {
	case LaunchProgress:
		if name == "launch:progress" && p.Warning == "" {
			return name + p.InstanceID, string(p.Stage), p.Done || p.Error != ""
		}
	case syncengine.RunnerProgress:
		return name + p.PackID, string(p.Mode) + string(p.Stage), p.Done || p.Error != nil || p.Mode != syncengine.ModeRunning
	case customSyncProgressPayload:
		return name + p.PackID, p.Mode + p.Stage, p.Done || p.Mode != "running"
	case minecraft.InstallProgress:
		return name, p.Stage, p.Percent >= 100
	case map[string]any:
		switch name {
		case "installer:progress":
			return name + mapStr(p, "packId"), "", mapInt(p, "percent") >= 100
		case "browser:progress":
			return name + mapStr(p, "packId") + "/" + mapStr(p, "projectId"), "", mapInt(p, "percent") >= 100
		}
	}
	return "", "", false
}
