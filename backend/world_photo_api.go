package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/worldedit"
)

// WorldPhotoRequest — знімок ділянки карти: від X0, Z0 до X1, Z1 не включно, у блоках.
type WorldPhotoRequest struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	World string `json:"world"`
	Dim   string `json:"dim"`
	X0    int    `json:"x0"`
	Z0    int    `json:"z0"`
	X1    int    `json:"x1"`
	Z1    int    `json:"z1"`
	// Scale — пікселів на блок.
	Scale int `json:"scale"`
	// Flat — рівні кольори, як на карті, замість текстур блоків.
	Flat bool `json:"flat"`
	// Cut — зріз на висоті Y; без Cut видно все.
	Cut bool `json:"cut"`
	Y   int  `json:"y"`
}

func photoJobKey(kind, id, world string) string { return "photo/" + kind + "/" + id + "/" + world }

// SaveWorldPhoto питає, куди зберегти, і пише знімок у PNG. Прогрес — "world:job" зі stage="photo"; "" — не зберігали.
func (a *App) SaveWorldPhoto(q WorldPhotoRequest) (string, error) {
	area := worldedit.Area{X0: q.X0, Z0: q.Z0, X1: q.X1, Z1: q.Z1}
	if err := worldedit.CheckPhoto(area, q.Scale); err != nil {
		return "", err
	}
	name := q.World + "-" + time.Now().Format("2006-01-02_15-04-05") + ".png"
	path := bridgeDialogSaveFile("Зберегти знімок карти", name, map[string][]string{"PNG (*.png)": {"png"}})
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".png") {
		path += ".png"
	}
	return path, a.writeWorldPhoto(q, area, path)
}

func (a *App) writeWorldPhoto(q WorldPhotoRequest, area worldedit.Area, path string) error {
	_, w, err := a.worldFor(q.Kind, q.ID, q.World)
	if err != nil {
		return err
	}
	d, err := w.Dim(q.Dim)
	if err != nil {
		return err
	}
	ctx, done, err := startJob(photoJobKey(q.Kind, q.ID, q.World))
	if err != nil {
		return err
	}
	defer done()
	maxY := worldedit.NoCut
	if q.Cut {
		maxY = q.Y
	}
	cat, _ := a.blockCatalog(q.Kind, q.ID)
	// Файл з'являється під своєю назвою лише цілим: обірваний знімок не замінить попереднього.
	f, err := os.CreateTemp(filepath.Dir(path), ".shaurma-photo-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	err = w.Photo(ctx, d, area, worldedit.PhotoStyle{Scale: q.Scale, Flat: q.Flat, MaxY: maxY}, cat, f, func(n, total int) {
		a.worldJob(q.Kind, q.ID, q.World, "photo", n, total)
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("знімок скасовано")
	}
	if err != nil {
		return err
	}
	go cat.SaveLooks()
	return os.Rename(f.Name(), path)
}

// CancelWorldPhoto зупиняє знімок.
func (a *App) CancelWorldPhoto(kind, id, world string) {
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cancel := cloudJobs.cancel[photoJobKey(kind, id, world)]; cancel != nil {
		cancel()
	}
}
