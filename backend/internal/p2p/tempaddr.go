// tempaddr.go — тимчасові адреси (запрошення «у мій світ») НЕ є збереженими.
package p2p

import (
	"context"
	"regexp"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"sync"
	"time"
)

// TempLabel — мітка, з якою тимчасове запрошення бере адресу з книги.
const TempLabel = "temp-invite"

// tmpBaseRe — базові назви tmp1..tmp3, зарезервовані під тимчасові запрошення.
var tmpBaseRe = regexp.MustCompile(`^tmp[0-9]$`)

// IsTempBase — чи зарезервована ця базова назва під тимчасові запрошення.
func IsTempBase(base string) bool {
	return tmpBaseRe.MatchString(strings.ToLower(strings.TrimSpace(base)))
}

// IsTempAddress — чи це адреса тимчасового запрошення (за міткою або за зарезервованою базою).
func IsTempAddress(a ClaimedAddress) bool {
	return a.Label == TempLabel || IsTempBase(a.BaseName)
}

// ReleaseTempAddress звільняє тимчасову адресу: зупиняє хост-сесію, віддає адресу в lobby і прибирає з книги.
func (a *API) ReleaseTempAddress(subdomain string) error {
	return a.ReleaseP2PAddress(subdomain)
}

// PurgeTempAddresses звільняє усі тимчасові адреси з книги.
func (a *API) PurgeTempAddresses(budget time.Duration) int {
	a.mu.Lock()
	book, err := a.bookLocked()
	if err != nil {
		a.mu.Unlock()
		return 0
	}
	var subs []string
	for _, c := range book.Addresses {
		if IsTempAddress(c) {
			subs = append(subs, c.Subdomain)
		}
	}
	a.mu.Unlock()
	if len(subs) == 0 {
		return 0
	}

	var wg sync.WaitGroup
	for _, sub := range subs {
		wg.Add(1)
		go func(sub string) {
			defer crashguard.Recover("PurgeTempAddresses")
			defer wg.Done()
			_ = a.ReleaseTempAddress(sub)
		}(sub)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	select {
	case <-done:
	case <-ctx.Done():
		for _, sub := range subs {
			a.forgetClaimed(sub)
		}
	}
	return len(subs)
}
