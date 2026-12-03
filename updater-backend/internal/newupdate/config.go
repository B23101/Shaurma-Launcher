// Package newupdate — нова система оновлень лаунчера (план §5, §5А, §8).
package newupdate

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"shaurma-trust"
)

// Вшиваються при збірці (-ldflags -X shrm-updater-backend/internal/newupdate.<Var>=...).
var (
	RootKeys          = ""
	EmbeddedKeyset    = ""
	EmbeddedKeysetSig = ""
	EmbeddedCert      = ""
)

// Початкові джерела, якщо keyset їх не задає.
const (
	DefaultRepo      = "B23101/Shaurma-Launcher"
	DefaultSignalURL = "https://api.shaurma-launcher.org"
)

// DefaultAssetHosts — куди GitHub перенаправляє завантаження ассетів релізу.
var DefaultAssetHosts = []string{"release-assets.githubusercontent.com", "objects.githubusercontent.com"}

// CertFileName — куди розпаковується сертифікат (тека лаунчера, §3.2).
const CertFileName = "master.cert"

// StateFileName — стан нової системи в теці лаунчера (§13 п.7).
const StateFileName = "update-state.json"

// HealthFileName — backend пише сюди версію після успішного старту (§8.3).
const HealthFileName = "update-health.json"

// AccessFileName — backend пише сюди дані активованого пристрою (без приватного ключа).
const AccessFileName = "access-device.json"

// Enabled — чи зібрано клієнт із root-ключем (нова система активна).
func Enabled() bool { return len(rootKeys()) > 0 }

func rootKeys() []ed25519.PublicKey { return trust.ParsePublicKeys(RootKeys) }

func embeddedKeyset() ([]byte, string, error) {
	if EmbeddedKeyset == "" || EmbeddedKeysetSig == "" {
		return nil, "", errors.New("вшитого keyset немає")
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(EmbeddedKeyset))
	if err != nil {
		return nil, "", err
	}
	return b, EmbeddedKeysetSig, nil
}

func embeddedCert() []byte {
	if EmbeddedCert == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(EmbeddedCert))
	if err != nil {
		return nil
	}
	return b
}

// now — підміняється в тестах.
var now = func() time.Time { return time.Now().UTC() }
