// Package installlog — журнал встановлень: що ставилось, які етапи пройшло й чим закінчилось.
// Записи переживають перезапуск лаунчера, тож видно й те, що обірвалося разом із ним.
package installlog

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Види встановлень.
const (
	KindPack      = "pack"      // встановлення збірки
	KindUpdate    = "update"    // оновлення модпака
	KindMinecraft = "minecraft" // файли гри й лоадера
	KindMigrate   = "migrate"   // перенесення з іншого лаунчера
	KindServer    = "server"    // встановлення сервера
)

// Стани.
const (
	Running     = "running"
	Paused      = "paused"
	Done        = "done"
	Failed      = "failed"
	Cancelled   = "cancelled"
	Interrupted = "interrupted" // лаунчер закрився посеред роботи
)

const (
	maxJobs   = 60
	maxStages = 40
	saveEvery = 3 * time.Second
)

// Stage — один етап і час його початку.
type Stage struct {
	Name string `json:"name"`
	At   int64  `json:"at"`
}

// Retry — дані, з якими встановлення можна повторити.
type Retry struct {
	VersionID string `json:"versionId,omitempty"`
	Archive   string `json:"archive,omitempty"`
	Name      string `json:"name,omitempty"`
	Color     string `json:"color,omitempty"`
	Icon      string `json:"icon,omitempty"`
}

// Job — одне встановлення.
type Job struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Target     string  `json:"target"`
	Title      string  `json:"title"`
	State      string  `json:"state"`
	StartedAt  int64   `json:"startedAt"`
	EndedAt    int64   `json:"endedAt,omitempty"`
	Stages     []Stage `json:"stages"`
	Percent    int     `json:"percent"`
	File       string  `json:"file,omitempty"`
	Files      int     `json:"files,omitempty"`
	FilesTotal int     `json:"filesTotal,omitempty"`
	Bytes      int64   `json:"bytes,omitempty"`
	BytesTotal int64   `json:"bytesTotal,omitempty"`
	Error      string  `json:"error,omitempty"`
	RolledBack bool    `json:"rolledBack,omitempty"`
	Retry      Retry   `json:"retry,omitzero"`
}

func (j *Job) active() bool { return j.State == Running || j.State == Paused }

// Event — що змінилося у встановленні. Порожні поля лишають попереднє значення.
type Event struct {
	Kind, Target, Title     string
	State, Stage, File, Err string
	Percent                 int
	Files, FilesTotal       int
	Bytes, BytesTotal       int64
	Retry                   *Retry
}

// Log — потокобезпечний журнал.
type Log struct {
	mu       sync.Mutex
	path     string
	jobs     []*Job // від найновішого
	seq      int
	lastSave time.Time
	now      func() time.Time
	onChange func()
}

// Open читає журнал. Те, що «тривало» на момент закриття, стає перерваним.
func Open(path string, onChange func()) *Log {
	l := &Log{path: path, now: time.Now, onChange: onChange}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &l.jobs)
	}
	kept := l.jobs[:0]
	changed := false
	for _, j := range l.jobs {
		if j == nil || j.ID == "" {
			continue
		}
		if j.active() {
			j.State, changed = Interrupted, true
			if j.EndedAt == 0 && len(j.Stages) > 0 {
				j.EndedAt = j.Stages[len(j.Stages)-1].At
			}
		}
		kept = append(kept, j)
	}
	l.jobs = kept
	if changed {
		l.saveLocked()
	}
	return l
}

func (l *Log) saveLocked() {
	l.lastSave = l.now()
	_ = atomicfile.WriteJSONAtomic(l.path, l.jobs)
}

func (l *Log) findActive(target string, kinds ...string) *Job {
	for _, j := range l.jobs {
		if j.Target == target && j.active() {
			if len(kinds) == 0 {
				return j
			}
			for _, k := range kinds {
				if j.Kind == k {
					return j
				}
			}
		}
	}
	return nil
}

// Begin відкриває новий запис; незавершений запис цієї ж цілі й виду продовжується.
func (l *Log) Begin(e Event) {
	l.mu.Lock()
	j := l.findActive(e.Target, e.Kind)
	if j == nil {
		j = l.addLocked(e)
	}
	if e.Retry != nil {
		j.Retry = *e.Retry
	}
	l.saveLocked()
	l.mu.Unlock()
	l.changed()
}

func (l *Log) addLocked(e Event) *Job {
	now := l.now()
	l.seq++
	j := &Job{ID: fmt.Sprintf("%d-%d", now.UnixMilli(), l.seq), Kind: e.Kind, Target: e.Target, Title: e.Title,
		State: Running, StartedAt: now.UnixMilli(), Percent: -1, Stages: []Stage{}}
	l.jobs = append([]*Job{j}, l.jobs...)
	if len(l.jobs) > maxJobs {
		l.jobs = l.jobs[:maxJobs]
	}
	return j
}

// Observe застосовує подію прогресу. Подія без активного запису створює його, якщо встановлення триває;
// завершальна подія без активного запису ігнорується (підсумок уже записано).
func (l *Log) Observe(e Event) {
	if e.Target == "" {
		return
	}
	l.mu.Lock()
	kinds := []string{e.Kind}
	if e.Kind == KindPack {
		kinds = append(kinds, KindUpdate) // оновлення модпака шле ті самі події, що й встановлення
	}
	j := l.findActive(e.Target, kinds...)
	if j == nil {
		if e.State != Running {
			l.mu.Unlock()
			return
		}
		j = l.addLocked(e)
	}
	notify := l.applyLocked(j, e)
	if j.State == Done && !j.worked() {
		l.dropLocked(j)
	}
	if notify || l.now().Sub(l.lastSave) >= saveEvery {
		l.saveLocked()
		notify = true
	}
	l.mu.Unlock()
	if notify {
		l.changed()
	}
}

