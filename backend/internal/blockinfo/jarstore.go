package blockinfo

import (
	"archive/zip"
	"os"
	"strings"
	"sync"
)

// jarStore пам'ятає зміст jar, поки каталог живий: у великих модів і запечених карт у ньому десятки тисяч рядків,
// і читати його для кожного чанка карти задорого. Самі файли відкриті лише під час роботи.
type jarStore struct {
	mu     sync.Mutex
	files  map[[2]string]*storedJar
	nested int64 // байти розпакованих вкладених jar
}

const maxNestedKept = 96 << 20

type storedJar struct {
	key   jarKey
	files map[string]*zip.File
	file  *lazyFile
	size  int64
}

// open повертає зміст jar або вкладеного в нього (nil — не читається) і бере файл у роботу до release.
func (s *jarStore) open(path, nested string) *openJar {
	key, ok := keyOf(path)
	if !ok {
		return nil
	}
	id := [2]string{path, nested}
	s.mu.Lock()
	j := s.files[id]
	s.mu.Unlock()
	if j == nil || j.key != key {
		if j = readJar(key, nested); j == nil {
			return nil
		}
		s.mu.Lock()
		if s.files == nil {
			s.files = map[[2]string]*storedJar{}
		}
		if s.nested += j.size; s.nested > maxNestedKept {
			for k, old := range s.files {
				if old.size > 0 {
					delete(s.files, k)
				}
			}
			s.nested = j.size
		}
		s.files[id] = j
		s.mu.Unlock()
	}
	j.file.hold()
	return &openJar{files: j.files, close: j.file.release}
}

func readJar(key jarKey, nested string) *storedJar {
	file := &lazyFile{path: key.path}
	file.hold()
	defer func() { _ = file.release() }()
	cur, err := zip.NewReader(file, key.size)
	if err != nil {
		return nil
	}
	j := &storedJar{key: key, file: file}
	if nested != "" {
		for _, part := range strings.Split(nested, "!") {
			var next *zip.Reader
			for _, f := range cur.File {
				if f.Name == part {
					next = openNested(f)
					j.size = int64(f.UncompressedSize64)
					break
				}
			}
			if next == nil {
				return nil
			}
			cur = next
		}
	}
	j.files = make(map[string]*zip.File, len(cur.File))
	for _, f := range cur.File {
		j.files[f.Name] = f
	}
	return j
}

// lazyFile відкритий, доки ним хтось користується: зайнятий jar заважав би оновленню мода.
type lazyFile struct {
	path string
	mu   sync.RWMutex
	f    *os.File
	refs int
}

func (l *lazyFile) hold() {
	l.mu.Lock()
	l.refs++
	l.mu.Unlock()
}

func (l *lazyFile) release() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.refs--; l.refs > 0 || l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

func (l *lazyFile) ReadAt(p []byte, off int64) (int, error) {
	l.mu.RLock()
	if l.f != nil {
		defer l.mu.RUnlock()
		return l.f.ReadAt(p, off)
	}
	l.mu.RUnlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		f, err := os.Open(l.path)
		if err != nil {
			return 0, err
		}
		l.f = f
	}
	return l.f.ReadAt(p, off)
}

// openPath відкриває один jar без каталогу.
func openPath(path string) *openJar { return new(jarStore).open(path, "") }
