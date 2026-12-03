// Package atomicfile пише файли через тимчасовий файл і перейменування, тож ніхто не прочитає недописаний файл.
package atomicfile

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteFile атомарно записує data у path і створює батьківську теку.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// WriteJSONAtomic атомарно записує v у path як JSON з відступами.
func WriteJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(path, data, 0o644)
}

// Rename перейменовує файл. На Windows антивірус чи індексатор може на мить тримати щойно записаний файл,
// тож при «доступ заборонено» спроба повторюється до пів секунди.
func Rename(from, to string) error {
	err := os.Rename(from, to)
	if runtime.GOOS != "windows" {
		return err
	}
	for delay := 10 * time.Millisecond; err != nil && errors.Is(err, fs.ErrPermission) && delay <= 160*time.Millisecond; delay *= 2 {
		time.Sleep(delay)
		err = os.Rename(from, to)
	}
	return err
}

// WriteVia дає write записати файл у path+".part" і лише після успіху ставить його на місце path.
// Якщо запис обірвався чи завершився помилкою, path лишається як був, а .part видаляється.
func WriteVia(path string, write func(tmp string) error) error {
	tmp := path + ".part"
	_ = os.Remove(tmp)
	if err := write(tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
