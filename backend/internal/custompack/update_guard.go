package custompack

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/launchlog"
	shsync "shaurma-launcher-backend/internal/sync"
)

// Перед оновленням модпака всі файли, яких воно торкнеться, зберігаються поруч зі збіркою. Збій або
// скасування повертає їх одразу, вимкнення ПК — під час наступного старту. Після успіху копія лишається
// до наступного оновлення, щоб гравець міг повернутись на попередню версію сам.

const updateBackupDir = "update-backup"

// ErrNoRollback — попередньої версії для повернення немає.
var ErrNoRollback = errors.New("попередньої версії збірки не збережено")

// RolledBackError — оновлення не вдалося, але попередню версію повернуто повністю.
type RolledBackError struct{ Err error }

func (e *RolledBackError) Error() string { return e.Err.Error() + " — повернуто попередню версію" }
func (e *RolledBackError) Unwrap() error { return e.Err }

type guardedFile struct {
	Rel    string `json:"rel"`
	Backup string `json:"backup,omitempty"` // порожньо: до оновлення файлу не було
	// Стан після оновлення — щоб не затерти те, що гравець змінив уже після нього.
	Size int64 `json:"size,omitempty"`
	Mod  int64 `json:"mod,omitempty"`
}

type updateJournal struct {
	At            time.Time        `json:"at"`
	Done          bool             `json:"done"`
	VersionID     string           `json:"versionId"`
	MCVersion     string           `json:"mcVersion"`
	Loader        string           `json:"loader"`
	LoaderVersion string           `json:"loaderVersion"`
	SourceFiles   []string         `json:"sourceFiles"`
	BlockedMods   []BlockedModInfo `json:"blockedMods,omitempty"`
	Files         []guardedFile    `json:"files"`
}

type updateGuard struct {
	id, dir, gameDir string
	j                updateJournal
}

func guardFor(packDir, id string) *updateGuard {
	return &updateGuard{id: id, dir: filepath.Join(packDir, ".shaurma", updateBackupDir), gameDir: filepath.Join(packDir, ".minecraft")}
}

func (g *updateGuard) journalPath() string { return filepath.Join(g.dir, "journal.json") }

func (g *updateGuard) load() error {
	data, err := os.ReadFile(g.journalPath())
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &g.j)
}

func beginUpdate(packDir, gameDir string, old Pack, rels []string) (*updateGuard, error) {
	g := guardFor(packDir, old.ID)
	g.gameDir = gameDir
	if err := os.RemoveAll(g.dir); err != nil {
		return nil, err
	}
	g.j = updateJournal{
		At: time.Now(), VersionID: old.SourceVersionID, MCVersion: old.MCVersion, Loader: old.Loader,
		LoaderVersion: old.LoaderVersion, SourceFiles: old.SourceFiles, BlockedMods: old.BlockedMods,
	}
	seen := map[string]bool{}
	for _, rel := range rels {
		rel = strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(rel), "./"), "/")
		if rel == "" || seen[rel] || shsync.ValidateRelPath(rel) != nil {
			continue
		}
		seen[rel] = true
		f := guardedFile{Rel: rel}
		src := filepath.Join(gameDir, filepath.FromSlash(rel))
		fi, err := os.Lstat(src)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			_ = os.RemoveAll(g.dir)
			return nil, err
		case !fi.Mode().IsRegular():
			continue
		default:
			f.Backup = strconv.Itoa(len(g.j.Files))
			if err := keepCopy(src, filepath.Join(g.dir, "files", f.Backup)); err != nil {
				_ = os.RemoveAll(g.dir)
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
		}
		g.j.Files = append(g.j.Files, f)
	}
	// Журнал пишеться останнім: якщо його немає, збірку ще ніхто не чіпав.
	if err := atomicfile.WriteJSONAtomic(g.journalPath(), g.j); err != nil {
		_ = os.RemoveAll(g.dir)
		return nil, err
	}
	return g, nil
}

// keepCopy: архіви (моди, ресурспаки) гра не дописує, тож їм досить жорсткого посилання — місця воно не займає.
// Решту копіюємо, бо конфіги гра переписує в тому самому файлі.
func keepCopy(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(src)) {
	case ".jar", ".zip":
		if os.Link(src, dst) == nil {
			return nil
		}
	}
	return copyPreserving(src, dst)
}

