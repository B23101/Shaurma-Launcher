package minecraft

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/flight"
)

type gameResult struct {
	versionID string
	vjson     *VersionJSON
}

var gameFlights flight.Group[InstallProgress, gameResult]

func (inst *Installer) runGate() *sync.Mutex {
	if inst.gate != nil {
		return inst.gate
	}
	return &inst.runMu
}

// lockRun чекає своєї черги на спільні теки; скасоване завдання з черги виходить.
func (inst *Installer) lockRun() (func(), error) {
	mu := inst.runGate()
	if !mu.TryLock() {
		inst.reportInstallProgress("loader", 0, "Чекаємо, поки завершиться інше встановлення...")
		for !mu.TryLock() {
			if inst.abort != nil && inst.abort() {
				return nil, ErrInstallCancelled
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	return mu.Unlock, nil
}

// EnsureGame ставить лоадер і Minecraft як спільне завдання: однакова версія качається один раз,
// усі, хто чекає, бачать той самий прогрес, а скасування відписує лише того, хто скасував.
func (inst *Installer) EnsureGame(loader, mcVersion, loaderVersion, javaPath string,
	onProgress InstallProgressFunc, cancelled func() bool) (string, *VersionJSON, error) {
	key := strings.Join([]string{filepath.Clean(inst.baseDir), strings.ToLower(loader), mcVersion, loaderVersion}, "|")
	res, err := gameFlights.Do(key, onProgress, cancelled, func(report func(InstallProgress), aborted func() bool) (gameResult, error) {
		worker := &Installer{
			client: inst.client, baseDir: inst.baseDir, progress: inst.progress, forgeCacheDir: inst.forgeCacheDir,
			installProgress: report, procJava: javaPath, validator: inst.validator, gate: inst.runGate(), abort: aborted,
		}
		worker.verifyExisting.Store(inst.verifyExisting.Load())
		worker.BeginInstallCycle()
		defer worker.EndInstallCycle()
		versionID, err := worker.EnsureLoader(loader, mcVersion, loaderVersion)
		if err != nil {
			return gameResult{}, fmt.Errorf("ensure loader: %w", err)
		}
		vjson, err := worker.EnsureVersion(versionID)
		if err != nil {
			return gameResult{}, fmt.Errorf("ensure version: %w", err)
		}
		return gameResult{versionID, vjson}, nil
	})
	if errors.Is(err, flight.ErrCancelled) {
		return "", nil, ErrInstallCancelled
	}
	if err != nil {
		return "", nil, err
	}
	vjson := *res.vjson
	return res.versionID, &vjson, nil
}
