package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/crashguard"
)

// Поки копія змінюється, з неї не створюють збірок і її не прибирають: результат вийшов би неповним.

// cloudGroupOf — хмарна мультизбірка, до якої належить збірка: ID її головної копії або власний ID.
func (a *App) cloudGroupOf(kind, id string) string {
	if kind == worldKindPack && a.customPacks != nil {
		if p, ok := a.customPacks.Get(id); ok && p.Multi != nil && !p.Multi.Root {
			own, _ := a.loadLink(kind, id)
			if own != nil && own.Group == "" && own.Base != "" {
				return own.CloudID // відправлено окремою копією
			}
			if root, err := a.loadLink(worldKindPack, p.Multi.Group); err == nil && root != nil {
				return root.CloudID
			}
		}
	}
	if l, err := a.loadLink(kind, id); err == nil && l != nil {
		return l.CloudID
	}
	return ""
}

// sendingHere — хмарні мультизбірки, які зараз оновлює цей лаунчер.
func (a *App) sendingHere() map[string]bool {
	cloudJobs.mu.Lock()
	var keys []string
	for key := range cloudJobs.cancel {
		keys = append(keys, key)
	}
	cloudJobs.mu.Unlock()
	out := map[string]bool{}
	for _, key := range keys {
		kind, id, _ := strings.Cut(key, "/")
		if kind != worldKindPack && kind != worldKindServer {
			continue
		}
		if group := a.cloudGroupOf(kind, id); group != "" {
			out[group] = true
		}
	}
	return out
}

// busyDevice — цей лаунчер. Два лаунчери одного ПК розрізняються за текою даних.
func (a *App) busyDevice() cloud.Busy {
	id, name := a.cloudDevice()
	return cloud.Busy{Device: cloud.HashBytes([]byte(id + "\x00" + a.cfg.Dir()))[:16], DeviceName: name}
}

// busyWith — чому копію зараз не можна брати: "" — вільна. group — ID головної копії її мультизбірки.
func (a *App) busyWith(ctx context.Context, repo *cloud.Repo, group string) (string, error) {
	if a.sendingHere()[group] {
		return worldDeviceName(), nil
	}
	b, err := repo.Busy(ctx, group)
	if err != nil || b == nil || b.Device == a.busyDevice().Device { // власна позначка без роботи лишилась після збою
		return "", err
	}
	return b.DeviceName, nil
}

func (a *App) copyBusyErr(ctx context.Context, repo *cloud.Repo, cloudID string, meta map[string]string) error {
	group := cloudID
	if root := meta[metaVariantOf]; root != "" {
		group = root
	}
	device, err := a.busyWith(ctx, repo, group)
	if err != nil {
		return cloudErr(err)
	}
	if device != "" {
		return fmt.Errorf("ця копія саме оновлюється з «%s» — дочекайтесь завершення", device)
	}
	return nil
}

// installingErr — з копії саме створюється збірка на цьому ПК: змінювати її ще не можна.
func installingErr(cloudID string) error {
	cloudJobs.mu.Lock()
	defer cloudJobs.mu.Unlock()
	if cloudID != "" && cloudJobs.cancel["install/"+cloudID] != nil {
		return errors.New("з цієї копії саме створюється збірка — дочекайтесь завершення")
	}
	return nil
}

// busyMarks тримає позначки «відправляється» для копій однієї черги, щоб їх бачили інші ПК.
type busyMarks struct {
	a      *App
	device cloud.Busy
	mu     sync.Mutex
	marked map[string]*cloud.Repo
	stop   chan struct{}
	once   sync.Once
}

func (a *App) newBusyMarks() *busyMarks {
	m := &busyMarks{a: a, device: a.busyDevice(), marked: map[string]*cloud.Repo{}, stop: make(chan struct{})}
	go func() {
		defer crashguard.Recover("busyMarks")
		tick := time.NewTicker(cloud.BusyRenew)
		defer tick.Stop()
		for {
			select {
			case <-m.stop:
				return
			case <-tick.C:
				m.each(func(ctx context.Context, repo *cloud.Repo, group string) error {
					return repo.SetBusy(ctx, group, m.device)
				})
			}
		}
	}()
	return m
}

// mark ставить позначку на мультизбірку, до якої належить збірка. Першого відправлення ще ніхто не бачить, тому
// позначка йому не потрібна.
func (m *busyMarks) mark(ctx context.Context, kind, id, account string) {
	group := m.a.cloudGroupOf(kind, id)
	m.mu.Lock()
	known := m.marked[group] != nil
	m.mu.Unlock()
	if group == "" || known {
		return
	}
	repo, _, err := m.a.cloudRepo(ctx, account)
	if err == nil {
		err = repo.SetBusy(ctx, group, m.device)
	}
	if err != nil {
		log.Printf("[cloud] позначка відправлення: %v", err) // саме відправлення покаже справжню причину
		return
	}
	m.mu.Lock()
	m.marked[group] = repo
	m.mu.Unlock()
}

func (m *busyMarks) each(fn func(ctx context.Context, repo *cloud.Repo, group string) error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	for group, repo := range m.marked {
		if err := fn(ctx, repo, group); err != nil {
			log.Printf("[cloud] позначка відправлення: %v", err)
		}
	}
}

// clear прибирає позначки. Скасування відправлення цього не зупиняє.
func (m *busyMarks) clear() {
	m.once.Do(func() {
		close(m.stop)
		m.each(func(ctx context.Context, repo *cloud.Repo, group string) error {
			return repo.ClearBusy(ctx, group, m.device.Device)
		})
	})
}

// packSourceErr — чому збірку зараз не можна копіювати: її файли або файли її основ саме змінюються.
func (a *App) packSourceErr(id string) error {
	chain, err := a.ancestors(id)
	if err != nil {
		return err
	}
	for _, p := range chain {
		if err := variantJobErr(p.ID); err != nil {
			return err
		}
		if cloudLockErr("build", p.ID) != nil {
			return fmt.Errorf("«%s» саме синхронізується з хмарою — дочекайтесь завершення", p.Name)
		}
	}
	return nil
}

func (a *App) markBusyEntries(ctx context.Context, repo *cloud.Repo, list []cloud.BuildInfo) map[string]string {
	here, out, own := a.sendingHere(), map[string]string{}, a.busyDevice().Device
	var remote []string
	for _, b := range list {
		if b.Kind != cloud.KindWorld && b.Meta[metaVariantOf] == "" {
			if here[b.ID] {
				out[b.ID] = worldDeviceName()
			} else {
				remote = append(remote, b.ID)
			}
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for part := range slices.Chunk(remote, max(1, (len(remote)+5)/6)) {
		wg.Go(func() {
			for _, id := range part {
				if b, err := repo.Busy(ctx, id); err == nil && b != nil && b.Device != own {
					mu.Lock()
					out[id] = b.DeviceName
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	for _, b := range list {
		if name := out[b.Meta[metaVariantOf]]; name != "" {
			out[b.ID] = name
		}
	}
	return out
}
