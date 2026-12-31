package worldbackup

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Trigger — подія, яка може запустити копію.
type Trigger int

const (
	TriggerExit Trigger = iota
	TriggerStart
	TriggerInterval
)

// Target — власник світів (збірка чи сервер).
type Target struct {
	Root     string // тека, в якій лежать світи
	Settings string // тека з .shaurma/world-backups.json
	Owner    string // назва теки власника всередині типової теки копій
	Legacy   string // стара тека копій: лишається видимою; типова, коли Base порожній
	Base     string // типова тека копій із налаштувань лаунчера
	Device   string
	// Fallback — налаштування світу, для якого ще нічого не збережено.
	Fallback func(world string) Config
}

var locks sync.Map

// Lock серіалізує операції з копіями одного світу.
func (t Target) Lock(world string) func() {
	v, _ := locks.LoadOrStore(filepath.Join(t.Root, world), &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// Config — чинні налаштування світу.
func (t Target) Config(world string) Config {
	if f, err := Load(t.Settings); err == nil {
		if c, ok := f.Worlds[world]; ok {
			return c
		}
	}
	if t.Fallback != nil {
		return t.Fallback(world)
	}
	return Default()
}

// Save зберігає налаштування світу; UsedDirs і AutoTimes не втрачаються.
func (t Target) Save(world string, c Config) error {
	old := t.Config(world)
	c.UsedDirs, c.AutoTimes = old.UsedDirs, old.AutoTimes
	return SetWorld(t.Settings, world, c)
}

// Dir — куди зараз лягають нові копії світу.
func (t Target) Dir(world string, c Config) string {
	base := c.Dir
	if base == "" {
		base = t.Base
	}
	if base == "" {
		return t.Legacy
	}
	return TargetDir(base, t.Owner, world)
}

// Dirs — усі теки, де можуть лежати копії світу.
func (t Target) Dirs(world string) []string {
	c := t.Config(world)
	out := []string{t.Dir(world, c)}
	if t.Legacy != "" {
		out = append(out, t.Legacy)
	}
	return append(out, c.UsedDirs...)
}

// List — копії світу.
func (t Target) List(world string) []Info {
	return List(world, t.Dirs(world)...)
}

// Backup робить копію світу в чинну теку.
func (t Target) Backup(world, kind string, progress func(done, total int)) (Info, error) {
	if err := CheckName(world); err != nil {
		return Info{}, err
	}
	defer t.Lock(world)()
	c := t.Config(world)
	dir := t.Dir(world, c)
	if dir != t.Legacy {
		base := c.Dir
		if base == "" {
			base = t.Base
		}
		if err := Probe(base); err != nil {
			return Info{}, err
		}
	}
	info, err := Create(t.Root, world, dir, kind, t.Device, progress)
	if err != nil {
		return Info{}, err
	}
	changed := false
	if dir != t.Legacy && !slices.Contains(c.UsedDirs, dir) {
		c.UsedDirs = append(c.UsedDirs, dir)
		changed = true
	}
	if kind == KindAuto {
		dayAgo := info.Created.Add(-24 * time.Hour)
		c.AutoTimes = slices.DeleteFunc(c.AutoTimes, func(at time.Time) bool { return at.Before(dayAgo) })
		c.AutoTimes = append(c.AutoTimes, info.Created)
		changed = true
	}
	if changed {
		_ = SetWorld(t.Settings, world, c)
	}
	if kind == KindAuto {
		Prune(world, c, t.Dirs(world)...)
	}
	return info, nil
}

// Wants — чи треба робити автокопію світу за цією подією.
func (t Target) Wants(world string, trigger Trigger) bool {
	c := t.Config(world)
	if !c.Enabled {
		return false
	}
	switch trigger {
	case TriggerExit:
		if !c.OnExit {
			return false
		}
	case TriggerStart:
		if !c.OnStart {
			return false
		}
	case TriggerInterval:
		if c.IntervalMin <= 0 {
			return false
		}
	}
	// «Раз на добу» обмежує всі автокопії, а не лише копії за таймером.
	if c.IntervalMin >= dayMinutes && time.Since(t.LastAuto(world)) < 24*time.Hour {
		return false
	}
	return c.MaxPerDay <= 0 || t.autoToday(world, c) < c.MaxPerDay
}

const dayMinutes = 24 * 60

// LastAuto — час найновішої автокопії світу; нульовий, якщо її не було.
func (t Target) LastAuto(world string) time.Time {
	var last time.Time
	for _, at := range t.Config(world).AutoTimes {
		if at.After(last) {
			last = at
		}
	}
	for _, b := range t.List(world) {
		if b.Kind == KindAuto && b.Created.After(last) {
			last = b.Created
		}
	}
	return last
}

// autoToday — скільки копій зроблено сьогодні: за файлами або за записаним часом, що більше.
func (t Target) autoToday(world string, c Config) int {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	n := 0
	for _, at := range c.AutoTimes {
		if !at.Before(day) {
			n++
		}
	}
	return max(n, CreatedToday(world, t.Dirs(world)...))
}

// Restore відновлює копію. asNew != "" — поруч під цією назвою; інакше замість світу, з копією
// «перед відновленням», ID якої повертається для скасування.
func (t Target) Restore(world, id, asNew string) (preID, newName string, err error) {
	if err := CheckName(world); err != nil {
		return "", "", err
	}
	defer t.Lock(world)()
	b, err := Find(id, t.Dirs(world)...)
	if err != nil || b.World != world {
		return "", "", fmt.Errorf("копію не знайдено")
	}
	if asNew != "" {
		newName, err = RestoreAsNew(t.Root, world, asNew, b.Path)
		return "", newName, err
	}
	preDir := t.Dir(world, t.Config(world))
	if err := os.MkdirAll(preDir, 0o755); err != nil {
		preDir = t.Legacy
	}
	preID, err = Restore(t.Root, world, b.Path, preDir, t.Device)
	return preID, "", err
}

// Delete видаляє копію світу.
func (t Target) Delete(world, id string) error {
	defer t.Lock(world)()
	b, err := Find(id, t.Dirs(world)...)
	if err != nil || b.World != world {
		return fmt.Errorf("копію не знайдено")
	}
	return Delete(b)
}

// Move переносить усі наявні копії світу в чинну теку.
func (t Target) Move(world string) (int, error) {
	defer t.Lock(world)()
	c := t.Config(world)
	to := t.Dir(world, c)
	moved := 0
	for _, from := range t.Dirs(world) {
		if from == "" || filepath.Clean(from) == filepath.Clean(to) {
			continue
		}
		n, err := MoveAll(world, from, to)
		moved += n
		if err != nil {
			return moved, err
		}
	}
	c.UsedDirs = []string{to}
	return moved, SetWorld(t.Settings, world, c)
}
