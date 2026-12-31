// Package worldbackup — резервні копії окремих світів збірок і серверів: власні налаштування на кожен світ,
// тека на будь-якому диску, відновлення поверх або поруч.
package worldbackup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Config — налаштування копій одного світу.
type Config struct {
	Enabled     bool   `json:"enabled"`
	OnExit      bool   `json:"onExit"`      // після виходу з гри / зупинки сервера
	OnStart     bool   `json:"onStart"`     // перед запуском
	IntervalMin int    `json:"intervalMin"` // лише сервер, поки працює; 0 — вимкнено
	KeepCount   int    `json:"keepCount"`
	KeepDays    int    `json:"keepDays"`
	MaxPerDay   int    `json:"maxPerDay"`
	Dir         string `json:"dir,omitempty"` // своя тека; "" — типова
	Cloud       bool   `json:"cloud,omitempty"`
	// CloudOnly — після вдалої відправки локальна копія прибирається (діє разом із Cloud).
	CloudOnly bool `json:"cloudOnly,omitempty"`
	// CloudPurge — зайві копії в хмарі видаляються назавжди, а не в кошик Диска.
	CloudPurge bool `json:"cloudPurge,omitempty"`
	// UsedDirs — теки, куди вже лягали копії: після зміни місця старі копії лишаються видимими.
	UsedDirs []string `json:"usedDirs,omitempty"`
	// AutoTimes — час автокопій за останню добу. Ліміти рахуються за ним і тоді, коли самих файлів на ПК немає.
	AutoTimes []time.Time `json:"autoTimes,omitempty"`
}

// Default — налаштування нового світу (увімкнення — окремо).
func Default() Config {
	return Config{OnExit: true, KeepCount: 10, KeepDays: 30}
}

// Clean прибирає від'ємні значення й пробіли.
func (c Config) Clean() Config {
	for _, p := range []*int{&c.IntervalMin, &c.KeepCount, &c.KeepDays, &c.MaxPerDay} {
		if *p < 0 {
			*p = 0
		}
	}
	c.Dir = strings.TrimSpace(c.Dir)
	return c
}

// File — вміст world-backups.json: ключ — назва теки світу.
type File struct {
	V      int               `json:"v"`
	Worlds map[string]Config `json:"worlds"`
}

var fileMu sync.Mutex

// ConfigPath — <root>/.shaurma/world-backups.json (root — тека сервера або .minecraft збірки).
func ConfigPath(root string) string {
	return filepath.Join(root, ".shaurma", "world-backups.json")
}

// Load читає налаштування. Відсутній файл — порожня карта.
func Load(root string) (File, error) {
	fileMu.Lock()
	defer fileMu.Unlock()
	return load(root)
}

func load(root string) (File, error) {
	f := File{V: 1, Worlds: map[string]Config{}}
	data, err := os.ReadFile(ConfigPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return File{V: 1, Worlds: map[string]Config{}}, err
	}
	if f.Worlds == nil {
		f.Worlds = map[string]Config{}
	}
	return f, nil
}

// SetWorld зберігає налаштування одного світу.
func SetWorld(root, world string, c Config) error {
	if err := CheckName(world); err != nil {
		return err
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	f, err := load(root)
	if err != nil {
		return err
	}
	c = c.Clean()
	if c.UsedDirs == nil {
		c.UsedDirs = f.Worlds[world].UsedDirs
	}
	f.Worlds[world] = c
	if err := os.MkdirAll(filepath.Dir(ConfigPath(root)), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteJSONAtomic(ConfigPath(root), f)
}
