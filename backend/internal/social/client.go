package social

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"shaurma-launcher-backend/internal/outage"
)

// Requester виконує авторизований запит до Worker.
type Requester func(method, path string, body []byte) (*http.Response, error)

// Помилки рівня користувача.
var (
	ErrBadInput        = errors.New("social:bad_input")
	ErrNotLoggedIn     = errors.New("social:not_logged_in")
	ErrNotSupported    = errors.New("social:not_supported")
	ErrBudgetExhausted = errors.New("social:budget_exhausted")
	// ErrServerRejected — акаунт Шаурми є на цьому ПК, а сервер його не впізнав (401 на свіжий вхід): збій сервера, а не відсутність акаунта.
	ErrServerRejected error = &sessionErr{code: "server_rejected"}
	// ErrStorageUnavailable — локальне сховище акаунта Шаурми зараз не читається (не «акаунта немає»).
	ErrStorageUnavailable = errors.New("social:storage_unavailable")
	// ErrWrongDevice — сервер каже, що акаунт прив'язаний до іншого ПК.
	ErrWrongDevice error = &sessionErr{code: "wrong_device"}
	// ErrNoHWID — на цьому ПК не вдалося визначити апаратний ідентифікатор.
	ErrNoHWID error = &sessionErr{code: "no_hwid"}
)

// sessionErr — сесії немає з відомої причини: для логіки це ErrNotLoggedIn, для UI — свій код.
type sessionErr struct{ code string }

func (e *sessionErr) Error() string        { return "social:" + e.code }
func (e *sessionErr) Is(target error) bool { return target == ErrNotLoggedIn }

// APIError — відмова Worker із відомим кодом.
type APIError struct {
	Status int
	Code   string
}

func (e *APIError) Error() string { return "social:" + e.Code }

// OutageError — збій зв'язку або сервера у вигляді, який розуміє інтерфейс.
func OutageError(code outage.Code) error { return errors.New("social:" + string(code)) }

// IsNetworkError — запит не дійшов до сервера, тож його варто повторити.
func IsNetworkError(err error) bool {
	code, ok := strings.CutPrefix(err.Error(), "social:")
	return ok && outage.Code(code).Network()
}

// knownCodes — коди з worker/friends.js, які UI вміє показати.
var knownCodes = map[string]bool{
	"account_disabled": true,
	"gone": true, "not_invited": true, "too_many_guests": true, "invalid_account": true,
	"account_not_found": true, "invalid_nickname": true, "invalid_recipient": true,
	"invites_disabled": true, "not_friends_of_friends": true, "rate_limited": true,
	"already_friends": true, "friend_limit_reached": true, "invite_already_pending": true,
	"invalid_handle": true, "user_not_found": true,
	"invite_not_found": true, "invite_not_pending": true, "forbidden": true, "not_friends": true,
	"Unauthorized": true, "Bad Request": true,
	"friends_internal_error": true,
	"key_managed":            true, "device_revoked": true, "key_exists": true, "key_unavailable": true,
	"blocked": true, "block_limit_reached": true,
	"device_limit": true,
	"text_too_long": true, "empty_text": true, "comment_limit": true, "duplicate_comment": true,
	"comment_not_found": true, "bad_emoji": true,
}

// Client — HTTP-клієнт друзів.
type Client struct {
	do     Requester
	budget *Budget
	// batchOffUntil — до цього моменту (unix ms) мікс-запит не пробуємо: вузол його не знає.
	batchOffUntil atomic.Int64
}

func NewClient(do Requester) *Client { return &Client{do: do} }

// WithBudget задає запобіжник денних запитів до Worker.
func (c *Client) WithBudget(b *Budget) *Client {
	if c != nil {
		c.budget = b
	}
	return c
}

