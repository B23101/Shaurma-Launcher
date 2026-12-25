package multibuild

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"shaurma-launcher-backend/internal/atomicfile"
)

// StoreDirName — тека спільного сховища поруч зі збірками.
const StoreDirName = ".shaurma-store"

// errChanged — файл змінили між підрахунком хешу й копіюванням (наприклад, основу щойно запустили).
var errChanged = errors.New("файли основи змінюються просто зараз, спробуйте ще раз")

const tmpSuffix = ".shaurma-tmp"

// Store — сховище вмісту за SHA-256.
type Store struct {
	Root string
	// good — об'єкти, цілість яких уже перевірено за це збирання: хеш рахується один раз, а не на кожен крок.
	good *sync.Map
}

// session — те саме сховище з пам'яттю на одне збирання.
func (s Store) session() Store {
	s.good = &sync.Map{}
	return s
}

func (s Store) markGood(sha string) {
	if s.good != nil {
		s.good.Store(sha, true)
	}
}

func (s Store) object(sha string) string {
	if len(sha) < 3 {
		return filepath.Join(s.Root, "objects", "__bad")
	}
	return filepath.Join(s.Root, "objects", sha[:2], sha)
}

// TrashDir — куди переносяться видалені варіанти.
func (s Store) TrashDir() string { return filepath.Join(s.Root, "trash") }

// HashFile — SHA-256 файлу.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Has — чи є об'єкт і чи він цілий. Пошкоджений іде в quarantine/.
func (s Store) Has(sha string) bool {
	p := s.object(sha)
	if _, err := os.Stat(p); err != nil {
		return false
	}
	if s.good != nil {
		if _, ok := s.good.Load(sha); ok {
			return true
		}
	}
	got, err := HashFile(p)
	if err != nil {
		return false
	}
	if got == sha {
		s.markGood(sha)
		return true
	}
	q := filepath.Join(s.Root, "quarantine", sha)
	_ = os.MkdirAll(filepath.Dir(q), 0755)
	_ = os.Remove(q)
	_ = os.Rename(p, q)
	return false
}

// Put додає вміст файлу. link=true — без копії (той самий диск).
func (s Store) Put(src, sha string, link bool) error {
	// Уже той самий файл — перераховувати хеш нема чого.
	if sameFile(src, s.object(sha)) {
		s.markGood(sha) // sha щойно пораховано з цього самого файлу
		return nil
	}
	if s.Has(sha) {
		return nil
	}
	dst := s.object(sha)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	if link {
		if err := os.Link(src, dst); err == nil {
			s.markGood(sha)
			return nil
		}
	}
	if err := copyVerified(src, dst, sha); err != nil {
		return err
	}
	s.markGood(sha)
	return nil
}

// PutBytes — вміст із пам'яті.
func (s Store) PutBytes(data []byte) (string, error) {
	sha := HashBytes(data)
	if s.Has(sha) {
		return sha, nil
	}
	dst := s.object(sha)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return "", err
	}
	return sha, atomicfile.WriteFile(dst, data, 0644)
}

func (s Store) Read(sha string) ([]byte, error) {
	if !s.Has(sha) {
		return nil, errors.New("вміст відсутній у сховищі")
	}
	return os.ReadFile(s.object(sha))
}

// Place ставить об'єкт за шляхом dst: посиланням або копією. Підміна атомарна.
// Повертає "copy", якщо посилання неможливе (інший диск, файлова система, ліміт).
func (s Store) Place(sha, dst, how string) (string, error) {
	src := s.object(sha)
	if how == "link" && sameFile(src, dst) {
		return "link", nil
	}
	if !s.Has(sha) {
		return "", fmt.Errorf("у сховищі немає вмісту для %s", filepath.Base(dst))
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return "", err
	}
	tmp := dst + tmpSuffix
	_ = os.Remove(tmp)
	if how == "link" {
		if err := os.Link(src, tmp); err != nil {
			how = "copy"
		}
	}
	if how != "link" {
		if err := copyFile(src, tmp); err != nil {
			return "", err
		}
	}
	if err := atomicfile.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return how, nil
}

// Detach замінює посилання власною копією з тим самим вмістом.
func Detach(path string) error {
	if linkCount(path) < 2 {
		return nil
	}
	tmp := path + tmpSuffix
	if err := copyFile(path, tmp); err != nil {
		return err
	}
	if err := atomicfile.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Collect прибирає об'єкти, яких ніхто не згадує і на які немає інших посилань.
func (s Store) Collect(referenced map[string]bool) (files int, bytes int64) {
	_ = filepath.WalkDir(filepath.Join(s.Root, "objects"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if referenced[d.Name()] || linkCount(p) != 1 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if os.Remove(p) == nil {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes
}

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func copyFile(src, dst string) error { return copyTo(src, dst, nil, "") }

// copyVerified копіює файл, лише якщо записаний вміст має саме такий SHA-256.
func copyVerified(src, dst, sha string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return copyTo(src, dst, sha256.New(), sha)
}

var tmpSeq atomic.Int64

func copyTo(src, dst string, h hash.Hash, sha string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst
	if !strings.HasSuffix(dst, tmpSuffix) {
		tmp = fmt.Sprintf("%s.%d%s", dst, tmpSeq.Add(1), tmpSuffix) // той самий вміст можуть класти два потоки
	}
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	var w io.Writer = out
	if h != nil {
		w = io.MultiWriter(out, h)
	}
	_, err = io.Copy(w, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && h != nil && hex.EncodeToString(h.Sum(nil)) != sha { // змінили між підрахунком і копіюванням
		err = errChanged
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if tmp != dst {
		return atomicfile.Rename(tmp, dst)
	}
	return nil
}
