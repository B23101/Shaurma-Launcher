package shaurmaid

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

var (
)

// Device — пристрій акаунта (екран «Пристрої»).
type Device struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ClientKind     string `json:"clientKind"`
	ClientName     string `json:"clientName"`
	ClientVersion  string `json:"clientVersion"`
	OS             string `json:"os"`
	CreatedAt      int64  `json:"createdAt"`
	LastSeenAt     int64  `json:"lastSeenAt"`
	CreatedIP      string `json:"createdIp"`
	LastIP         string `json:"lastIp"`
	CreatedCountry string `json:"createdCountry"`
	LastCountry    string `json:"lastCountry"`
	Status         string `json:"status"`
	RevokedAt      int64  `json:"revokedAt"`
	RevokeReason   string `json:"revokeReason"`
	Current        bool   `json:"current"`
	Online         bool   `json:"online"`
}

// DeviceList — відповідь екрана «Пристрої».
type DeviceList struct {
	Devices      []Device `json:"devices"`
	Current      string   `json:"current"`
	Max          int      `json:"max"`
	RestoreUntil int64    `json:"restoreUntil"`
}

// RevokeOthersResult — відповідь «Вийти на всіх, крім цього».
type RevokeOthersResult struct {
	Revoked      int   `json:"revoked"`
	RestoreUntil int64 `json:"restoreUntil"`
}

// AuditEvent — подія журналу акаунта.
type AuditEvent struct {
	ID       int64  `json:"id"`
	DeviceID string `json:"deviceId"`
	ActorID  string `json:"actorId"`
	Event    string `json:"event"`
	Detail   string `json:"detail"`
	IP       string `json:"ip"`
	Country  string `json:"country"`
	At       int64  `json:"at"`
}

// authCall — автентифікований запит із перетворенням помилок пристрою.
func (m *Manager) authCall(ctx context.Context, id, method, path string, body, out any) error {
	s, err := m.Session(ctx, id)
	if err != nil {
		return err
	}
	hwid, _ := m.c.HWID.HWID()
	err = m.call(ctx, method, path, body, hwid, s.AccessToken, out)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == 401 && ae.Code == "device_revoked" {
		m.Invalidate(id)
		return ErrDeviceRevoked
	}
	return err
}

// Devices — список пристроїв акаунта.
func (m *Manager) Devices(ctx context.Context, id string) (*DeviceList, error) {
	var out DeviceList
	if err := m.authCall(ctx, id, "GET", "/api/account/devices", nil, &out); err != nil {
		return nil, err
	}
	if out.Devices == nil {
		out.Devices = []Device{}
	}
	return &out, nil
}

func (m *Manager) RenameDevice(ctx context.Context, id, deviceID, name string) error {
	return m.authCall(ctx, id, "POST", "/api/account/devices/rename", map[string]string{"deviceId": deviceID, "name": name}, nil)
}

// RevokeDevice вилучає пристрій.
func (m *Manager) RevokeDevice(ctx context.Context, id, deviceID string, notMe bool) error {
	path := "/api/account/devices/revoke"
	if notMe {
		path = "/api/account/devices/not-me"
	}
	return m.authCall(ctx, id, "POST", path, map[string]string{"deviceId": deviceID}, nil)
}

// RevokeOthers — «Вийти на всіх, крім цього».
func (m *Manager) RevokeOthers(ctx context.Context, id string) (*RevokeOthersResult, error) {
	var out RevokeOthersResult
	if err := m.authCall(ctx, id, "POST", "/api/account/devices/revoke-others", map[string]string{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RestoreDevices — «Повернути пристрої» (10 хв після RevokeOthers).
func (m *Manager) RestoreDevices(ctx context.Context, id string) (int, error) {
	var out struct {
		Restored int `json:"restored"`
	}
	if err := m.authCall(ctx, id, "POST", "/api/account/devices/restore", map[string]string{}, &out); err != nil {
		return 0, err
	}
	return out.Restored, nil
}

// EmergencyReset — «Мій акаунт скомпрометовано».
func (m *Manager) EmergencyReset(ctx context.Context, id string) error {
	return m.authCall(ctx, id, "POST", "/api/account/emergency-reset", map[string]string{}, nil)
}

// Audit — журнал подій акаунта (новіші першими).
func (m *Manager) Audit(ctx context.Context, id string, limit int) ([]AuditEvent, error) {
	q := url.Values{}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/account/audit"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out struct {
		Events []AuditEvent `json:"events"`
	}
	if err := m.authCall(ctx, id, "GET", path, nil, &out); err != nil {
		return nil, err
	}
	if out.Events == nil {
		out.Events = []AuditEvent{}
	}
	return out.Events, nil
}

// DeviceID — id цього пристрою (з локального запису; "" — ще невідомий).
func (m *Manager) DeviceID(id string) string {
	if rec, _, err := m.load(id); err == nil {
		return rec.DeviceID
	}
	return ""
}

