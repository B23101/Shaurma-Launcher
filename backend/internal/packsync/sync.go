package packsync

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/minecraft"
)

const (
	commandsFile  = "command_history.txt"
	commandsLimit = 50
	hotbarFile    = "hotbar.nbt"
	allLines      = "lines"
	maxFileSize   = 2 << 30
)

// local — що є у збірці зараз. Виду немає в мапі — у збірці його ще не створено, тож висновків про видалення не робимо.
type local struct {
	data  map[string]values
	paths map[string]string // хеш → файл, звідки його можна взяти
	order []string
}

func serverKey(ip string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(ip)), ":25565")
}

func hotbarFamily(mc string) string {
	if atLeast(mc, 1, 20, 5) {
		return "components"
	}
	return "legacy"
}

func (s *Store) readLocal(p Pack, g Group, b *packBase) (local, error) {
	l := local{data: map[string]values{}, paths: map[string]string{}}
	if g.has(KindOptions) || g.has(KindKeys) {
		opts, keys, err := readOptions(p)
		if err != nil {
			return l, err
		}
		if opts != nil && g.has(KindOptions) {
			l.data[KindOptions] = opts
		}
		if keys != nil && g.has(KindKeys) {
			l.data[KindKeys] = keys
		}
	}
	if g.has(KindServers) {
		list, err := minecraft.ReadServersDat(filepath.Join(p.GameDir, "servers.dat"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return l, err
		}
		if err == nil {
			v := values{}
			for _, e := range list {
				if e.Hidden {
					continue // тимчасові записи «швидкого підключення»
				}
				e.Icon = ""
				raw, _ := json.Marshal(e)
				k := serverKey(e.IP)
				if _, dup := v[k]; !dup {
					v[k] = string(raw)
					l.order = append(l.order, k)
				}
			}
			l.data[KindServers] = v
		}
	}
	if g.has(KindCommands) {
		if raw, err := os.ReadFile(filepath.Join(p.GameDir, commandsFile)); err == nil {
			l.data[KindCommands] = values{allLines: strings.Join(lines(string(raw)), "\n")}
		}
	}
	if p.SettingsOnly {
		return l, nil
	}
	file := func(kind, key, rel string) error {
		full := filepath.Join(p.GameDir, filepath.FromSlash(rel))
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFileSize {
			return nil
		}
		st, ok := b.Stamps[rel]
		if !ok || st.Size != fi.Size() || st.Mod != fi.ModTime().UnixNano() {
			h, err := hashFile(full)
			if err != nil {
				return err
			}
			st = stamp{h, fi.Size(), fi.ModTime().UnixNano()}
			b.Stamps[rel] = st
		}
		if l.data[kind] == nil {
			l.data[kind] = values{}
		}
		l.data[kind][key] = st.Hash
		l.paths[st.Hash] = full
		return nil
	}
	for kind, exts := range fileKinds {
		if !g.has(kind) {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.GameDir, kind))
		if err != nil {
			continue
		}
		l.data[kind] = values{}
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			for _, x := range exts {
				if ext == x && !e.IsDir() {
					if err := file(kind, e.Name(), kind+"/"+e.Name()); err != nil {
						return l, err
					}
				}
			}
		}
	}
	if g.has(KindHotbars) {
		if err := file(KindHotbars, hotbarFamily(p.MC), hotbarFile); err != nil {
			return l, err
		}
	}
	if g.has(KindConfigs) {
		for _, c := range g.Configs {
			if err := file(KindConfigs, c, c); err != nil {
				return l, err
			}
		}
	}
	return l, nil
}

