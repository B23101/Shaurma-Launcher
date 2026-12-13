package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/model"
)

// authReloginError — зрозуміла для гравця помилка «сесію Microsoft відхилено».
type authReloginError struct {
	cause     error
	username  string // нік акаунта, чия сесія закінчилась ("" — невідомо)
	accountID string // ID акаунта в лаунчері
}

// ReloginMarker — стабільний код у тексті помилки: за ним інтерфейс показує вікно «Увійти знову» замість тосту.
const ReloginMarker = "ms_relogin"

func (e *authReloginError) Error() string {
	who := ""
	if e.username != "" {
		who = " «" + e.username + "»"
	}
	marker := ReloginMarker
	if safeAccountID.MatchString(e.accountID) {
		marker += ":" + e.accountID
	}
	return "Сесія акаунта Microsoft" + who + " закінчилась — увійдіть знову (Налаштування → Акаунти) [" + marker + "]. " +
		"Збірки та світи в безпеці. Причина: " + shortAuthCause(e.cause)
}

var (
	safeAccountID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	authJSONErrRe = regexp.MustCompile(`"error"\s*:\s*"([^"]+)"`)
	authAADSTSRe  = regexp.MustCompile(`AADSTS\d+`)
)

// shortAuthCause стискає відповідь Microsoft (довгий JSON з Trace ID) до коду помилки.
func shortAuthCause(err error) string {
	raw := err.Error()
	var parts []string
	if m := authJSONErrRe.FindStringSubmatch(raw); m != nil {
		parts = append(parts, m[1])
	}
	if m := authAADSTSRe.FindString(raw); m != "" {
		parts = append(parts, m)
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	if r := []rune(raw); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return raw
}

func (e *authReloginError) Unwrap() error { return e.cause }

// wrapRefreshErr перетворює відмову refresh-токена на дружнє повідомлення (акаунт невідомий).
func wrapRefreshErr(ctx string, err error) error {
	return wrapRefreshErrFor(ctx, model.Account{}, err)
}

// wrapRefreshErrFor — те саме, але з акаунтом, якому потрібен повторний вхід: гравець бачить, який саме.
func wrapRefreshErrFor(ctx string, acc model.Account, err error) error {
	if errors.Is(err, auth.ErrRefreshRejected) {
		return &authReloginError{cause: err, username: acc.Username, accountID: acc.ID}
	}
	return fmt.Errorf("%s: %w", ctx, err)
}
