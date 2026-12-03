// store.go — локальна "книга адрес": зайняті P2P-адреси, які переживають перезапуск лаунчера.
package p2p

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/atomicfile"
	"sort"
	"strings"
	"time"
)

const addressBookFileName = "addresses.json"

// tempBookFileName — окреме сховище тимчасових адрес (tmp0..tmp9, запрошення «у мій світ»).
const tempBookFileName = "temp-addresses.json"

// ClaimedAddress — одна зайнята адреса, яку лаунчер пам'ятає локально.
type ClaimedAddress struct {
	Subdomain  string `json:"subdomain"`
	BaseName   string `json:"baseName"`
	AccountID  string `json:"accountId,omitempty"`
	Label      string `json:"label,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt"`
}

// Address returns the full address to show/share.
func (a ClaimedAddress) Address() string { return a.Subdomain + "." + PlaySuffix }

// addressBook — вміст addresses.json.
type addressBook struct {
	Version   int              `json:"version"`
	Addresses []ClaimedAddress `json:"addresses"`
}

// readBookFile читає один файл книги.
func readBookFile(path string) ([]ClaimedAddress, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("p2p: читання %s: %w", path, err)
	}
	var book addressBook
	if err := json.Unmarshal(data, &book); err != nil {
		return nil, nil
	}
	return book.Addresses, nil
}

// loadAddressBook читає обидва сховища: addresses.json (постійні) і temp-addresses.json (тимчасові).
func loadAddressBook(stateDir string) (*addressBook, error) {
	perm, err := readBookFile(filepath.Join(stateDir, addressBookFileName))
	if err != nil {
		return nil, err
	}
	temp, err := readBookFile(filepath.Join(stateDir, tempBookFileName))
	if err != nil {
		return nil, err
	}
	book := &addressBook{Version: 1}
	seen := make(map[string]bool, len(perm)+len(temp))
	for _, a := range append(perm, temp...) {
		if seen[a.Subdomain] {
			continue
		}
		seen[a.Subdomain] = true
		book.Addresses = append(book.Addresses, a)
	}
	return book, nil
}

// writeBookFile атомарно пише один файл (temp + rename).
func writeBookFile(path string, list []ClaimedAddress) error {
	data, err := json.MarshalIndent(&addressBook{Version: 1, Addresses: list}, "", "  ")
	if err != nil {
		return fmt.Errorf("p2p: серіалізація книги адрес: %w", err)
	}
	if err := atomicfile.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("p2p: запис %s: %w", path, err)
	}
	return nil
}

// save пише книгу атомарно у два окремі файли: постійні → addresses.json, тимчасові → temp-addresses.json.
func (b *addressBook) save(stateDir string) error {
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		return fmt.Errorf("p2p: не вдалося створити %s: %w", stateDir, err)
	}
	var perm, temp []ClaimedAddress
	for _, a := range b.Addresses {
		if IsTempAddress(a) {
			temp = append(temp, a)
		} else {
			perm = append(perm, a)
		}
	}
	if err := writeBookFile(filepath.Join(stateDir, addressBookFileName), perm); err != nil {
		return err
	}
	tempPath := filepath.Join(stateDir, tempBookFileName)
	if len(temp) == 0 {
		if err := os.Remove(tempPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("p2p: видалення %s: %w", tempPath, err)
		}
		return nil
	}
	return writeBookFile(tempPath, temp)
}

// find шукає вже зайняту адресу для цієї пари (базова назва, акаунт).
func (b *addressBook) find(baseName, accountID string) (ClaimedAddress, bool) {
	var best ClaimedAddress
	found := false
	for _, a := range b.Addresses {
		if a.BaseName != baseName || a.AccountID != accountID {
			continue
		}
		if !found || a.CreatedAt > best.CreatedAt {
			best = a
			found = true
		}
	}
	return best, found
}

// upsert додає нову адресу або оновлює наявну з тим самим subdomain.
func (b *addressBook) upsert(a ClaimedAddress) {
	for i := range b.Addresses {
		if b.Addresses[i].Subdomain == a.Subdomain {
			b.Addresses[i] = a
			return
		}
	}
	b.Addresses = append(b.Addresses, a)
}

// remove прибирає адресу (явний Release у lobby).
func (b *addressBook) remove(subdomain string) bool {
	for i := range b.Addresses {
		if strings.EqualFold(b.Addresses[i].Subdomain, subdomain) {
			b.Addresses = append(b.Addresses[:i], b.Addresses[i+1:]...)
			return true
		}
	}
	return false
}

// touch оновлює LastUsedAt наявної адреси.
func (b *addressBook) touch(subdomain string, at time.Time) {
	for i := range b.Addresses {
		if b.Addresses[i].Subdomain == subdomain {
			b.Addresses[i].LastUsedAt = at.UnixMilli()
			return
		}
	}
}

// bind закріплює адресу за конкретним сервером (label) і знімає ту саму мітку з будь-якої іншої адреси.
func (b *addressBook) bind(subdomain, label string) bool {
	found := false
	for i := range b.Addresses {
		if b.Addresses[i].Subdomain == subdomain {
			b.Addresses[i].Label = label
			found = true
			continue
		}
		if label != "" && b.Addresses[i].Label == label {
			b.Addresses[i].Label = ""
		}
	}
	return found
}

// get повертає адресу за subdomain (копію), якщо вона є в книзі.
func (b *addressBook) get(subdomain string) (ClaimedAddress, bool) {
	for _, a := range b.Addresses {
		if a.Subdomain == subdomain {
			return a, true
		}
	}
	return ClaimedAddress{}, false
}

// listAll — усі постійні адреси лаунчера незалежно від акаунта (найновіші спершу).
func (b *addressBook) listAll() []ClaimedAddress {
	out := make([]ClaimedAddress, 0, len(b.Addresses))
	for _, a := range b.Addresses {
		if !IsTempAddress(a) {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Subdomain < out[j].Subdomain
	})
	return out
}

// list повертає адреси цього акаунта (найновіші спершу).
func (b *addressBook) list(accountID string) []ClaimedAddress {
	out := make([]ClaimedAddress, 0, len(b.Addresses))
	for _, a := range b.Addresses {
		if a.AccountID == accountID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Subdomain < out[j].Subdomain
	})
	return out
}
