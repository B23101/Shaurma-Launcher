package servers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/flight"
)

// Спільний кеш ядер: ядро ставиться в окрему теку один раз, а сервери отримують копію.

const coreMetaName = ".core.json"

type coreMeta struct {
	LoaderVer    string       `json:"loaderVer"`
	LaunchConfig LaunchConfig `json:"launchConfig"`
}

var (
	coreCacheDir string
	coreFlights  flight.Group[ServerInstallProgress, coreMeta]
	coreLocks    sync.Map // тека запису -> *sync.RWMutex
)

// SetCoreCacheDir задає теку кешу ядер. Без неї кожен сервер ставить ядро сам.
func SetCoreCacheDir(dir string) { coreCacheDir = dir }

// coreIsPinned — чи однакові параметри завжди означають однакові файли.
// «Остання збірка» (Paper, Purpur, Velocity, лоадер без версії) з часом змінюється.
func coreIsPinned(core, loaderVer string) bool {
	switch core {
	case CoreVanilla:
		return true
	case CoreFabric, CoreQuilt, CoreForge, CoreNeoForge:
		return loaderVer != ""
	}
	return false
}

func installThroughCache(srv *Server, installer coreInstaller, javaPath string, onProgress ServerInstallProgressFunc) (string, LaunchConfig, error) {
	if coreCacheDir == "" {
		return installer.install(context.Background(), srv, javaPath, onProgress)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{srv.Core, srv.MCVersion, srv.LoaderVer}, "|")))
	entry := filepath.Join(coreCacheDir, hex.EncodeToString(sum[:12]))
	lockAny, _ := coreLocks.LoadOrStore(entry, &sync.RWMutex{})
	lock := lockAny.(*sync.RWMutex)

	// deliver копіює готовий запис у теку сервера.
	deliver := func() (coreMeta, error) {
		lock.RLock()
		defer lock.RUnlock()
		var meta coreMeta
		data, err := os.ReadFile(filepath.Join(entry, coreMetaName))
		if err != nil {
			return meta, err
		}
		if err := json.Unmarshal(data, &meta); err != nil {
			return meta, err
		}
		return meta, copyCore(entry, srv.Dir)
	}

	if coreIsPinned(srv.Core, srv.LoaderVer) {
		if meta, err := deliver(); err == nil {
			return meta.LoaderVer, meta.LaunchConfig, nil
		}
	}

	request := *srv
	_, err := coreFlights.Do(entry, onProgress, nil, func(report func(ServerInstallProgress), _ func() bool) (coreMeta, error) {
		if err := os.MkdirAll(coreCacheDir, 0755); err != nil {
			return coreMeta{}, err
		}
		tmp, err := os.MkdirTemp(coreCacheDir, "tmp-")
		if err != nil {
			return coreMeta{}, err
		}
		defer os.RemoveAll(tmp)
		staged := request
		staged.Dir = tmp
		loaderVer, launchConfig, err := installer.install(context.Background(), &staged, javaPath, report)
		if err != nil {
			return coreMeta{}, err
		}
		meta := coreMeta{LoaderVer: loaderVer, LaunchConfig: launchConfig}
		data, err := json.Marshal(meta)
		if err != nil {
			return meta, err
		}
		if err := os.WriteFile(filepath.Join(tmp, coreMetaName), data, 0644); err != nil {
			return meta, err
		}
		lock.Lock()
		defer lock.Unlock()
		if err := os.RemoveAll(entry); err != nil {
			return meta, err
		}
		return meta, os.Rename(tmp, entry)
	})
	if err != nil {
		return "", LaunchConfig{}, err
	}
	meta, err := deliver()
	if err != nil {
		return "", LaunchConfig{}, fmt.Errorf("копіювання ядра з кешу: %w", err)
	}
	return meta.LoaderVer, meta.LaunchConfig, nil
}

// copyCore переносить файли ядра в теку сервера, не чіпаючи налаштувань, які вже там є.
func copyCore(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		name := strings.ToLower(d.Name())
		if name == coreMetaName || strings.HasSuffix(name, ".log") || strings.HasSuffix(name, "-installer.jar") || !d.Type().IsRegular() {
			return nil
		}
		switch name {
		case "eula.txt", "server.properties", "user_jvm_args.txt":
			if _, err := os.Stat(target); err == nil {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyCoreFile(path, target, info.Mode().Perm())
	})
}

func copyCoreFile(from, to string, mode fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
