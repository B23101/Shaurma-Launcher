package servers

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var sizeGate = make(chan struct{}, max(4, runtime.NumCPU()))

// MeasureDirs — розмір тек і час останньої зміни файлу в них. Теки верхнього рівня проходяться паралельно, а розмір
// береться з переліку теки, без окремого звернення до кожного файлу.
func MeasureDirs(dirs ...string) (size int64, newest time.Time) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	add := func(n int64, at time.Time) {
		mu.Lock()
		defer mu.Unlock()
		size += n
		if at.After(newest) {
			newest = at
		}
	}
	file := func(d fs.DirEntry, n *int64, at *time.Time) {
		if info, err := d.Info(); err == nil {
			*n += info.Size()
			if info.ModTime().After(*at) {
				*at = info.ModTime()
			}
		}
	}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		var n int64
		var at time.Time
		for _, e := range entries {
			if !e.IsDir() {
				file(e, &n, &at)
				continue
			}
			wg.Go(func() {
				sizeGate <- struct{}{}
				defer func() { <-sizeGate }()
				var n int64
				var at time.Time
				_ = filepath.WalkDir(filepath.Join(dir, e.Name()), func(_ string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						file(d, &n, &at)
					}
					return nil
				})
				add(n, at)
			})
		}
		add(n, at)
	}
	wg.Wait()
	return size, newest
}

// Measure заповнює розмір і час зміни світу разом із супутніми теками.
func (w *WorldInfo) Measure() {
	dirs := []string{w.Path}
	for _, part := range w.Parts {
		dirs = append(dirs, filepath.Join(filepath.Dir(w.Path), part))
	}
	size, at := MeasureDirs(dirs...)
	w.SizeMB, w.Modified = float64(size)/(1<<20), at
}

func worldModTime(dir string) time.Time {
	_, at := MeasureDirs(dir)
	return at
}