func lines(s string) []string {
	var out []string
	for _, x := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

// mergeCommands дописує до спільної історії нові команди збірки, без повторів.
func mergeCommands(shared, own string) string {
	mine := map[string]bool{}
	for _, x := range lines(own) {
		mine[x] = true
	}
	var out []string
	for _, x := range lines(shared) {
		if !mine[x] {
			out = append(out, x)
		}
	}
	out = append(out, lines(own)...)
	if len(out) > commandsLimit {
		out = out[len(out)-commandsLimit:]
	}
	return strings.Join(out, "\n")
}

// deletable — види, у яких зникнення запису означає, що гравець його видалив.
func deletable(kind string) bool {
	_, files := fileKinds[kind]
	return files || kind == KindServers
}

// push переносить у спільний стан те, що змінилося у збірці від минулої синхронізації.
func push(g Group, st *groupState, b packBase, known bool, l local) []Change {
	var ch []Change
	for _, kind := range Kinds {
		cur, present := l.data[kind]
		if !g.has(kind) || !present {
			continue
		}
		shared := st.Data[kind]
		if shared == nil {
			shared = values{}
			st.Data[kind] = shared
		}
		base, hadBase := b.Data[kind]
		if kind == KindCommands {
			if cur[allLines] != base[allLines] {
				if m := mergeCommands(shared[allLines], cur[allLines]); m != shared[allLines] {
					shared[allLines] = m
					ch = append(ch, Change{kind, "", "change"})
				}
			}
			continue
		}
		for k, v := range cur {
			old, was := base[k]
			if hadBase && was && old == v {
				continue
			}
			sv, inShared := shared[k]
			if sv == v && inShared {
				continue
			}
			// Збірка щойно приєдналася: спільне важливіше, з неї беремо лише те, чого в групі ще немає.
			if (!known || !hadBase) && inShared {
				continue
			}
			shared[k] = v
			act := "add"
			if inShared {
				act = "change"
			}
			ch = append(ch, Change{kind, k, act})
		}
		if !hadBase || !deletable(kind) {
			continue
		}
		var gone []string
		for k := range base {
			if _, still := cur[k]; !still {
				if _, inShared := shared[k]; inShared {
					gone = append(gone, k)
				}
			}
		}
		// Зникло майже все одразу — теку очистили чи збірку перевстановили. Це не привід стирати файли в інших збірках.
		if len(gone) > 2 && len(gone)*2 > len(base) {
			continue
		}
		for _, k := range gone {
			delete(shared, k)
			ch = append(ch, Change{kind, k, "remove"})
		}
	}
	if order, ok := mergeOrder(st.Order, l.order, st.Data[KindServers]); ok {
		st.Order = order
	}
	return ch
}

func mergeOrder(shared, own []string, have values) ([]string, bool) {
	if have == nil {
		return nil, false
	}
	seen := map[string]bool{}
	var out []string
	for _, k := range append(append([]string{}, shared...), own...) {
		if _, ok := have[k]; ok && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out, true
}

// Result — що змінилося під час синхронізації.
type Result struct {
	Group   string   // назва групи; порожньо — збірка не в групі
	Shared  []Change // що збірка додала у спільне
	Applied int      // скільки записів змінено у збірці
}

// Capture переносить зміни збірки у спільний стан (після виходу з гри).
func (s *Store) Capture(p Pack) (Result, error) { return s.run(p, false) }

// Sync переносить зміни збірки у спільний стан і застосовує спільне до збірки (перед запуском гри).
func (s *Store) Sync(p Pack) (Result, error) { return s.run(p, true) }

func (s *Store) run(p Pack, apply bool) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groupOf(p.ID)
	if !ok || len(g.Kinds) == 0 {
		return Result{}, nil
	}
	b, known := s.base(p.ID, g.ID)
	l, err := s.readLocal(p, g, &b)
	if err != nil {
		return Result{}, err
	}
	before := s.state(g.ID)
	after := before.clone()
	res := Result{Group: g.Name, Shared: push(g, &after, b, known, l)}
	// Файли спершу лягають у сховище, і лише потім стан починає на них посилатися.
	for _, kind := range Kinds {
		if !isFile(kind) {
			continue
		}
		_, link := fileKinds[kind]
		for _, h := range after.Data[kind] {
			if src := l.paths[h]; src != "" {
				if err := s.putBlob(src, h, link); err != nil {
					return res, err
				}
			}
		}
	}
	if len(res.Shared) > 0 {
		if err := s.record(g.ID, before, after, p, false, res.Shared); err != nil {
			return res, err
		}
	}
	if !apply {
		// Базу оновлюємо лише для того, що вже спільне: решту застосує наступний запуск.
		for kind, cur := range l.data {
			if b.Data[kind] == nil {
				if !known {
					continue
				}
				b.Data[kind] = values{}
			}
			for k, v := range cur {
				if after.Data[kind][k] == v {
					b.Data[kind][k] = v
				}
			}
			for k := range b.Data[kind] {
				if _, still := cur[k]; !still {
					if _, inShared := after.Data[kind][k]; !inShared {
						delete(b.Data[kind], k)
					}
				}
			}
		}
		return res, s.saveBase(p.ID, b)
	}
	res.Applied, err = s.pull(p, g, after, &b, l)
	if serr := s.saveBase(p.ID, b); err == nil {
		err = serr
	}
	return res, err
}

func (s *Store) saveBase(pack string, b packBase) error {
	return atomicfile.WriteJSONAtomic(s.basePath(pack), b)
}

func isFile(kind string) bool {
	_, ok := fileKinds[kind]
	return ok || kind == KindHotbars || kind == KindConfigs
}

// pull застосовує спільний стан до збірки й оновлює її базу.
func (s *Store) pull(p Pack, g Group, st groupState, b *packBase, l local) (int, error) {
	applied := 0
	next := map[string]values{}
	defer func() { b.Data = next }()
	keep := func(kind string) { // не вдалося застосувати — база лишається старою, спробуємо знову
		if b.Data[kind] != nil {
			next[kind] = b.Data[kind]
		}
	}

	if g.has(KindOptions) || g.has(KindKeys) {
		var opts, keys values
		if g.has(KindOptions) {
			opts = st.Data[KindOptions]
		}
		if g.has(KindKeys) {
			keys = st.Data[KindKeys]
		}
		changed, err := writeOptions(p, opts, keys)
		if err != nil {
			keep(KindOptions)
			keep(KindKeys)
			return applied, err
		}
		if changed {
			applied++
		}
		// База — те, що справді записано у файлі: значення, яких версія не розуміє, не вважатимуться зміною гравця.
		o, k, err := readOptions(p)
		if err == nil && o != nil {
			if g.has(KindOptions) {
				next[KindOptions] = o
			}
			if g.has(KindKeys) {
				next[KindKeys] = k
			}
		}
	}
	if g.has(KindServers) {
		changed, err := applyServers(p, st, b.Data[KindServers])
		if err != nil {
			keep(KindServers)
			return applied, err
		}
		if changed {
			applied++
		}
		next[KindServers] = copyOf(st.Data[KindServers])
	}
	if g.has(KindCommands) {
		if want := st.Data[KindCommands][allLines]; want != "" {
			if l.data[KindCommands][allLines] != want {
				if err := atomicfile.WriteFile(filepath.Join(p.GameDir, commandsFile), []byte(want+"\n"), 0o644); err != nil {
					keep(KindCommands)
					return applied, err
				}
				applied++
			}
			next[KindCommands] = values{allLines: want}
		}
	}
	if p.SettingsOnly {
		return applied, nil
	}
	var first error
	for _, kind := range Kinds {
		if !g.has(kind) || !isFile(kind) {
			continue
		}
		n, base, err := s.pullFiles(p, g, kind, st.Data[kind], b, l)
		applied += n
		next[kind] = base
		if err != nil && first == nil {
			first = err
		}
	}
	return applied, first
}

func copyOf(v values) values {
	out := values{}
	for k, x := range v {
		out[k] = x
	}
	return out
}

func relOf(kind, key string) string {
	switch kind {
	case KindHotbars:
		return hotbarFile
	case KindConfigs:
		return key
	}
	return kind + "/" + key
}

func (s *Store) pullFiles(p Pack, g Group, kind string, want values, b *packBase, l local) (int, values, error) {
	base := values{}
	n := 0
	var first error
	cur := l.data[kind]
	_, link := fileKinds[kind]
	for key, h := range want {
		switch kind {
		case KindHotbars:
			if key != hotbarFamily(p.MC) {
				continue
			}
		case KindConfigs:
			// Налаштування мода потрібні лише там, де цей мод уже створив свій файл.
			if !contains(g.Configs, key) || cur[key] == "" {
				continue
			}
		default:
			if filepath.Base(key) != key || key == "" {
				continue
			}
		}
		if cur[key] != h {
			rel := relOf(kind, key)
			if err := s.takeBlob(h, filepath.Join(p.GameDir, filepath.FromSlash(rel)), link); err != nil {
				if first == nil {
					first = err
				}
				if old, ok := b.Data[kind][key]; ok {
					base[key] = old
				}
				continue
			}
			delete(b.Stamps, rel)
			n++
		}
		base[key] = h
	}
	if deletable(kind) {
		for key, h := range cur {
			if _, inShared := want[key]; inShared || b.Data[kind][key] != h {
				continue // спільне або власний файл збірки, якого ми не ставили
			}
			rel := relOf(kind, key)
			full := filepath.Join(p.GameDir, filepath.FromSlash(rel))
			// Копія лишається у сховищі, тож видалене можна повернути через історію.
			if err := s.putBlob(full, h, link); err != nil {
				continue
			}
			if os.Remove(full) == nil {
				delete(b.Stamps, rel)
				n++
			}
		}
	}
	return n, base, first
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Store) takeBlob(hash, dst string, link bool) error {
	src := s.blobPath(hash)
	got, err := hashFile(src)
	if err != nil {
		return err
	}
	if got != hash {
		_ = os.Remove(src)
		return errors.New("файл у спільному сховищі пошкоджено")
	}
	return placeFile(src, dst, link)
}

// applyServers вносить спільні сервери в servers.dat, не чіпаючи іконок, прихованих записів і власних серверів збірки.
func applyServers(p Pack, st groupState, base values) (bool, error) {
	path := filepath.Join(p.GameDir, "servers.dat")
	list, err := minecraft.ReadServersDat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	want := st.Data[KindServers]
	have := map[string]minecraft.ServerEntry{}
	var hidden, own []minecraft.ServerEntry
	for _, e := range list {
		k := serverKey(e.IP)
		if e.Hidden {
			hidden = append(hidden, e)
			continue
		}
		if _, shared := want[k]; !shared {
			if _, was := base[k]; !was {
				own = append(own, e)
			}
			continue
		}
		if _, dup := have[k]; !dup {
			have[k] = e
		}
	}
	order := append([]string{}, st.Order...)
	var rest []string
	for k := range want {
		if !contains(order, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	var out []minecraft.ServerEntry
	for _, k := range append(order, rest...) {
		raw, ok := want[k]
		if !ok {
			continue
		}
		var e minecraft.ServerEntry
		if json.Unmarshal([]byte(raw), &e) != nil || e.IP == "" {
			continue
		}
		e.Icon = have[k].Icon
		out = append(out, e)
	}
	out = append(append(out, own...), hidden...)
	if len(out) == len(list) {
		same := true
		for i := range out {
			if out[i] != list[i] {
				same = false
				break
			}
		}
		if same {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, minecraft.WriteServersDat(path, out)
}

// ConfigCandidates — файли налаштувань модів, які є щонайменше у двох збірках.
func ConfigCandidates(gameDirs []string) []string {
	count := map[string]int{}
	for _, dir := range gameDirs {
		root := filepath.Join(dir, "config")
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, rerr := filepath.Rel(dir, path)
			if rerr != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Count(filepath.ToSlash(rel), "/") >= 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if c, ok := CleanConfigPath(rel); ok && c != "config/shaurma-mod-groups.json" {
				count[c]++
			}
			return nil
		})
	}
	out := []string{}
	for c, n := range count {
		if n >= 2 {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}
