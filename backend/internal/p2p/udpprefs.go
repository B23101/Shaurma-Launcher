package p2p

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"strings"
)

const udpPrefsFileName = "udp-prefs.json"

// UDPPref — збережені UDP-налаштування одного сервера.
type UDPPref struct {
	Enabled bool `json:"enabled"`
	Port    int  `json:"port"`
	Limit   int  `json:"limit,omitempty"` // сесій голосу: 0 = max-players, -1 = без ліміту, >0 = своє число
}

type udpPrefsFile struct {
	Version int                `json:"version"`
	Servers map[string]UDPPref `json:"servers"`
}

func cleanPrefKey(k string) (string, error) {
	k = strings.TrimSpace(k)
	if k == "" || len(k) > 128 || strings.ContainsAny(k, "\x00\r\n") {
		return "", fmt.Errorf("p2p: некоректний ключ сервера")
	}
	return k, nil
}

func (a *API) readUDPPrefsLocked() udpPrefsFile {
	f := udpPrefsFile{Version: 1, Servers: map[string]UDPPref{}}
	data, err := os.ReadFile(filepath.Join(a.stateDir(), udpPrefsFileName))
	if err != nil {
		return f
	}
	var in udpPrefsFile
	if json.Unmarshal(data, &in) != nil || in.Servers == nil {
		return f
	}
	f.Servers = in.Servers
	return f
}

func (a *API) writeUDPPrefsLocked(f udpPrefsFile) error {
	dir := a.stateDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("p2p: не вдалося створити %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(&f, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, udpPrefsFileName)
	if err := atomicfile.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("p2p: запис %s: %w", path, err)
	}
	return nil
}

// GetUDPPref повертає збережені UDP-налаштування сервера.
func (a *API) GetUDPPref(serverKey string) (UDPPref, bool) {
	k, err := cleanPrefKey(serverKey)
	if err != nil {
		return UDPPref{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.readUDPPrefsLocked().Servers[k]
	return p, ok
}

// SetUDPPref зберігає UDP-налаштування сервера (атомарний запис файлу).
func (a *API) SetUDPPref(serverKey string, enabled bool, port int) error {
	k, err := cleanPrefKey(serverKey)
	if err != nil {
		return err
	}
	if port < 0 || port > 65535 {
		return fmt.Errorf("p2p: UDP-порт поза діапазоном 1–65535")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.readUDPPrefsLocked()
	f.Servers[k] = UDPPref{Enabled: enabled, Port: port, Limit: f.Servers[k].Limit}
	return a.writeUDPPrefsLocked(f)
}

// SetUDPLimit зберігає ліміт голосових сесій, не чіпаючи решту налаштувань.
func (a *API) SetUDPLimit(serverKey string, limit int) error {
	k, err := cleanPrefKey(serverKey)
	if err != nil {
		return err
	}
	if limit < -1 || limit > 10000 {
		return fmt.Errorf("p2p: ліміт голосових підключень має бути 1–10000")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.readUDPPrefsLocked()
	p := f.Servers[k]
	p.Limit = limit
	f.Servers[k] = p
	return a.writeUDPPrefsLocked(f)
}