// call виконує запит і розбирає JSON у out (може бути nil).
func (c *Client) call(method, path string, in any, out any) error {
	if c == nil || c.do == nil {
		return ErrNotLoggedIn
	}
	if c.budget != nil && !c.budget.Allow() {
		return ErrBudgetExhausted
	}
	var body []byte
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return ErrBadInput
		}
		body = b
	}
	resp, err := c.do(method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBody+1))
	if err != nil {
		return OutageError(outage.OfRequest(err))
	}
	if len(data) > maxHTTPBody {
		return fmt.Errorf("social:response_too_large")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return parseAPIError(resp.StatusCode, data)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("social:bad_response")
	}
	return nil
}

func parseAPIError(status int, data []byte) error {
	var e struct {
		Error string `json:"error"`
	}
	code := "unknown"
	if json.Unmarshal(data, &e) == nil && knownCodes[e.Error] {
		code = e.Error
	}
	if outageCode, failed := outage.OfResponse(status, data); failed && code == "unknown" {
		code = string(outageCode)
	}
	if status == http.StatusUnauthorized {
		if code == "device_revoked" {
			return ErrDeviceRevoked
		}
		return ErrNotLoggedIn
	}
	if status == http.StatusTooManyRequests {
		code = "rate_limited"
	}
	return &APIError{Status: status, Code: code}
}

// ListFriends повертає друзів (без presence — його накладає Presence-клієнт).
func (c *Client) ListFriends() ([]Friend, error) {
	var r struct {
		Friends []struct {
			AccountID string `json:"accountId"`
			Nickname  string `json:"nickname"`
			Handle    string `json:"handle"`
			Since     int64  `json:"since"`
			Bio       string `json:"bio"`
			Color     string `json:"color"`
		} `json:"friends"`
	}
	if err := c.call(http.MethodGet, "/friends/list", nil, &r); err != nil {
		return nil, err
	}
	out := make([]Friend, 0, len(r.Friends))
	for _, f := range r.Friends {
		if !ValidAccountID(f.AccountID) {
			continue
		}
		if len(out) >= MaxFriends {
			break
		}
		nick := CleanText(f.Nickname, MaxNicknameLen)
		if nick == "" {
			nick = "?"
		}
		out = append(out, Friend{AccountID: f.AccountID, Nickname: nick, Handle: SanitizeHandle(f.Handle), Bio: SanitizeBio(f.Bio), Color: SanitizeColor(f.Color), Since: f.Since, Presence: Presence{Status: StatusOffline}})
	}
	return out, nil
}

// ListInvites повертає вхідні запити в друзі.
func (c *Client) ListInvites() ([]Invite, error) {
	var r struct {
		Invites []struct {
			ID            string `json:"id"`
			FromAccountID string `json:"fromAccountId"`
			FromNickname  string `json:"fromNickname"`
			FromHandle    string `json:"fromHandle"`
			CreatedAt     int64  `json:"createdAt"`
		} `json:"invites"`
	}
	if err := c.call(http.MethodGet, "/friends/invites", nil, &r); err != nil {
		return nil, err
	}
	out := make([]Invite, 0, len(r.Invites))
	for _, i := range r.Invites {
		if !ValidInviteID(i.ID) || !ValidAccountID(i.FromAccountID) {
			continue
		}
		nick := CleanText(i.FromNickname, MaxNicknameLen)
		if nick == "" {
			nick = "?"
		}
		out = append(out, Invite{ID: i.ID, FromAccountID: i.FromAccountID, FromNickname: nick, FromHandle: SanitizeHandle(i.FromHandle), CreatedAt: i.CreatedAt})
		if len(out) >= 100 {
			break
		}
	}
	return out, nil
}

