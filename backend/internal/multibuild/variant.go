package multibuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

const (
	rulesName   = "inherit-rules.json"
	lockName    = "inherit-lock.json"
	historyName = "inherit-lock.history"
	hashesName  = "inherit-hashes.json"
	keepHistory = 5
	maxFiles    = 60000
)

// Lock — стан успадкованого у варіанті. Пишеться останнім.
type Lock struct {
	Schema      int              `json:"schema"`
	Parent      string           `json:"parent"`
	Generation  int              `json:"generation"`
	Fingerprint string           `json:"fingerprint,omitempty"`
	Held        string           `json:"held,omitempty"` // стан батька, від якого гравець відкотився
	At          time.Time        `json:"at"`
	Files       map[string]Entry `json:"files"`
	Mine        map[string]Mine  `json:"mine,omitempty"`
	// Skipped — моди основи, яких варіант не взяв, бо має власні з тим самим ID. nil — ще не перевіряли.
	Skipped []string `json:"skipped"`
}

// FileError — збирання зупинилося на цьому файлі.
type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *FileError) Unwrap() error { return e.Err }

func fileErr(rel string, err error) error { return &FileError{Path: rel, Err: err} }

func service(gameDir string, parts ...string) string {
	return filepath.Join(append([]string{gameDir, ServiceDir}, parts...)...)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// readState читає стан, який потім буде перезаписано: пошкоджений файл спершу відкладається поруч.
func readState(path string, v any) error {
	err := readJSON(path, v)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		if data, rerr := os.ReadFile(path); rerr == nil && len(data) > 0 {
			_ = atomicfile.WriteFile(path+".broken", data, 0644)
		}
	}
	return err
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(path, data, 0644)
}

// LoadRules — правила варіанта; ok=false, якщо їх немає.
func LoadRules(gameDir string) (Rules, bool) {
	var r Rules
	if readJSON(service(gameDir, rulesName), &r) != nil || r.Parent == "" {
		return Rules{}, false
	}
	return r, true
}

func SaveRules(gameDir string, r Rules) error {
	r.Schema = 1
	return writeJSON(service(gameDir, rulesName), r)
}

func RemoveRules(gameDir string) {
	_ = os.Remove(service(gameDir, rulesName))
}

func LoadLock(gameDir string) Lock {
	var l Lock
	_ = readState(service(gameDir, lockName), &l)
	if l.Files == nil {
		l.Files = map[string]Entry{}
	}
	if l.Mine == nil {
		l.Mine = map[string]Mine{}
	}
	return l
}

func saveLock(gameDir string, l Lock) error {
	l.Schema = 1
	return writeJSON(service(gameDir, lockName), l)
}

// CleanRel перевіряє відносний шлях із lock чи правил: без виходу за межі теки гри.
func CleanRel(rel string) (string, error) {
	rel = strings.ReplaceAll(rel, "\\", "/")
	if rel == "" || strings.HasPrefix(rel, "/") || strings.ContainsAny(rel, ":\x00") {
		return "", fmt.Errorf("небезпечний шлях %q", rel)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return "", fmt.Errorf("небезпечний шлях %q", rel)
		}
	}
	return rel, nil
}

type hashEntry struct {
	Size  int64  `json:"s"`
	Mtime int64  `json:"m"`
	SHA   string `json:"h"`
	ModID string `json:"i,omitempty"`
}

// ModIDFunc визначає ID мода в jar.
type ModIDFunc func(path string) string

type listed struct {
	abs   string
	size  int64
	mtime int64
}

// list — усі файли теки гри, які в принципі можна успадковувати.
func list(gameDir string) (map[string]listed, error) {
	out := map[string]listed{}
	return out, listInto(out, gameDir, "", 0)
}

func listInto(out map[string]listed, dir, prefix string, depth int) error {
	// Теку, винесену посиланням на інший диск, прохід сам не відкриває й показав би порожньою.
	root := dir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		root = real
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil || rel == "." {
			return nil
		}
		rel = path.Join(prefix, filepath.ToSlash(rel))
		p = filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(rel, prefix)))
		if Forbidden(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) { // щойно видалили
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
				return nil
			}
			if info, err = os.Stat(p); err != nil {
				return nil
			}
			if info.IsDir() {
				if depth >= 2 {
					return nil
				}
				return listInto(out, p, rel, depth+1)
			}
		}
		if len(out) >= maxFiles {
			return fmt.Errorf("забагато файлів для успадкування (понад %d)", maxFiles)
		}
		out[rel] = listed{abs: p, size: info.Size(), mtime: info.ModTime().UnixNano()}
		return nil
	})
}

// listBoth читає теки основи й варіанта одночасно.
func listBoth(parentDir, gameDir string) (parent, local map[string]listed, err error) {
	var perr error
	var wg sync.WaitGroup
	wg.Go(func() { parent, perr = list(parentDir) })
	local, err = list(gameDir)
	wg.Wait()
	return parent, local, errors.Join(perr, err)
}

