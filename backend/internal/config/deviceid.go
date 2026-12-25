package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// deviceIDFileName — старий шлях сі́лі DeviceID (до переносу в shaurma.json).
const deviceIDFileName = "device-id.txt"

// deviceIDMetaKey — ключ солі DeviceID у shaurma.json (Store.GetMeta/ SetMeta).
const deviceIDMetaKey = "deviceIdSalt"

// legacyDeviceIDPath — запасне розташування файлу ID пристрою, звідки його переносить міграція.
func (m *Manager) legacyDeviceIDPath() string { return filepath.Join(m.ConfigDir(), deviceIDFileName) }

// DeviceID повертає стабільний ідентифікатор цього фізичного пристрою для підрахунку унікальних встановлень лаунчера на сервері.
func (m *Manager) DeviceID() (string, error) {
	salt, err := m.loadOrCreateSalt()
	if err != nil {
		return "", err
	}
	seed := machineSeed()
	sum := sha256.Sum256(append(append([]byte{}, seed...), salt...))
	return hex.EncodeToString(sum[:]), nil
}

// loadOrCreateSalt читає сіль з shaurma.json або генерує нову й зберігає туди.
func (m *Manager) loadOrCreateSalt() ([]byte, error) {
	if m.st != nil {
		if hexSalt, ok, err := m.st.GetMeta(deviceIDMetaKey); err == nil && ok {
			if decoded, derr := hex.DecodeString(strings.TrimSpace(hexSalt)); derr == nil && len(decoded) == 32 {
				return decoded, nil
			}
		}

		if data, err := os.ReadFile(m.legacyDeviceIDPath()); err == nil {
			s := strings.TrimSpace(string(data))
			if decoded, derr := hex.DecodeString(s); derr == nil && len(decoded) == 32 {
				if serr := m.st.SetMeta(deviceIDMetaKey, s); serr == nil {
					_ = os.Remove(m.legacyDeviceIDPath())
				}
				return decoded, nil
			}
		}

		salt := make([]byte, 32)
		if _, err := rand.Read(salt); err != nil {
			return nil, err
		}
		if err := m.st.SetMeta(deviceIDMetaKey, hex.EncodeToString(salt)); err != nil {
			return nil, err
		}
		return salt, nil
	}

	return m.loadOrCreateSaltLegacyFile()
}

func (m *Manager) loadOrCreateSaltLegacyFile() ([]byte, error) {
	path := m.legacyDeviceIDPath()
	if data, err := os.ReadFile(path); err == nil {
		s := strings.TrimSpace(string(data))
		if decoded, derr := hex.DecodeString(s); derr == nil && len(decoded) == 32 {
			return decoded, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(salt)), 0600); err != nil {
		return nil, err
	}
	return salt, nil
}
