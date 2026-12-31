package modsource

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/mods"
)

// Candidate — один jar у теці-джерелі та рішення щодо нього.
type Candidate struct {
	FileName string   `json:"fileName"`
	Key      string   `json:"key"`
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name"`
	Version  string   `json:"version,omitempty"`
	Loaders  []string `json:"loaders"`
	Status   string   `json:"status"` // mod, unknown, sources, broken
	Older    bool     `json:"older"`  // у теці є новіший файл цього ж мода
	Use      bool     `json:"use"`
	Size     int64    `json:"size"`
	Icon     string   `json:"icon,omitempty"`
}

// Copyable — чи може цей файл працювати як мод.
func (c Candidate) Copyable() bool {
	return !c.Older && (c.Status == mods.JarMod || c.Status == mods.JarUnknown)
}

// pickKey впізнає мод після зміни версії: назва файлу інша, а ID і лоадер ті самі.
func pickKey(name string, info mods.JarInfo) string {
	if info.ID != "" {
		return strings.ToLower(info.ID + "@" + info.Loader)
	}
	return "file:" + strings.ToLower(name)
}

// Candidates перевіряє всі jar теки. Файл береться, якщо це мод, гравець не зняв його з вибору
// й у теці немає новішого файлу того самого мода. Файли без метаданих беруться лише за вибором гравця.
func Candidates(dir string, skip, extra []string) ([]Candidate, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	off, on := setOf(skip), setOf(extra)
	out := []Candidate{}
	newest := map[string]int{}
	times := []int64{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		info := mods.InspectJar(filepath.Join(dir, e.Name()))
		c := Candidate{
			FileName: e.Name(), Key: pickKey(e.Name(), info), ID: info.ID, Name: info.Name, Version: info.Version,
			Loaders: info.Loaders, Status: info.Status, Size: fi.Size(), Icon: info.Icon,
		}
		if c.Loaders == nil {
			c.Loaders = []string{}
		}
		i := len(out)
		out, times = append(out, c), append(times, fi.ModTime().UnixNano())
		if !c.Copyable() {
			continue
		}
		if j, ok := newest[c.Key]; !ok {
			newest[c.Key] = i
		} else if times[i] > times[j] {
			out[j].Older, newest[c.Key] = true, i
		} else {
			out[i].Older = true
		}
	}
	for i := range out {
		c := &out[i]
		c.Use = c.Copyable() && !off[c.Key] && (c.Status == mods.JarMod || on[c.Key])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := out[i].Copyable(), out[j].Copyable(); a != b {
			return a
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func setOf(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, x := range list {
		out[x] = true
	}
	return out
}

func (s Source) has(fileName string) bool {
	for _, n := range s.Files {
		if strings.EqualFold(n, fileName) {
			return true
		}
	}
	return false
}

// Original — файл, з якого зроблено копію fileName.
func (s Source) Original(fileName string) string {
	if s.Kind == KindFile {
		return s.Path
	}
	return filepath.Join(s.Path, strings.TrimSuffix(fileName, disabledSuffix))
}

// SetPick змінює набір модів із теки. Копії знятих модів прибере наступна синхронізація.
func (s Store) SetPick(id string, skip, extra []string) error {
	return s.change(id, func(x *Source) { x.Skip, x.Extra = skip, extra })
}

func (s Store) change(id string, fn func(*Source)) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	for i := range cfg.Sources {
		if cfg.Sources[i].ID == id {
			fn(&cfg.Sources[i])
			return s.save(cfg)
		}
	}
	return errNoSource
}

// dropPicked знімає з вибору один мод теки й прибирає його копію.
func (s Store) dropPicked(src Source, fileName, modsDir string, live bool) error {
	base := baseName(fileName)
	key := pickKey(base, mods.InspectJar(src.Original(base)))
	if !setOf(src.Skip)[key] {
		src.Skip = append(src.Skip, key)
	}
	files := []string{}
	for _, n := range src.Files {
		if !strings.EqualFold(n, base) {
			files = append(files, n)
		}
	}
	if err := s.dropCopy(modsDir, base, live); err != nil {
		return err
	}
	return s.change(src.ID, func(x *Source) { x.Skip, x.Files = src.Skip, files })
}

func (s Store) dropCopy(modsDir, name string, live bool) error {
	if live {
		return s.Postpone(modsDir, name, PendingRemove)
	}
	return removeCopy(modsDir, name)
}