// hashFiles — хеші з кешем за розміром і часом зміни. step викликається після кожного файлу.
func hashFiles(ctx context.Context, gameDir string, files map[string]listed, want func(string) bool, modID ModIDFunc, step func(done, total int, rel string)) (map[string]File, error) {
	cache := map[string]hashEntry{}
	_ = readJSON(service(gameDir, hashesName), &cache)
	next := map[string]hashEntry{}
	out := map[string]File{}
	add := func(rel string, h hashEntry) {
		next[rel] = h
		out[rel] = File{SHA: h.SHA, Size: h.Size, ModID: h.ModID}
	}
	var todo []string
	for rel, f := range files {
		old, ok := cache[rel]
		if want != nil && !want(rel) {
			if ok {
				next[rel] = old
			}
			continue
		}
		if ok && old.Size == f.size && old.Mtime == f.mtime {
			add(rel, old)
			continue
		}
		todo = append(todo, rel)
	}
	sort.Strings(todo)
	var mu sync.Mutex
	done := 0
	err := each(ctx, len(todo), func(i int) error {
		rel := todo[i]
		f := files[rel]
		sha, err := HashFile(f.abs)
		if err != nil {
			return fileErr(rel, err)
		}
		h := hashEntry{Size: f.size, Mtime: f.mtime, SHA: sha}
		if modID != nil && Category(rel) == CatMods && (strings.HasSuffix(rel, ".jar") || strings.HasSuffix(rel, ".jar.disabled")) {
			h.ModID = modID(f.abs)
		}
		mu.Lock()
		defer mu.Unlock()
		add(rel, h)
		done++
		if step != nil {
			step(done, len(todo), rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(todo) > 0 || len(next) != len(cache) {
		_ = writeJSON(service(gameDir, hashesName), next)
	}
	return out, nil
}

// rememberHashes дописує в кеш хеші файлів, які збирання поставило саме.
func rememberHashes(gameDir string, placed map[string]hashEntry) {
	if len(placed) == 0 {
		return
	}
	cache := map[string]hashEntry{}
	_ = readJSON(service(gameDir, hashesName), &cache)
	for rel, h := range placed {
		cache[rel] = h
	}
	_ = writeJSON(service(gameDir, hashesName), cache)
}

// each виконує n кроків у кілька потоків і зупиняється на першій помилці чи скасуванні.
func each(ctx context.Context, n int, fn func(i int) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, 8, max(2, runtime.NumCPU()/2)) {
		wg.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				if err := fn(i); err != nil {
					cancel(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return nil
}

// Scan — файли теки гри з хешами.
func Scan(gameDir string, modID ModIDFunc) (map[string]File, error) {
	files, err := list(gameDir)
	if err != nil {
		return nil, err
	}
	return hashFiles(nil, gameDir, files, nil, modID, nil)
}

func fingerprint(rules Rules, parent, variant map[string]listed) string {
	data, _ := json.Marshal(rules)
	var b strings.Builder
	b.Write(data)
	add := func(m map[string]listed, only map[string]listed) {
		keys := make([]string, 0, len(m))
		for k := range m {
			if only == nil {
				keys = append(keys, k)
			} else if _, ok := only[k]; ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "|%s:%d:%d", k, m[k].size, m[k].mtime)
		}
		b.WriteString("#")
	}
	add(parent, nil)
	add(variant, parent)
	return HashBytes([]byte(b.String()))
}

// Variant — усе, що треба, щоб зібрати один варіант.
type Variant struct {
	Store     Store
	GameDir   string
	ParentDir string
	ParentID  string
	ModID     ModIDFunc
	Progress  func(done, total int, path string)
	Ctx       context.Context // nil — без скасування
	Free      func() int64    // вільне місце на диску, байт; nil або від'ємне — невідомо
	// Fresh і Gone — що джерела модів основи вже змінили, а сама основа ще ні (наприклад, вона запущена):
	// шлях -> файл джерела, і шляхи, яких уже немає. Файли основи при цьому не чіпаються.
	Fresh map[string]string
	Gone  []string
	// DryRun — лише порахувати зміни; Override — з іншими правилами.
	DryRun   bool
	Override *Rules
}

// Report — що змінило збирання.
type Report struct {
	Added     int      `json:"added"`
	Updated   int      `json:"updated"`
	Removed   int      `json:"removed"`
	Conflicts []string `json:"conflicts,omitempty"`
	Missing   []string `json:"missing,omitempty"`
	Skipped   []string `json:"skipped,omitempty"`
	Copied    bool     `json:"copied,omitempty"` // посилання неможливі, файли скопійовано
	Paths     []string `json:"paths,omitempty"`  // що зникне (для попереднього перегляду)
}

func (r Report) Changed() bool { return r.Added+r.Updated+r.Removed > 0 }

// Problems — незавершені питання за lock.
func (l Lock) Problems() (conflicts, missing []string) {
	for p, m := range l.Mine {
		if m.Conflict() {
			conflicts = append(conflicts, p)
		}
	}
	for p, e := range l.Files {
		if e.Missing {
			missing = append(missing, p)
		}
	}
	sort.Strings(conflicts)
	sort.Strings(missing)
	return conflicts, missing
}

// Assemble приводить варіант у відповідність до батька. Повторний виклик після
// збою безпечний: кожна заміна атомарна, а вже поставлені файли «усиновлюються».
func (v Variant) Assemble() (Report, error) {
	rep, err := v.assemble()
	for try := 0; try < 3 && errors.Is(err, ErrChanged); try++ {
		time.Sleep(200 * time.Millisecond)
		rep, err = v.assemble()
	}
	return rep, err
}

func (v Variant) assemble() (Report, error) {
	var rep Report
	rules, ok := LoadRules(v.GameDir)
	if v.Override != nil {
		rules, ok = *v.Override, true
	}
	if !ok {
		return rep, nil
	}
	if _, err := os.Stat(v.ParentDir); err != nil {
		return rep, fmt.Errorf("теку збірки-основи не знайдено: %w", err)
	}
	parentList, localList, err := listBoth(v.ParentDir, v.GameDir)
	if err != nil {
		return rep, err
	}
	foreign := v.overlay(parentList)
	lock := LoadLock(v.GameDir)
	if err := v.lostFolder(lock, parentList); err != nil {
		return rep, err
	}
	fp := fingerprint(rules, parentList, localList)
	heldFP := fingerprint(rules, parentList, nil)
	// Власний мод, через який пропущено мод основи, до відбитка не входить: такі варіанти перевіряються щоразу.
	settled := lock.Fingerprint == fp && lock.Skipped != nil && len(lock.Skipped) == 0
	if !v.DryRun && (settled || (lock.Held != "" && lock.Held == heldFP)) {
		rep.Conflicts, rep.Missing = lock.Problems()
		rep.Skipped = lock.Skipped
		return rep, nil
	}
	if !v.DryRun {
		cleanTmp(v.GameDir)
	}

	v.Store = v.Store.session()
	// Частки фаз: порахувати хеші, покласти у сховище, розставити у варіанті.
	phase := func(from, to int) func(done, total int, rel string) {
		return func(done, total int, rel string) {
			if v.Progress != nil {
				v.Progress(from+(to-from)*done/max(total, 1), 1000, rel)
			}
		}
	}

	off := flipped(parentList, localList, lock.Files)

	wanted := func(rel string) bool {
		if _, ok := lock.Files[rel]; ok {
			return true
		}
		return rules.Effective(rel, "").Mode != ModeOff || len(rules.Mods) > 0 && Category(rel) == CatMods
	}
	parent, err := hashFiles(v.Ctx, v.ParentDir, parentList, wanted, v.ModID, phase(0, 300))
	if err != nil {
		return rep, err
	}
	local, err := hashFiles(v.Ctx, v.GameDir, localList, func(rel string) bool {
		if _, ok := parent[rel]; ok {
			return true
		}
		if _, ok := lock.Files[rel]; ok {
			return true
		}
		return Category(rel) == CatMods
	}, v.ModID, nil)
	if err != nil {
		return rep, err
	}
	for rel := range lock.Files {
		if _, err := CleanRel(rel); err != nil {
			return rep, err
		}
	}

	res := Plan(PlanInput{
		Rules: rules, From: v.ParentID, Parent: parent, Local: local,
		Files: lock.Files, Mine: lock.Mine,
		Merge: func(rel, baseSHA, parentSHA, localSHA string) ([]byte, string, bool) {
			return mergeParams(v, rel, baseSHA, localSHA)
		},
	})
	// Оновлена версія вимкненого мода має нову назву, але лишається вимкненою.
	offMods := map[string]bool{}
	for p := range off {
		if id := lock.Files[p].ModID; id != "" && strings.HasSuffix(off[p], offSuffix) {
			offMods[id] = true
		}
	}
	for _, a := range res.Actions {
		if a.Kind == ActAdd && offMods[res.Files[a.Path].ModID] && !strings.HasSuffix(a.Path, offSuffix) {
			off[a.Path] = a.Path + offSuffix
		}
	}
	onDisk := func(rel string) string {
		if q, ok := off[rel]; ok {
			return q
		}
		return rel
	}

	if v.DryRun {
		for _, a := range res.Actions {
			switch a.Kind {
			case ActRemove:
				rep.Removed++
				rep.Paths = append(rep.Paths, a.Path)
			case ActAdd:
				rep.Added++
			case ActUpdate:
				if old, ok := local[a.Path]; ok && old.SHA != a.SHA {
					rep.Updated++
				}
			}
		}
		return rep, nil
	}

	// Файли, вже зв'язані з тим самим вмістом, не переставляються: інакше кожна синхронізація
	// проходила б по всіх модах і показувала прогрес без жодної зміни.
	res.Actions = slices.DeleteFunc(res.Actions, func(a Action) bool {
		if old, ok := local[a.Path]; !ok || a.Kind != ActUpdate || a.How != "link" || old.SHA != a.SHA {
			return false
		}
		obj := v.Store.object(a.SHA)
		return sameFile(filepath.Join(v.GameDir, filepath.FromSlash(onDisk(a.Path))), obj) &&
			(foreign[a.Path] || sameFile(parentList[a.Path].abs, obj))
	})

	// Спершу все потрібне — у сховище, щоб збій посередині не лишив дірок.
	// Копії, які нема з чим зливати, йдуть одразу з основи у варіант: тисячі конфігів не пишуться на диск двічі.
	// Стара версія такого файлу потрапляє у сховище тоді, коли її замінюють (для відкату).
	direct := func(a Action) bool {
		_, synced := res.Files[a.Path]
		return a.How == "copy" && (!synced || !Params(a.Path))
	}
	var need int64
	for _, a := range res.Actions {
		if a.How == "copy" && a.Kind != ActMerge {
			need += parentList[a.Path].size
		}
	}
	if v.Free != nil && need > 0 {
		if free := v.Free(); free >= 0 && free < need+(256<<20) {
			return rep, fmt.Errorf("на диску замало місця: треба ще %d МБ", (need+(256<<20)-free)>>20+1)
		}
	}
	bySHA := map[string][]Action{}
	var hashes []string
	for _, a := range res.Actions {
		if a.SHA == "" || a.Kind == ActMerge || direct(a) {
			continue
		}
		if bySHA[a.SHA] == nil {
			hashes = append(hashes, a.SHA)
		}
		bySHA[a.SHA] = append(bySHA[a.SHA], a)
	}
	var mu sync.Mutex // лічильники, звіт і res.Files
	count := 0
	tick := func(step func(done, total int, rel string), total int, rel string) {
		mu.Lock()
		defer mu.Unlock()
		count++
		step(count, total, rel)
	}
	storing := phase(300, 650)
	err = each(v.Ctx, len(hashes), func(i int) error {
		for _, a := range bySHA[hashes[i]] {
			src := parentList[a.Path].abs
			own := !foreign[a.Path] // файл джерела чужий: ні посилань на нього, ні замін
			if st, err := os.Stat(src); err != nil || st.Size() != parentList[a.Path].size || st.ModTime().UnixNano() != parentList[a.Path].mtime {
				return fileErr(a.Path, ErrChanged)
			}
			if err := v.Store.Put(src, a.SHA, own && a.How == "link"); err != nil {
				return fileErr(a.Path, err)
			}
			if own && a.How == "link" {
				// Батько теж посилається на той самий об'єкт — місце не подвоюється.
				if _, err := v.Store.Place(a.SHA, src, "link"); err != nil {
					return fileErr(a.Path, err)
				}
			}
		}
		tick(storing, len(hashes), bySHA[hashes[i]][0].Path)
		return nil
	})
	if err != nil {
		return rep, err
	}

	placing := phase(650, 1000)
	stamp := time.Now().Format("20060102-150405")
	count = 0
	placed := map[string]hashEntry{}
	do := func(a Action) error {
		rel, err := CleanRel(a.Path)
		if err != nil {
			return err
		}
		dst := filepath.Join(v.GameDir, filepath.FromSlash(onDisk(rel)))
		defer tick(placing, len(res.Actions), rel)
		switch a.Kind {
		case ActRemove:
			// Версію, що зникає, зберігаємо для відкату.
			if e, ok := lock.Files[rel]; ok {
				if err := v.Store.Put(dst, e.written(), false); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return fileErr(rel, err)
				}
			}
			if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fileErr(rel, err)
			}
			removeEmptyParents(v.GameDir, filepath.Dir(dst))
			rep.Removed++
		case ActDetach:
			if err := Detach(dst); err != nil {
				return fileErr(rel, err)
			}
		case ActMerge:
			if _, err := v.Store.PutBytes(a.Data); err != nil {
				return err
			}
			if err := atomicfile.WriteFile(dst, a.Data, 0644); err != nil {
				return fileErr(rel, err)
			}
			rep.Updated++
		default:
			old, had := local[rel]
			if had && old.SHA != a.SHA {
				if e, ok := lock.Files[rel]; ok && e.written() == old.SHA {
					if err := v.Store.Put(dst, old.SHA, false); err != nil {
						return fileErr(rel, err)
					}
				} else if err := backupOwn(v.GameDir, stamp, onDisk(rel)); err != nil { // версію гравця видно в теці замінених
					return fileErr(rel, err)
				}
			} else if !had {
				// Файл із такою назвою в іншому регістрі або доданий щойно: свій, його не затираємо безслідно.
				if sha, err := HashFile(dst); err == nil && sha != a.SHA {
					if err := backupOwn(v.GameDir, stamp, onDisk(rel)); err != nil {
						return fileErr(rel, err)
					}
				}
			}
			how := a.How
			if direct(a) {
				err = copyVerified(parentList[a.Path].abs, dst, a.SHA)
			} else {
				how, err = v.Store.Place(a.SHA, dst, a.How)
			}
			if err != nil {
				return fileErr(rel, err)
			}
			mu.Lock()
			defer mu.Unlock()
			// Вміст щойно поставленого файлу відомий: наступне збирання не читатиме його з диска.
			if st, err := os.Stat(dst); err == nil {
				placed[onDisk(rel)] = hashEntry{Size: st.Size(), Mtime: st.ModTime().UnixNano(), SHA: a.SHA, ModID: parent[rel].ModID}
			}
			if how != a.How {
				rep.Copied = true
				if e, ok := res.Files[rel]; ok {
					e.How = how
					res.Files[rel] = e
				}
			}
			switch {
			case !had:
				rep.Added++
			case old.SHA != a.SHA:
				rep.Updated++
			}
		}
		return nil
	}
	// Прибирання й злиття — по черзі й першими: новий файл може відрізнятися від старого лише регістром назви.
	var put []Action
	for _, a := range res.Actions {
		if a.Kind == ActAdd || a.Kind == ActUpdate {
			put = append(put, a)
		} else if err := do(a); err != nil {
			return rep, err
		}
	}
	if err := each(v.Ctx, len(put), func(i int) error { return do(put[i]) }); err != nil {
		return rep, err
	}

	rememberHashes(v.GameDir, placed)

	next := Lock{Parent: v.ParentID, Generation: lock.Generation, At: time.Now(), Files: res.Files, Mine: res.Mine, Skipped: append([]string{}, res.Skipped...)}
	if rep.Changed() {
		next.Generation++
		if len(lock.Files) > 0 {
			v.pushHistory(lock)
		}
	}
	if afterParent, after, err := listBoth(v.ParentDir, v.GameDir); err == nil {
		v.overlay(afterParent)
		next.Fingerprint = fingerprint(rules, afterParent, after)
	}
	if err := saveLock(v.GameDir, next); err != nil {
		return rep, err
	}
	rep.Conflicts, rep.Missing = next.Problems()
	rep.Skipped = res.Skipped
	return rep, nil
}

// lostFolder — чи зникла в основі вся тека, з якої варіант уже щось має. Це від'єднаний диск або перейменована
// тека, а не видалені моди: інакше варіант лишився б без них, а світ у ньому — без блоків.
func (v Variant) lostFolder(lock Lock, parent map[string]listed) error {
	if v.DryRun {
		return nil
	}
	for _, cat := range []string{CatMods, CatResourcepacks, CatShaders} {
		had := false
		for rel := range lock.Files {
			had = had || Category(rel) == cat
		}
		if !had {
			continue
		}
		if _, err := os.Stat(filepath.Join(v.ParentDir, cat)); err == nil {
			continue
		}
		alive := false
		for rel := range parent {
			alive = alive || Category(rel) == cat
		}
		if !alive {
			return fmt.Errorf("у збірці-основі зникла тека %s: поверніть її або приберіть цю категорію з успадкування", cat)
		}
	}
	return nil
}

// overlay накладає на перелік основи те, що вже є в її джерелах, і повертає шляхи з джерел.
func (v Variant) overlay(parent map[string]listed) map[string]bool {
	foreign := map[string]bool{}
	low := map[string]string{}
	for rel := range parent {
		low[strings.ToLower(rel)] = rel
	}
	at := func(rel string) (string, bool) { // той самий мод: увімкнений або вимкнений
		for _, x := range []string{rel + offSuffix, rel} {
			if have, ok := low[strings.ToLower(x)]; ok {
				return have, true
			}
		}
		return rel, false
	}
	for _, rel := range v.Gone {
		if have, ok := at(rel); ok {
			delete(parent, have)
		}
	}
	for rel, src := range v.Fresh {
		st, err := os.Stat(src)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		have, ok := at(rel)
		if old := parent[have]; ok && old.size == st.Size() && old.mtime == st.ModTime().UnixNano() {
			continue
		}
		parent[have] = listed{abs: src, size: st.Size(), mtime: st.ModTime().UnixNano()}
		foreign[have] = true
	}
	return foreign
}

func (v Variant) pushHistory(l Lock) {
	dir := service(v.GameDir, historyName)
	_ = writeJSON(filepath.Join(dir, fmt.Sprintf("%08d.json", l.Generation)), l)
	names := historyFiles(v.GameDir)
	for len(names) > keepHistory {
		_ = os.Remove(names[0])
		names = names[1:]
	}
}

func historyFiles(gameDir string) []string {
	names, _ := filepath.Glob(service(gameDir, historyName, "*.json"))
	sort.Strings(names)
	return names
}

// CanRollback — чи є попередній стан.
func CanRollback(gameDir string) bool { return len(historyFiles(gameDir)) > 0 }

// Rollback повертає успадковане до попереднього покоління. Змінені гравцем файли лишаються.
func (v Variant) Rollback() error {
	names := historyFiles(v.GameDir)
	if len(names) == 0 {
		return errors.New("немає попереднього стану")
	}
	var prev Lock
	if err := readJSON(names[len(names)-1], &prev); err != nil {
		return err
	}
	cur := LoadLock(v.GameDir)
	untouched := func(rel string, e Entry) bool {
		sha, err := HashFile(filepath.Join(v.GameDir, filepath.FromSlash(rel)))
		return err == nil && sha == e.written()
	}
	// Без вмісту в сховищі відкат був би частковим — перевіряємо до першої зміни.
	for rel, e := range prev.Files {
		if _, err := CleanRel(rel); err != nil {
			return err
		}
		if c, ok := cur.Files[rel]; ok && !c.Missing && c.written() == e.written() {
			continue // той самий вміст уже стоїть
		}
		if !e.Missing && !v.Store.Has(e.written()) {
			return fmt.Errorf("попередню версію %s уже прибрано зі сховища", rel)
		}
	}
	for rel, e := range cur.Files {
		if _, ok := prev.Files[rel]; !ok && untouched(rel, e) {
			if err := os.Remove(filepath.Join(v.GameDir, filepath.FromSlash(rel))); err != nil {
				return err
			}
		}
	}
	for rel, e := range prev.Files {
		if e.Missing {
			continue
		}
		dst := filepath.Join(v.GameDir, filepath.FromSlash(rel))
		if c, ok := cur.Files[rel]; ok && (!untouched(rel, c) || c.written() == e.written()) {
			continue
		} else if !ok {
			if _, mine := cur.Mine[rel]; mine {
				continue
			}
			if _, err := os.Lstat(dst); err == nil { // гравець уже поклав сюди свій файл
				continue
			}
		}
		if _, err := v.Store.Place(e.written(), dst, e.How); err != nil {
			return err
		}
	}
	if parent, err := list(v.ParentDir); err == nil {
		rules, _ := LoadRules(v.GameDir)
		prev.Held = fingerprint(rules, parent, nil)
	}
	prev.Fingerprint = ""
	prev.Generation = cur.Generation + 1
	if err := saveLock(v.GameDir, prev); err != nil {
		return err
	}
	return os.Remove(names[len(names)-1])
}

// ResolveConflict — «Взяти батьківську» (take) чи «Лишити мою».
func (v Variant) ResolveConflict(rel string, take bool) error {
	rel, err := CleanRel(rel)
	if err != nil {
		return err
	}
	lock := LoadLock(v.GameDir)
	m, ok := lock.Mine[rel]
	if !ok {
		return nil
	}
	if !take {
		m.Seen = m.Parent
		lock.Mine[rel] = m
	} else {
		src := filepath.Join(v.ParentDir, filepath.FromSlash(rel))
		sha, err := HashFile(src)
		if err != nil {
			return err
		}
		how := "copy"
		if Linkable(rel) {
			how = "link"
		}
		if err := v.Store.Put(src, sha, how == "link"); err != nil {
			return err
		}
		dst := filepath.Join(v.GameDir, filepath.FromSlash(rel))
		if old, err := HashFile(dst); err == nil {
			// Твоя версія лишається у сховищі й у теці копій — взяти чуже можна, не втративши своє.
			backup := service(v.GameDir, "replaced", time.Now().Format("20060102-150405"), filepath.FromSlash(rel))
			if old != sha {
				if err := os.MkdirAll(filepath.Dir(backup), 0755); err != nil {
					return err
				}
				if err := copyFile(dst, backup); err != nil {
					return err
				}
			}
		}
		how, err = v.Store.Place(sha, dst, how)
		if err != nil {
			return err
		}
		info, err := os.Stat(dst)
		if err != nil {
			return err
		}
		delete(lock.Mine, rel)
		lock.Files[rel] = Entry{SHA: sha, Size: info.Size(), From: v.ParentID, How: how}
	}
	lock.Fingerprint = ""
	return saveLock(v.GameDir, lock)
}

// backupOwn кладе наявний файл у теку замінених: взяти чуже можна, не втративши своє.
func backupOwn(gameDir, stamp, rel string) error {
	dst := service(gameDir, "replaced", stamp, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return copyFile(filepath.Join(gameDir, filepath.FromSlash(rel)), dst)
}

// TakeOnce копіює файли чи теки з основи один раз: далі вони власні й від основи не залежать.
// Колишні версії лишаються в теці замінених. Повертає кількість скопійованих файлів.
func (v Variant) TakeOnce(paths []string) (int, error) {
	theirs, err := list(v.ParentDir)
	if err != nil {
		return 0, err
	}
	var rels []string
	pick := map[string]bool{}
	for _, p := range paths {
		clean, err := CleanRel(p)
		if err != nil {
			return 0, err
		}
		pick[clean] = true
	}
	for rel := range theirs {
		for dir := rel; dir != "."; dir = path.Dir(dir) {
			if pick[dir] {
				rels = append(rels, rel)
				break
			}
		}
	}
	sort.Strings(rels)
	if len(rels) == 0 {
		return 0, nil
	}
	ours, err := list(v.GameDir)
	if err != nil {
		return 0, err
	}
	wanted := map[string]bool{}
	for _, rel := range rels {
		wanted[rel] = true
	}
	src, err := hashFiles(v.Ctx, v.ParentDir, theirs, func(rel string) bool { return wanted[rel] }, v.ModID, nil)
	if err != nil {
		return 0, err
	}
	have, err := hashFiles(v.Ctx, v.GameDir, ours, func(rel string) bool { return wanted[rel] || Category(rel) == CatMods }, v.ModID, nil)
	if err != nil {
		return 0, err
	}
	_, heir := LoadRules(v.GameDir)
	lock := LoadLock(v.GameDir)
	stamp := time.Now().Format("20060102-150405")
	drop := func(rel string) error {
		if err := backupOwn(v.GameDir, stamp, rel); err != nil {
			return err
		}
		return os.Remove(filepath.Join(v.GameDir, filepath.FromSlash(rel)))
	}
	for i, rel := range rels {
		if v.Progress != nil {
			v.Progress(i, len(rels), rel)
		}
		f := src[rel]
		// Той самий мод під іншою назвою (стара версія чи вимкнений) дав би дубль.
		if f.ModID != "" {
			for old, o := range have {
				if o.ModID != f.ModID || old == rel || wanted[old] {
					continue
				}
				if err := drop(old); err != nil {
					return i, fmt.Errorf("%s: %w", old, err)
				}
				delete(have, old)
				delete(lock.Mine, old)
			}
		}
		if o, ok := have[rel]; ok && o.SHA != f.SHA {
			if err := backupOwn(v.GameDir, stamp, rel); err != nil {
				return i, fmt.Errorf("%s: %w", rel, err)
			}
		}
		if err := v.Store.Put(filepath.Join(v.ParentDir, filepath.FromSlash(rel)), f.SHA, false); err != nil {
			return i, fmt.Errorf("%s: %w", rel, err)
		}
		if _, err := v.Store.Place(f.SHA, filepath.Join(v.GameDir, filepath.FromSlash(rel)), "copy"); err != nil {
			return i, fmt.Errorf("%s: %w", rel, err)
		}
		delete(lock.Files, rel)
		if heir {
			lock.Mine[rel] = Mine{Reason: "taken", Seen: f.SHA, Parent: f.SHA}
		}
	}
	if !heir {
		return len(rels), nil
	}
	lock.Fingerprint = ""
	return len(rels), saveLock(v.GameDir, lock)
}

// TakeOwn — «Зробити своїм»: власна копія, далі не оновлюється від батька.
func TakeOwn(gameDir, rel string) error {
	rel, err := CleanRel(rel)
	if err != nil {
		return err
	}
	lock := LoadLock(gameDir)
	e, ok := lock.Files[rel]
	if !ok { // перемкнутий у варіанті: у lock він під назвою основи
		file, key := rel, twin(rel)
		if e, ok = lock.Files[key]; !ok {
			return nil
		}
		if err := Detach(filepath.Join(gameDir, filepath.FromSlash(file))); err != nil {
			return err
		}
		delete(lock.Files, key)
		lock.Mine[file] = Mine{Reason: "taken", Seen: e.SHA, Parent: e.SHA}
		lock.Fingerprint = ""
		return saveLock(gameDir, lock)
	}
	if err := Detach(filepath.Join(gameDir, filepath.FromSlash(rel))); err != nil {
		return err
	}
	delete(lock.Files, rel)
	lock.Mine[rel] = Mine{Reason: "taken", Seen: e.SHA, Parent: e.SHA}
	lock.Fingerprint = ""
	return saveLock(gameDir, lock)
}

// AcceptOwn позначає всі власні відмінності як відомі (після «Зробити варіантом»).
func AcceptOwn(gameDir string) error {
	lock := LoadLock(gameDir)
	for p, m := range lock.Mine {
		m.Seen = m.Parent
		lock.Mine[p] = m
	}
	return saveLock(gameDir, lock)
}

// SetParent переписує ID батька після перейменування чи переїзду по дереву.
func SetParent(gameDir, parent string) error {
	rules, ok := LoadRules(gameDir)
	if !ok {
		return nil
	}
	rules.Parent = parent
	if err := SaveRules(gameDir, rules); err != nil {
		return err
	}
	lock := LoadLock(gameDir)
	lock.Parent = parent
	for p, e := range lock.Files {
		e.From = parent
		lock.Files[p] = e
	}
	lock.Fingerprint = ""
	return saveLock(gameDir, lock)
}

// RenameMember — учасника спільних файлів перейменовано.
func RenameMember(rootDir, old, next string) error {
	s := LoadShared(rootDir)
	if len(s.Files) == 0 {
		return nil
	}
	for _, f := range s.Files {
		for i, m := range f.Members {
			if m == old {
				f.Members[i] = next
			}
		}
		if h, ok := f.Base[old]; ok {
			f.Base[next] = h
			delete(f.Base, old)
		}
		for _, list := range f.Conflicts {
			for i, m := range list {
				if m == old {
					list[i] = next
				}
			}
		}
	}
	return SaveShared(rootDir, s)
}

// RestoreMissing забуває запис про прибраний вручну файл — збирання поставить його знову.
func RestoreMissing(gameDir string, only ...string) error {
	lock := LoadLock(gameDir)
	for p, e := range lock.Files {
		if e.Missing && (len(only) == 0 || slices.Contains(only, p)) {
			delete(lock.Files, p)
		}
	}
	lock.Fingerprint, lock.Held = "", ""
	return saveLock(gameDir, lock)
}

// OwnTwins — власні файли варіанта з тим самим ID мода, що й успадковані: ID -> шлях.
func OwnTwins(gameDir string, modID ModIDFunc, ids map[string]bool) map[string][]string {
	out := map[string][]string{}
	files, err := list(gameDir)
	if err != nil || len(ids) == 0 {
		return out
	}
	lock := LoadLock(gameDir)
	for rel, f := range files {
		if Category(rel) != CatMods || !(strings.HasSuffix(rel, ".jar") || strings.HasSuffix(rel, ".jar"+offSuffix)) {
			continue
		}
		if e, ok := lock.Files[rel]; ok && !e.Missing {
			continue
		}
		if e, ok := lock.Files[twin(rel)]; ok && !e.Missing {
			continue
		}
		if id := modID(f.abs); id != "" && ids[id] {
			out[id] = append(out[id], rel)
		}
	}
	return out
}

// PreferParent ставить мод основи замість власного з тим самим ID. Власний лишається в теці замінених.
func (v Variant) PreferParent(rel, modID string) error {
	stamp := time.Now().Format("20060102-150405")
	for _, own := range OwnTwins(v.GameDir, v.ModID, map[string]bool{modID: true})[modID] {
		if err := backupOwn(v.GameDir, stamp, own); err != nil {
			return fileErr(own, err)
		}
		if err := os.Remove(filepath.Join(v.GameDir, filepath.FromSlash(own))); err != nil {
			return fileErr(own, err)
		}
	}
	return RestoreMissing(v.GameDir, rel)
}

// Invalidate змушує наступне збирання перевірити все заново.
func Invalidate(gameDir string) error {
	lock := LoadLock(gameDir)
	lock.Fingerprint, lock.Held = "", ""
	return saveLock(gameDir, lock)
}

// DetachAll робить усі успадковані файли власними (для «Відокремити»).
func DetachAll(gameDir string) error {
	lock := LoadLock(gameDir)
	for rel := range lock.Files {
		clean, err := CleanRel(rel)
		if err != nil {
			return err
		}
		for _, name := range []string{clean, twin(clean)} {
			if err := Detach(filepath.Join(gameDir, filepath.FromSlash(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	RemoveRules(gameDir)
	_ = os.RemoveAll(service(gameDir, historyName))
	err := os.Remove(service(gameDir, lockName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// InheritedFile — чи керується файл батьком (ручна зміна заборонена для jar/zip).
func InheritedFile(gameDir, rel string) (Entry, bool) {
	e, ok := LoadLock(gameDir).Files[rel]
	return e, ok
}

// References додає в set усі хеші, які ще потрібні цій теці гри. Помилка — стан не читається: прибирати сховище
// тоді не можна, бо невідомо, що з нього ще потрібне.
func References(gameDir string, set map[string]bool) error {
	if _, err := os.Stat(gameDir); err != nil {
		return err
	}
	for _, name := range []string{lockName, sharedName} {
		var raw json.RawMessage
		if err := readJSON(service(gameDir, name), &raw); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	add := func(l Lock) {
		for _, e := range l.Files {
			set[e.SHA] = true
			set[e.written()] = true
		}
	}
	add(LoadLock(gameDir))
	for _, name := range historyFiles(gameDir) {
		var l Lock
		if readJSON(name, &l) == nil {
			add(l)
		}
	}
	for _, g := range LoadShared(gameDir).Files {
		set[g.Current] = true
		for _, h := range g.History {
			set[h] = true
		}
		for _, h := range g.Base {
			set[h] = true
		}
	}
	return nil
}

func cleanTmp(dir string) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, tmpSuffix) {
			_ = os.Remove(p)
		}
		return nil
	})
}

func removeEmptyParents(root, dir string) {
	for dir != root && strings.HasPrefix(dir, root) {
		parent := filepath.Dir(dir)
		// Теки верхнього рівня (mods, config…) лишаємо.
		if parent == root || os.Remove(dir) != nil {
			return
		}
		dir = parent
	}
}