func copyPreserving(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteVia(dst, func(tmp string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			if fi, serr := in.Stat(); serr == nil {
				_ = os.Chtimes(tmp, fi.ModTime(), fi.ModTime())
			}
		}
		return err
	})
}

// commit позначає оновлення завершеним. Помилка запису не шкодить: копію просто буде прибрано.
func (g *updateGuard) commit() {
	for i := range g.j.Files {
		f := &g.j.Files[i]
		if fi, err := os.Stat(filepath.Join(g.gameDir, filepath.FromSlash(f.Rel))); err == nil {
			f.Size, f.Mod = fi.Size(), fi.ModTime().UnixNano()
		}
	}
	g.j.Done = true
	if g.j.VersionID == "" || atomicfile.WriteJSONAtomic(g.journalPath(), g.j) != nil {
		_ = os.RemoveAll(g.dir)
	}
}

// restore повертає файли й запис збірки до стану перед оновленням.
func (g *updateGuard) restore(store *Store) error {
	var first error
	for _, f := range g.j.Files {
		if err := g.restoreFile(f); err != nil && first == nil {
			first = fmt.Errorf("%s: %w", f.Rel, err)
		}
	}
	if first != nil {
		return first // журнал лишається: відкат можна повторити
	}
	_, _, err := store.Update(g.id, func(c *Pack) error {
		c.MCVersion, c.Loader, c.LoaderVersion = g.j.MCVersion, g.j.Loader, g.j.LoaderVersion
		c.SourceVersionID, c.SourceFiles, c.BlockedMods = g.j.VersionID, g.j.SourceFiles, g.j.BlockedMods
		c.ImportState = nil
		return nil
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(g.dir)
}

func (g *updateGuard) restoreFile(f guardedFile) error {
	if shsync.ValidateRelPath(f.Rel) != nil {
		return nil
	}
	dst := filepath.Join(g.gameDir, filepath.FromSlash(f.Rel))
	cur, err := os.Stat(dst)
	exists := err == nil
	if g.j.Done && isProtectedOverridePath(f.Rel) {
		changed := !exists && f.Mod != 0 || exists && (cur.Size() != f.Size || cur.ModTime().UnixNano() != f.Mod)
		if changed {
			return nil // налаштування гравця після оновлення важливіші
		}
	}
	_ = os.Remove(dst + ".part")
	if f.Backup == "" {
		if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	src := filepath.Join(g.dir, "files", filepath.Base(f.Backup))
	if saved, err := os.Stat(src); err == nil && exists && os.SameFile(saved, cur) {
		return nil
	}
	return copyPreserving(src, dst)
}

// RecoverInterruptedUpdates повертає попередню версію збіркам, чиє оновлення обірвалося разом із лаунчером.
func RecoverInterruptedUpdates(store *Store, instancesDir string) []string {
	var out []string
	for _, p := range store.List() {
		g := guardFor(filepath.Join(instancesDir, p.ID), p.ID)
		if g.load() != nil || g.j.Done {
			continue
		}
		if err := g.restore(store); err != nil {
			launchlog.Info("Sync", "[%s] відкат перерваного оновлення не вдався: %v", p.ID, err)
			continue
		}
		launchlog.Info("Sync", "[%s] оновлення було перервано — повернуто попередню версію", p.ID)
		out = append(out, p.ID)
	}
	return out
}

// Rollback — попередня версія, на яку можна повернутись.
type Rollback struct {
	VersionID string    `json:"versionId"`
	MCVersion string    `json:"mcVersion"`
	At        time.Time `json:"at"`
}

// GetRollback — чи є в збірки збережена попередня версія.
func GetRollback(instancesDir, id string) *Rollback {
	g := guardFor(filepath.Join(instancesDir, id), id)
	if g.load() != nil || !g.j.Done {
		return nil
	}
	return &Rollback{VersionID: g.j.VersionID, MCVersion: g.j.MCVersion, At: g.j.At}
}

// RollbackUpdate повертає збірку на версію перед останнім оновленням.
func RollbackUpdate(store *Store, instancesDir, id string) (Pack, error) {
	g := guardFor(filepath.Join(instancesDir, id), id)
	if g.load() != nil || !g.j.Done {
		return Pack{}, ErrNoRollback
	}
	if err := g.restore(store); err != nil {
		return Pack{}, err
	}
	p, ok := store.Get(id)
	if !ok {
		return Pack{}, fmt.Errorf("збірку %s не знайдено", id)
	}
	return p, nil
}
