package minecraft

import (
	"io"
	"os"
	"path/filepath"

	"shaurma-launcher-backend/internal/atomicfile"
)

// sandboxNatives готує теку нативних бібліотек для гри в пісочниці й повертає її шлях.
//
// Гра сама розпаковує туди LWJGL, JNA та Netty, тому їй потрібен запис. Спільна тека версії лишається лише для
// читання: інакше мод з пісочниці міг би підкласти бібліотеку збіркам, які запускаються без неї.
func sandboxNatives(shared, home, version string) (string, error) {
	own := filepath.Join(home, "natives", filepath.Base(version))
	if err := os.MkdirAll(own, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(shared)
	if err != nil {
		return "", err
	}
	// Підтеки спільної теки розпакувала сама гра; у своїй вона створить їх знову.
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		src, dst := filepath.Join(shared, e.Name()), filepath.Join(own, e.Name())
		from, err := e.Info()
		if err != nil {
			return "", err
		}
		if to, err := os.Stat(dst); err == nil && to.Size() == from.Size() && !to.ModTime().Before(from.ModTime()) {
			continue
		}
		if err := atomicfile.WriteVia(dst, func(tmp string) error { return copyPlain(src, tmp) }); err != nil {
			return "", err
		}
	}
	return own, nil
}

func copyPlain(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
