package worldbackup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/safedel"
	shsync "shaurma-launcher-backend/internal/sync"
	"shaurma-launcher-backend/internal/worldparts"
)

// Kind — чим є копія.
const (
	KindManual     = "manual"
	KindAuto       = "auto"
	KindPreRestore = "pre-restore"
	KindImported   = "imported"
)

// Info — одна копія.
type Info struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	SizeMB    float64   `json:"sizeMB"`
	Created   time.Time `json:"created"`
	World     string    `json:"world"`
	Files     int       `json:"files,omitempty"`
	Auto      bool      `json:"auto,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Device    string    `json:"device,omitempty"`
	Path      string    `json:"path"`
	CreatedBy string    `json:"createdBy,omitempty"`
}

// Preview — що всередині копії.
type Preview struct {
	LevelName  string `json:"levelName,omitempty"`
	LastPlayed int64  `json:"lastPlayed,omitempty"` // unix мс
	Icon       string `json:"icon,omitempty"`       // data URL
	Files      int    `json:"files"`
	Bytes      int64  `json:"bytes"`
}

// Meta — супутній <id>.meta.json.
type Meta struct {
	Files  int    `json:"files"`
	Auto   bool   `json:"auto"`
	Kind   string `json:"kind,omitempty"`
	World  string `json:"world,omitempty"`
	Device string `json:"device,omitempty"`
}

// ErrDirUnavailable — вибрана тека копій недоступна (наприклад, від'єднано диск).
var ErrDirUnavailable = errors.New("диск з копіями недоступний")

var reDateSuffix = regexp.MustCompile(`-(\d{8})-(\d{6})(?:-\d+)?$`)

// CheckName — назва світу є звичайним іменем теки.
func CheckName(world string) error {
	if world == "" || world == "." || world == ".." || strings.ContainsAny(world, `/\:`) || filepath.Base(world) != world {
		return fmt.Errorf("некоректна назва світу")
	}
	return nil
}

var reUnsafeSegment = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// SafeSegment — назва збірки, сервера чи світу як ім'я теки.
func SafeSegment(s string) string {
	s = strings.Trim(reUnsafeSegment.ReplaceAllString(s, "_"), " .")
	if s == "" {
		return "_"
	}
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimRight(string(r[:80]), " .")
	}
	return s
}

// TargetDir — <base>/Shaurma Backups/<власник>/<світ>.
func TargetDir(base, owner, world string) string {
	return filepath.Join(base, "Shaurma Backups", SafeSegment(owner), SafeSegment(world))
}

// Probe перевіряє, що в теку можна писати. create=false не створює неіснуючий корінь диска.
func Probe(base string) error {
	if !filepath.IsAbs(base) {
		return fmt.Errorf("потрібна повна адреса теки")
	}
	if vol := filepath.VolumeName(base); vol != "" {
		if _, err := os.Stat(vol + string(filepath.Separator)); err != nil {
			return ErrDirUnavailable
		}
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return ErrDirUnavailable
	}
	f, err := os.CreateTemp(base, ".shaurma-probe-*")
	if err != nil {
		return ErrDirUnavailable
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

type entry struct{ path, rel string }

func collect(worldDir string) ([]entry, int64, error) {
	var out []entry
	var total int64
	base := filepath.Dir(worldDir)
	err := filepath.WalkDir(worldDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() || d.Name() == "session.lock" {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		out = append(out, entry{path: path, rel: filepath.ToSlash(rel)})
		return nil
	})
	return out, total, err
}

// Create пакує <worldsRoot>/<world> у zip у теці dir. Незавершений архів не лишається.
func Create(worldsRoot, world, dir, kind, device string, progress func(done, total int)) (Info, error) {
	if err := CheckName(world); err != nil {
		return Info{}, err
	}
	worldDir, err := shsync.SafeJoin(worldsRoot, world)
	if err != nil {
		return Info{}, err
	}
	if st, err := os.Stat(worldDir); err != nil || !st.IsDir() {
		return Info{}, fmt.Errorf("світ %s не знайдено", world)
	}
	entries, _, err := collect(worldDir)
	if err != nil {
		return Info{}, err
	}
	// Незер і Край Paper лежать у сусідніх теках: копія без них була б неповною.
	for _, part := range worldparts.Companions(worldsRoot, world) {
		more, _, err := collect(filepath.Join(worldsRoot, part))
		if err != nil {
			return Info{}, err
		}
		entries = append(entries, more...)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Info{}, fmt.Errorf("%w: %v", ErrDirUnavailable, err)
	}
	stamp := time.Now().Format("20060102-150405")
	prefix := world
	switch kind {
	case KindPreRestore:
		prefix += "-pre-restore"
	case KindImported:
		prefix += "-imported"
	}
	id := prefix + "-" + stamp
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, id+".zip")); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = prefix + "-" + stamp + "-" + strconv.Itoa(i)
	}
	final := filepath.Join(dir, id+".zip")
	tmp := final + ".part"
	if err := writeZip(tmp, entries, progress); err != nil {
		_ = os.Remove(tmp)
		return Info{}, err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return Info{}, err
	}
	meta := Meta{Files: len(entries), Auto: kind == KindAuto, Kind: kind, World: world, Device: device}
	if data, err := json.Marshal(meta); err == nil {
		_ = os.WriteFile(filepath.Join(dir, id+".meta.json"), data, 0o644)
	}
	info, err := os.Stat(final)
	if err != nil {
		return Info{}, err
	}
	return Info{ID: id, Name: id + ".zip", SizeMB: float64(info.Size()) / (1 << 20), Created: info.ModTime(),
		World: world, Files: len(entries), Auto: meta.Auto, Kind: kind, Device: device, Path: final}, nil
}

func writeZip(dest string, entries []entry, progress func(done, total int)) (err error) {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	defer func() {
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	if progress != nil {
		progress(0, len(entries))
	}
	for i, e := range entries {
		src, oerr := os.Open(e.path)
		if oerr != nil {
			// Файл зник між обходом і читанням — це нормально для живого сервера.
			if errors.Is(oerr, os.ErrNotExist) {
				continue
			}
			return oerr
		}
		fw, cerr := w.Create(e.rel)
		if cerr == nil {
			_, cerr = io.Copy(fw, src)
		}
		_ = src.Close()
		if cerr != nil {
			return cerr
		}
		if progress != nil {
			progress(i+1, len(entries))
		}
	}
	return nil
}

// WorldOf — світ, якому належить копія.
func WorldOf(id, fallback string) string {
	loc := reDateSuffix.FindStringIndex(id)
	if loc == nil || loc[0] == 0 {
		return fallback
	}
	head := strings.TrimSuffix(strings.TrimSuffix(id[:loc[0]], "-pre-restore"), "-imported")
	if head == "" {
		return fallback
	}
	return head
}

// List — копії світу з усіх тек (нові першими). Неіснуючі теки пропускаються.
func List(world string, dirs ...string) []Info {
	var out []Info
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" || seen[filepath.Clean(dir)] {
			continue
		}
		seen[filepath.Clean(dir)] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
				continue
			}
			id := strings.TrimSuffix(e.Name(), ".zip")
			var meta Meta
			if data, err := os.ReadFile(filepath.Join(dir, id+".meta.json")); err == nil {
				_ = json.Unmarshal(data, &meta)
			}
			owner := meta.World
			if owner == "" {
				owner = WorldOf(id, "")
			}
			if world != "" && owner != world && !(owner == "" && strings.HasPrefix(id, world+"-")) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			kind := meta.Kind
			if kind == "" {
				switch {
				case strings.Contains(id, "-pre-restore-"):
					kind = KindPreRestore
				case strings.Contains(id, "-imported-"):
					kind = KindImported
				case meta.Auto:
					kind = KindAuto
				default:
					kind = KindManual
				}
			}
			out = append(out, Info{ID: id, Name: e.Name(), SizeMB: float64(info.Size()) / (1 << 20), Created: info.ModTime(),
				World: owner, Files: meta.Files, Auto: meta.Auto, Kind: kind, Device: meta.Device, Path: filepath.Join(dir, e.Name())})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// Find — копія за ID серед тек.
func Find(id string, dirs ...string) (Info, error) {
	for _, b := range List("", dirs...) {
		if b.ID == id {
			return b, nil
		}
	}
	return Info{}, fmt.Errorf("копію не знайдено")
}

// Delete видаляє копію з метафайлом.
func Delete(b Info) error {
	if err := os.Remove(b.Path); err != nil {
		return err
	}
	_ = os.Remove(strings.TrimSuffix(b.Path, ".zip") + ".meta.json")
	return nil
}

// Prune — обрізання за KeepCount/KeepDays. Копії «перед відновленням» та імпортовані не чіпаються;
// найсвіжіша копія лишається завжди.
func Prune(world string, c Config, dirs ...string) int {
	if c.KeepCount <= 0 && c.KeepDays <= 0 {
		return 0
	}
	var cutoff time.Time
	if c.KeepDays > 0 {
		cutoff = time.Now().AddDate(0, 0, -c.KeepDays)
	}
	n, removed := 0, 0
	for _, b := range List(world, dirs...) {
		if b.Kind == KindPreRestore || b.Kind == KindImported {
			continue
		}
		n++
		if n == 1 {
			continue
		}
		if (c.KeepCount > 0 && n > c.KeepCount) || (!cutoff.IsZero() && b.Created.Before(cutoff)) {
			if Delete(b) == nil {
				removed++
			}
		}
	}
	return removed
}

// CreatedToday — скільки копій світу вже зроблено сьогодні.
func CreatedToday(world string, dirs ...string) int {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	n := 0
	for _, b := range List(world, dirs...) {
		if !b.Created.Before(day) && b.Kind != KindPreRestore && b.Kind != KindImported {
			n++
		}
	}
	return n
}

// Unzip розпаковує архів у destDir з перевіркою шляхів.
func Unzip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		if _, err := shsync.SafeJoin(destDir, strings.TrimSuffix(f.Name, "/")); err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("backup symlink: %s", f.Name)
		}
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range r.File {
		rel := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(rel, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			return err
		}
		if err := unzipOne(root, rel, f); err != nil {
			return err
		}
	}
	return nil
}

func unzipOne(root *os.Root, rel string, f *zip.File) error {
	out, err := root.OpenFile(rel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		_ = out.Close()
		return err
	}
	_, err = io.Copy(out, rc)
	_ = rc.Close()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// Restore замінює <worldsRoot>/<world> вмістом копії. Якщо світ уже є, спершу робиться копія «перед
// відновленням» у preDir; її ID повертається, щоб дію можна було скасувати.
func Restore(worldsRoot, world, zipPath, preDir, device string) (string, error) {
	return restore(worldsRoot, world, zipPath, preDir, device)
}

// RestoreAsNew кладе копію поруч під назвою newName; наявні світи не чіпає.
func RestoreAsNew(worldsRoot, world, newName, zipPath string) (string, error) {
	if err := CheckName(world); err != nil {
		return "", err
	}
	free := func(name string) bool {
		names := []string{name}
		for _, p := range worldparts.Parts {
			names = append(names, name+p.Suffix)
		}
		for _, n := range names {
			if _, err := os.Lstat(filepath.Join(worldsRoot, n)); !errors.Is(err, os.ErrNotExist) {
				return false
			}
		}
		return true
	}
	name := SafeSegment(newName)
	for i := 2; !free(name); i++ {
		name = SafeSegment(newName) + " " + strconv.Itoa(i)
	}
	staged, parts, err := stage(worldsRoot, world, zipPath)
	if staged != "" {
		defer func() { _ = safedel.RemoveAll(staged) }()
	}
	if err != nil {
		return "", err
	}
	return name, swapIn(staged, worldsRoot, parts, func(part string) string { return name + strings.TrimPrefix(part, world) })
}

// stage розпаковує копію в тимчасову теку поруч зі світами й перевіряє, що в ній рівно один світ
// (разом із супутніми теками Paper). parts — назви тек, сам світ першим.
func stage(worldsRoot, world, zipPath string) (staged string, parts []string, err error) {
	if err := os.MkdirAll(worldsRoot, 0o755); err != nil {
		return "", nil, err
	}
	staged, err = os.MkdirTemp(worldsRoot, ".shaurma-restore-")
	if err != nil {
		return "", nil, err
	}
	if err := Unzip(zipPath, staged); err != nil {
		return staged, nil, fmt.Errorf("розпакування: %w", err)
	}
	entries, err := os.ReadDir(staged)
	if err != nil {
		return staged, nil, err
	}
	found := false
	for _, e := range entries {
		if e.IsDir() && e.Name() == world {
			found = true
			continue
		}
		if _, ok := worldparts.Belongs(world, e.Name()); !ok || !e.IsDir() {
			return staged, nil, fmt.Errorf("копія має містити лише світ %s", world)
		}
		parts = append(parts, e.Name())
	}
	if !found {
		return staged, nil, fmt.Errorf("копія має містити лише світ %s", world)
	}
	return staged, append([]string{world}, parts...), nil
}

// errKept — попередні файли лишились у тимчасовій теці: її не можна видаляти.
type errKept struct{ error }

// swapIn ставить розпаковані теки на місце. Наявні відкладаються в staged/.previous; збій повертає все як було.
func swapIn(staged, worldsRoot string, parts []string, target func(part string) string) error {
	previous := filepath.Join(staged, ".previous")
	if err := os.MkdirAll(previous, 0o755); err != nil {
		return err
	}
	type move struct{ from, to string }
	var done []move
	rename := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		done = append(done, move{from, to})
		return nil
	}
	fail := func(err error) error {
		for i := len(done) - 1; i >= 0; i-- {
			if back := os.Rename(done[i].to, done[i].from); back != nil {
				return errKept{fmt.Errorf("відновлення: %v; оригінал збережено в %s: %w", err, previous, back)}
			}
		}
		return err
	}
	for _, part := range parts {
		dst := filepath.Join(worldsRoot, target(part))
		if _, err := os.Lstat(dst); err == nil {
			if err := rename(dst, filepath.Join(previous, target(part))); err != nil {
				return fail(err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fail(err)
		}
		if err := rename(filepath.Join(staged, part), dst); err != nil {
			return fail(err)
		}
	}
	return nil
}

func restore(worldsRoot, world, zipPath, preDir, device string) (string, error) {
	if err := CheckName(world); err != nil {
		return "", err
	}
	worldDir, err := shsync.SafeJoin(worldsRoot, world)
	if err != nil {
		return "", err
	}
	staged, parts, err := stage(worldsRoot, world, zipPath)
	cleanup := true
	defer func() {
		if cleanup && staged != "" {
			_ = safedel.RemoveAll(staged)
		}
	}()
	if err != nil {
		return "", err
	}
	preID := ""
	if _, err := os.Lstat(worldDir); err == nil {
		pre, err := Create(worldsRoot, world, preDir, KindPreRestore, device, nil)
		if err != nil {
			return "", fmt.Errorf("копія перед відновленням: %w", err)
		}
		preID = pre.ID
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := swapIn(staged, worldsRoot, parts, func(part string) string { return part }); err != nil {
		var kept errKept
		cleanup = !errors.As(err, &kept)
		return "", err
	}
	return preID, nil
}

// MoveAll переносить копії світу з однієї теки в іншу. Копія видаляється зі старого місця лише після
// повного запису в нове.
func MoveAll(world, from, to string) (int, error) {
	if filepath.Clean(from) == filepath.Clean(to) {
		return 0, nil
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrDirUnavailable, err)
	}
	moved := 0
	for _, b := range List(world, from) {
		for _, name := range []string{b.ID + ".meta.json", b.Name} {
			src, dst := filepath.Join(from, name), filepath.Join(to, name)
			if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
				continue
			}
			if _, err := os.Stat(dst); err == nil {
				return moved, fmt.Errorf("файл %s вже є в новій теці", name)
			}
			if err := copyFile(src, dst); err != nil {
				return moved, err
			}
			_ = os.Chtimes(dst, b.Created, b.Created)
			if err := os.Remove(src); err != nil {
				return moved, err
			}
		}
		moved++
	}
	return moved, nil
}

func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
