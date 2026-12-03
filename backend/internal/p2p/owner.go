// owner.go — локальний секрет власника іменованого піддомену.
package p2p

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ownerSecretFileName = "owner-secret"

// loadOrCreateOwnerSecret читає існуючий секрет із stateDir.
func loadOrCreateOwnerSecret(stateDir string) (string, error) {
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		return "", fmt.Errorf("p2p: не вдалося створити %s: %w", stateDir, err)
	}
	path := filepath.Join(stateDir, ownerSecretFileName)

	if data, err := os.ReadFile(path); err == nil {
		secret := strings.TrimSpace(string(data))
		if len(secret) >= 32 {
			return secret, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("p2p: читання %s: %w", path, err)
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("p2p: генерація секрету: %w", err)
	}
	secret := hex.EncodeToString(buf)

	if err := os.WriteFile(path, []byte(secret), 0600); err != nil {
		return "", fmt.Errorf("p2p: збереження %s: %w", path, err)
	}
	return secret, nil
}