// ListSentInvites повертає вихідні запити в друзі, що чекають відповіді.
func (c *Client) ListSentInvites() ([]Invite, error) {
	var r struct {
		Invites []struct {
			ID            string `json:"id"`
			FromAccountID string `json:"fromAccountId"`
			FromNickname  string `json:"fromNickname"`
			FromHandle    string `json:"fromHandle"`
			CreatedAt     int64  `json:"createdAt"`
		} `json:"invites"`
	}
	if err := c.call(http.MethodGet, "/friends/invites/sent", nil, &r); err != nil {
		return nil, err
	}
	out := make([]Invite, 0, len(r.Invites))
	for _, i := range r.Invites {
		if !ValidInviteID(i.ID) || !ValidAccountID(i.FromAccountID) {
			continue
		}
		nick := CleanText(i.FromNickname, MaxNicknameLen)
		if nick == "" {
			nick = "?"
		}
		out = append(out, Invite{ID: i.ID, FromAccountID: i.FromAccountID, FromNickname: nick, FromHandle: SanitizeHandle(i.FromHandle), CreatedAt: i.CreatedAt})
		if len(out) >= 100 {
			break
		}
	}
	return out, nil
}

// SendInvite надсилає запит у друзі за ніком.
func (c *Client) SendInvite(accountID string) error {
	id := strings.ToLower(strings.TrimSpace(accountID))
	if !ValidAccountID(id) {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/invite", map[string]string{"toAccountId": id}, nil)
}

// SendInviteByHandle надсилає запит у друзі за @handle (унікальний, лише точний збіг).
func (c *Client) SendInviteByHandle(handle string) error {
	h, ok := NormalizeHandle(handle)
	if !ok {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/invite", map[string]string{"toHandle": h}, nil)
}

// RespondInvite приймає або відхиляє вхідний запит.
func (c *Client) RespondInvite(inviteID string, accept bool) error {
	if !ValidInviteID(inviteID) {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/invite/"+url.PathEscape(inviteID)+"/resp", map[string]bool{"accept": accept}, nil)
}

// RemoveFriend видаляє дружбу.
func (c *Client) RemoveFriend(accountID string) error {
	if !ValidAccountID(accountID) {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/remove", map[string]string{"friendId": accountID}, nil)
}

// GetPrivacy читає налаштування приватності з Worker.
func (c *Client) GetPrivacy() (Privacy, error) {
	var r struct {
		ShowStatusTo   string `json:"showStatusTo"`
		ShowServerTo   string `json:"showServerTo"`
		FriendRequests string `json:"friendRequests"`
		WhoCanMessage  string `json:"whoCanMessage"`
	}
	err := c.call(http.MethodGet, "/friends/presence-pref", nil, &r)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return Privacy{}, ErrNotSupported
		}
		return Privacy{}, err
	}
	return NormalizePrivacy(Privacy{ShowStatusTo: r.ShowStatusTo, ShowServerTo: r.ShowServerTo, FriendRequest: r.FriendRequests, WhoCanMessage: r.WhoCanMessage}), nil
}

// SetPrivacy зберігає приватність.
func (c *Client) SetPrivacy(p Privacy) error {
	if err := ValidatePrivacy(p); err != nil {
		return err
	}
	if p.WhoCanMessage == "" {
		p.WhoCanMessage = "friends"
	}
	return c.call(http.MethodPost, "/friends/presence-pref", map[string]string{
		"showStatusTo":   p.ShowStatusTo,
		"showServerTo":   p.ShowServerTo,
		"friendRequests": p.FriendRequest,
		"whoCanMessage":  p.WhoCanMessage,
	}, nil)
}

// SetWhoCanAddToGroup — хто може додавати мене в групи: friends (типово) | everyone | nobody.
func (c *Client) SetWhoCanAddToGroup(v string) error {
	if v != "friends" && v != "everyone" && v != "nobody" {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/presence-pref", map[string]string{"whoCanAddToGroup": v}, nil)
}

// AccountIDFromJWT дістає `sub` з access-JWT без перевірки підпису.
func AccountIDFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := b64URLDecode(parts[1])
	if err != nil {
		return ""
	}
	var p struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(raw, &p) != nil || !ValidAccountID(p.Sub) {
		return ""
	}
	return p.Sub
}
