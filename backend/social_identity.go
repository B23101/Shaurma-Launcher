package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/shaurmaid"
	"shaurma-launcher-backend/internal/social"
)

// socialIdent — хто зараз «я» для соціальної системи.
type socialIdent struct {
	key        string
	launcherID string
}

// currentSocialIdent визначає особистість за активним акаунтом лаунчера й нічим іншим.
func (a *App) currentSocialIdent() socialIdent {
	a.purgeLegacyAccountData()
	acc := a.cfg.ActiveAccount()
	if sanitizeIdentityID(acc.ID) == "" {
		return socialIdent{}
	}
	if _, err := a.shaurmaManager().CellState(acc.ID); err != nil && !errors.Is(err, shaurmaid.ErrStorageUnavailable) {
		return socialIdent{}
	}
	return socialIdent{key: "cell-" + acc.ID, launcherID: acc.ID}
}

func (a *App) socialRequestFor(id socialIdent) social.Requester {
	if id.key == "" {
		return func(string, string, []byte) (*http.Response, error) { return nil, social.ErrNotLoggedIn }
	}
	lid := id.launcherID
	return func(method, path string, body []byte) (*http.Response, error) {
		return a.shaurmaRequest(lid, method, path, body)
	}
}

func (a *App) socialTokenFor(id socialIdent) func() (string, error) {
	if id.key == "" {
		return func() (string, error) { return "", social.ErrNotLoggedIn }
	}
	lid := id.launcherID
	return func() (string, error) { return a.shaurmaToken(lid) }
}

// socialMeFor — мій accountId (з локальної комірки, без мережі).
func (a *App) socialMeFor(id socialIdent) string {
	if id.key == "" {
		return ""
	}
	if c, ok := a.shaurmaCell(id.launcherID); ok {
		return c.AccountID
	}
	return ""
}

// socialKeyDirFor — тека ключів E2E цієї особистості ("" → чат вимкнено).
func (a *App) socialKeyDirFor(id socialIdent) string {
	if id.key == "" {
		return ""
	}
	d := a.socialDirFor(id.launcherID)
	if d == "" {
		return ""
	}
	return filepath.Join(d, "keys")
}

// p2pIdentity — «власник» P2P-адрес: комірка активного акаунта.
func (a *App) p2pIdentity() (string, string, error) {
	id := a.currentSocialIdent()
	if id.key == "" {
		return "", "", errors.New("P2P доступний лише з акаунтом Шаурми — створіть його для цього акаунта")
	}
	c, cerr := a.shaurmaManager().CellState(id.launcherID)
	if errors.Is(cerr, shaurmaid.ErrStorageUnavailable) {
		// Акаунт є, але сховище зараз не читається: просити створити новий — хибно й шкідливо.
		return "", "", errors.New("не вдалося прочитати збережений акаунт Шаурми (сховище тимчасово недоступне) — акаунт не втрачено, перезапустіть лаунчер і спробуйте ще раз")
	}
	if cerr != nil || c.AccountID == "" || strings.TrimSpace(c.Nickname) == "" {
		return "", "", errors.New("акаунт Шаурми пошкоджений — створіть його знову")
	}
	return c.AccountID, strings.TrimSpace(c.Nickname), nil
}

// p2pAuth — JWT і HWID активного акаунта для запитів P2P-лобі.
func (a *App) p2pAuth() (string, string) {
	id := a.currentSocialIdent()
	if id.key == "" {
		return "", ""
	}
	// Разовий збій мережі не має лишати запит до лобі без токена (сервер відповів би 401, і це виглядало б як «немає акаунта»).
	var tok string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 700 * time.Millisecond)
		}
		tok, err = a.shaurmaToken(id.launcherID)
		if err == nil && tok != "" {
			break
		}
		if err != nil && err.Error() != "social:network" {
			break
		}
	}
	if err != nil || tok == "" {
		return "", ""
	}
	return tok, shaurmaHWID()
}
