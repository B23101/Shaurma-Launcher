package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Позначка «копію зараз відправляють»: мультизбірка складається з кількох копій, і поки йдуть не всі, інший ПК
// отримав би половину.

const (
	busyName = "busy.json"
	// busyStale — позначка без оновлень довше за цей час лишилась від вимкненого ПК і вже нічого не означає.
	busyStale = 5 * time.Minute
	// BusyRenew — як часто її оновлює той, хто відправляє.
	BusyRenew = time.Minute
)

// Busy — хто зараз відправляє копію.
type Busy struct {
	Device     string `json:"device"`
	DeviceName string `json:"deviceName"`
}

// SetBusy ставить або оновлює позначку.
func (r *Repo) SetBusy(ctx context.Context, cloudID string, b Busy) error {
	if err := checkID(cloudID); err != nil {
		return err
	}
	return r.writeJSON(ctx, buildDir(cloudID), busyName, b)
}

// ClearBusy прибирає позначку, якщо її поставив цей пристрій.
func (r *Repo) ClearBusy(ctx context.Context, cloudID, device string) error {
	list, err := r.list(ctx, buildDir(cloudID))
	if err != nil {
		return err
	}
	b, id, err := r.busyIn(ctx, list)
	if err != nil || b == nil || b.Device != device {
		return err
	}
	return r.d.Trash(ctx, id)
}

// Busy — хто зараз відправляє копію; nil — ніхто.
func (r *Repo) Busy(ctx context.Context, cloudID string) (*Busy, error) {
	if err := checkID(cloudID); err != nil {
		return nil, err
	}
	list, err := r.list(ctx, buildDir(cloudID))
	if err != nil {
		return nil, err
	}
	b, _, err := r.busyIn(ctx, list)
	return b, err
}

func (r *Repo) busyIn(ctx context.Context, list []Object) (*Busy, string, error) {
	o, ok := newest(list, busyName)
	if !ok || time.Since(o.Modified) > busyStale {
		return nil, "", nil
	}
	data, err := r.readAll(ctx, o.ID, 1<<16)
	if errors.Is(err, ErrNotFound) {
		return nil, "", nil // прибрали між двома запитами
	}
	if err != nil {
		return nil, "", err
	}
	var b Busy
	if json.Unmarshal(data, &b) != nil || b.Device == "" {
		return nil, "", nil
	}
	return &b, o.ID, nil
}