// applyLocked повертає true, коли змінився етап або стан (таке зберігаємо одразу).
func (l *Log) applyLocked(j *Job, e Event) bool {
	now := l.now().UnixMilli()
	big := false
	if e.Title != "" {
		j.Title = e.Title
	}
	if e.Stage != "" && (len(j.Stages) == 0 || j.Stages[len(j.Stages)-1].Name != e.Stage) && len(j.Stages) < maxStages {
		j.Stages = append(j.Stages, Stage{Name: e.Stage, At: now})
		j.Files, j.FilesTotal, j.Bytes, j.BytesTotal = 0, 0, 0, 0
		big = true
	}
	if e.File != "" {
		j.File = e.File
	}
	if e.FilesTotal > 0 {
		j.Files, j.FilesTotal = e.Files, e.FilesTotal
	}
	if e.BytesTotal > 0 {
		j.Bytes, j.BytesTotal = e.Bytes, e.BytesTotal
	}
	j.Percent = e.Percent
	if e.Err != "" {
		j.Error = e.Err
	}
	if e.State != "" && e.State != j.State {
		j.State = e.State
		big = true
	}
	if !j.active() {
		j.EndedAt = now
		if j.State == Done {
			j.Percent, j.File, j.Error = 100, "", ""
		}
	}
	return big
}

// worked — чи було що робити. Перевірка збірки, у якій усе вже на місці, журналу не засмічує.
func (j *Job) worked() bool {
	if j.Kind != KindPack && j.Kind != KindUpdate {
		return true
	}
	for _, s := range j.Stages {
		if s.Name == "downloading" || s.Name == "extracting" {
			return true
		}
	}
	return false
}

func (l *Log) dropLocked(j *Job) {
	for i, x := range l.jobs {
		if x == j {
			l.jobs = append(l.jobs[:i], l.jobs[i+1:]...)
			return
		}
	}
}

// MarkRolledBack — після збою повернуто попередню версію.
func (l *Log) MarkRolledBack(target string) {
	l.mu.Lock()
	for _, j := range l.jobs {
		if j.Target == target && j.Kind == KindUpdate {
			if j.active() {
				j.State, j.EndedAt = Interrupted, l.now().UnixMilli()
			}
			j.RolledBack = true
			break
		}
	}
	l.saveLocked()
	l.mu.Unlock()
	l.changed()
}

func (l *Log) changed() {
	if l.onChange != nil {
		l.onChange()
	}
}

// List повертає копію журналу від найновішого.
func (l *Log) List() []Job {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Job, 0, len(l.jobs))
	for _, j := range l.jobs {
		c := *j
		c.Stages = append([]Stage{}, j.Stages...)
		out = append(out, c)
	}
	return out
}

// Get повертає один запис.
func (l *Log) Get(id string) (Job, bool) {
	for _, j := range l.List() {
		if j.ID == id {
			return j, true
		}
	}
	return Job{}, false
}

// Clear прибирає завершені записи.
func (l *Log) Clear() {
	l.mu.Lock()
	kept := []*Job{}
	for _, j := range l.jobs {
		if j.active() {
			kept = append(kept, j)
		}
	}
	l.jobs = kept
	l.saveLocked()
	l.mu.Unlock()
	l.changed()
}

// Report — текст для підтримки (англійською, щоб зрозуміли й автори модпака). Приватні дані прибирає викликач.
func (j Job) Report(env []string, logTail string) string {
	ts := func(ms int64) string { return time.UnixMilli(ms).Format("2006-01-02 15:04:05") }
	var b strings.Builder
	fmt.Fprintf(&b, "Install report: %s\nKind: %s\nResult: %s\nStarted: %s\n", j.Title, j.Kind, j.State, ts(j.StartedAt))
	if j.EndedAt > 0 {
		fmt.Fprintf(&b, "Ended: %s (%s)\n", ts(j.EndedAt), time.Duration(j.EndedAt-j.StartedAt)*time.Millisecond)
	}
	if j.RolledBack {
		b.WriteString("Rolled back: yes\n")
	}
	if j.Error != "" {
		fmt.Fprintf(&b, "Error: %s\n", j.Error)
	}
	if j.File != "" {
		fmt.Fprintf(&b, "Last file: %s\n", j.File)
	}
	if j.FilesTotal > 0 {
		fmt.Fprintf(&b, "Files: %d/%d\n", j.Files, j.FilesTotal)
	}
	if j.BytesTotal > 0 {
		fmt.Fprintf(&b, "Bytes: %d/%d\n", j.Bytes, j.BytesTotal)
	}
	b.WriteString("\n-- Environment --\n" + strings.Join(env, "\n") + "\n\n-- Stages --\n")
	for i, s := range j.Stages {
		end := j.EndedAt
		if i+1 < len(j.Stages) {
			end = j.Stages[i+1].At
		}
		took := ""
		if end >= s.At && end > 0 {
			took = " " + (time.Duration(end-s.At) * time.Millisecond).String()
		}
		fmt.Fprintf(&b, "%s %s%s\n", ts(s.At), s.Name, took)
	}
	if logTail != "" {
		b.WriteString("\n-- Launcher log --\n" + logTail + "\n")
	}
	return b.String()
}
