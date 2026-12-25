package worldedit

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// InUse — чи тримає світ відкритим якась гра: вона блокує session.lock.
func InUse(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, "session.lock"), os.O_RDWR, 0)
	if err != nil {
		return !os.IsNotExist(err)
	}
	defer f.Close()
	var ov windows.Overlapped
	h := windows.Handle(f.Fd())
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov); err != nil {
		return true
	}
	_ = windows.UnlockFileEx(h, 0, 1, 0, &ov)
	return false
}
