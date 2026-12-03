package social

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ChatMessage — одне повідомлення.
type ChatMessage struct {
	ID            int64         `json:"id"`
	From          string        `json:"from"`
	BodyType      string        `json:"bodyType"`
	Ciphertext    string        `json:"ciphertext"`
	Nonce         string        `json:"nonce"`
	CreatedAt     int64         `json:"createdAt"`
	Plaintext     string        `json:"plaintext,omitempty"`
	DecryptFailed bool          `json:"decryptFailed,omitempty"`
	Invite        *ServerInvite `json:"invite,omitempty"`
	ReplyToID     int64         `json:"replyToId,omitempty"`
	EditedAt      int64         `json:"editedAt,omitempty"`
	Reactions     []Reaction    `json:"reactions,omitempty"`
}

// Reaction — одна реакція на повідомлення (By = accountId того, хто відреагував).
type Reaction struct {
	By    string `json:"by"`
	Emoji string `json:"emoji"`
}

// ServerInvite — структуроване запрошення «Зайти на сервер».
type ServerInvite struct {
	ID         string `json:"id"`
	ServerAddr string `json:"serverAddr"`
	PackID     string `json:"packId,omitempty"`
	PackName   string `json:"packName,omitempty"`
	ExpiresAt  int64  `json:"expiresAt"`
	Revoked    bool   `json:"revoked"`
	Active     bool   `json:"active"`
}

// ChatPage — сторінка історії.
type ChatPage struct {
	Messages []ChatMessage `json:"messages"`
	HasMore  bool          `json:"hasMore"`
	Pinned   []ChatMessage `json:"pinned"`
	Reads    []ReadMark    `json:"reads,omitempty"`
}

// ReadMark — акаунт By дочитав діалог до повідомлення UpTo (включно).
type ReadMark struct {
	By   string `json:"by"`
	UpTo int64  `json:"upTo"`
}

// ConversationID повертає канонічний chatId.
func ConversationID(a, b string) (string, error) {
	if !ValidAccountID(a) || !ValidAccountID(b) || a == b {
		return "", ErrBadInput
	}
	if a < b {
		return a + "_" + b, nil
	}
	return b + "_" + a, nil
}

// OtherPartyInChat розбирає chatId і повертає співрозмовника для self ("" якщо self не учасник).
func OtherPartyInChat(chatID, self string) string {
	for i := 0; i < len(chatID); i++ {
		if chatID[i] == '_' {
			left, right := chatID[:i], chatID[i+1:]
			switch self {
			case left:
				if ValidAccountID(right) {
					return right
				}
			case right:
				if ValidAccountID(left) {
					return left
				}
			}
			return ""
		}
	}
	return ""
}

// ChatHistory читає сторінку історії.
func (c *Client) ChatHistory(chatID string, before int64, limit int) (ChatPage, error) {
	if _, err := splitChatID(chatID); err != nil {
		return ChatPage{}, ErrBadInput
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := url.Values{}
	q.Set("limit", itoa(limit))
	if before > 0 {
		q.Set("before", itoa64(before))
	}
	path := "/friends/chat/" + url.PathEscape(chatID) + "?" + q.Encode()

	var r struct {
		Messages []struct {
			ID          int64  `json:"id"`
			FromAccount string `json:"fromAccountId"`
			BodyType    string `json:"bodyType"`
			Ciphertext  string `json:"ciphertext"`
			Nonce       string `json:"nonce"`
			CreatedAt   int64  `json:"createdAt"`
			ReplyToID   int64  `json:"replyToId"`
			EditedAt    int64  `json:"editedAt"`
			Reactions   []struct {
				MessageID int64  `json:"messageId"`
				By        string `json:"by"`
				Emoji     string `json:"emoji"`
			} `json:"reactions"`
			Invite *struct {
				ID         string `json:"id"`
				ServerAddr string `json:"serverAddr"`
				PackID     string `json:"packId"`
				PackName   string `json:"packName"`
				ExpiresAt  int64  `json:"expiresAt"`
				Revoked    bool   `json:"revoked"`
				Active     bool   `json:"active"`
			} `json:"invite"`
		} `json:"messages"`
		HasMore   bool `json:"hasMore"`
		Reactions []struct {
			MessageID int64  `json:"messageId"`
			By        string `json:"by"`
			Emoji     string `json:"emoji"`
		} `json:"reactions"`
	}
	if err := c.call(http.MethodGet, path, nil, &r); err != nil {
		return ChatPage{}, err
	}
	out := ChatPage{Messages: make([]ChatMessage, 0, len(r.Messages)), HasMore: r.HasMore}
	for _, m := range r.Messages {
		if !ValidAccountID(m.FromAccount) {
			continue
		}
		bt := "text"
		if m.BodyType == "server_invite" {
			bt = "server_invite"
		}
		msg := ChatMessage{
			ID: m.ID, From: m.FromAccount, BodyType: bt,
			Ciphertext: m.Ciphertext, Nonce: m.Nonce, CreatedAt: m.CreatedAt, ReplyToID: m.ReplyToID, EditedAt: m.EditedAt,
		}
		for _, rw := range m.Reactions {
			if ValidAccountID(rw.By) && rw.Emoji != "" {
				msg.Reactions = append(msg.Reactions, Reaction{By: rw.By, Emoji: CleanText(rw.Emoji, 64)})
			}
		}
		if m.Invite != nil {
			msg.Invite = &ServerInvite{
				ID: m.Invite.ID, ServerAddr: m.Invite.ServerAddr,
				PackID: CleanText(m.Invite.PackID, 64), PackName: CleanText(m.Invite.PackName, 64),
				ExpiresAt: m.Invite.ExpiresAt, Revoked: m.Invite.Revoked, Active: m.Invite.Active,
			}
		}
		out.Messages = append(out.Messages, msg)
	}
	if len(r.Reactions) > 0 {
		byID := map[int64]int{}
		for i := range out.Messages {
			byID[out.Messages[i].ID] = i
		}
		for _, rw := range r.Reactions {
			if i, ok := byID[rw.MessageID]; ok && ValidAccountID(rw.By) && rw.Emoji != "" {
				out.Messages[i].Reactions = append(out.Messages[i].Reactions, Reaction{By: rw.By, Emoji: CleanText(rw.Emoji, 64)})
			}
		}
	}
	return out, nil
}

// RegisterOwnPublicKey публікує/ротує публічний ключ на Worker.
func (c *Client) RegisterOwnPublicKey(publicKeyB64 string) error {
	if _, err := DecodePublicKey(publicKeyB64); err != nil {
		return ErrBadInput
	}
	return c.call(http.MethodPost, "/friends/key", map[string]string{"publicKey": publicKeyB64}, nil)
}

// FetchPeerPublicKey читає публічний ключ друга (404 → ErrKeyNotFound).
func (c *Client) FetchPeerPublicKey(accountID string) (PublicKey, error) {
	if !ValidAccountID(accountID) {
		return PublicKey{}, ErrBadInput
	}
	var r struct {
		PublicKey string `json:"publicKey"`
	}
	err := c.call(http.MethodGet, "/friends/key/"+url.PathEscape(accountID), nil, &r)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return PublicKey{}, ErrKeyNotFound
		}
		return PublicKey{}, err
	}
	return DecodePublicKey(r.PublicKey)
}

// FetchPeerKeyHistory читає всі опубліковані публічні ключі акаунта (нові першими).
func (c *Client) FetchPeerKeyHistory(accountID string) ([]PublicKey, error) {
	if !ValidAccountID(accountID) {
		return nil, ErrBadInput
	}
	var r struct {
		Keys []struct {
			PublicKey string `json:"publicKey"`
		} `json:"keys"`
	}
	err := c.call(http.MethodGet, "/friends/keys/"+url.PathEscape(accountID), nil, &r)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]PublicKey, 0, len(r.Keys))
	for _, k := range r.Keys {
		if pk, err := DecodePublicKey(k.PublicKey); err == nil {
			out = append(out, pk)
		}
	}
	return out, nil
}

// ErrKeyNotFound — у друга ще немає опублікованого ключа E2E.
var ErrKeyNotFound = errors.New("social:key_not_found")

// splitChatID перевіряє, що chatId — рівно "A_B" з двома валідними accountId.
func splitChatID(chatID string) (string, error) {
	i := strings.IndexByte(chatID, '_')
	if i < 0 || i != strings.LastIndexByte(chatID, '_') {
		return "", ErrBadInput
	}
	a, b := chatID[:i], chatID[i+1:]
	if !ValidAccountID(a) || !ValidAccountID(b) {
		return "", ErrBadInput
	}
	return chatID, nil
}

func itoa(n int) string     { return fmt.Sprintf("%d", n) }
func itoa64(n int64) string { return fmt.Sprintf("%d", n) }

// IncomingMessage — нове повідомлення з WS.
type IncomingMessage struct {
	ChatID     string
	From       string
	BodyType   string
	Ciphertext string
	Nonce      string
	TS         int64
	ID         int64
	ReplyToID  int64
}

// MessageAck — підтвердження, що наше повідомлення лягло в D1 (з id/часом).
type MessageAck struct {
	ClientMessageID string `json:"clientMessageId"`
	ChatID          string `json:"chatId"`
	ID              int64  `json:"id"`
	TS              int64  `json:"ts"`
}

type TypingEvent struct {
	ChatID    string `json:"chatId"`
	AccountID string `json:"accountId"`
}

type ReadEvent struct {
	ChatID        string `json:"chatId"`
	UpToMessageID int64  `json:"upToMessageId"`
}

// DeletedEvent — повідомлення видалено «для всіх» (серіалізується в подію chat:deleted).
type DeletedEvent struct {
	ChatID    string `json:"chatId"`
	MessageID int64  `json:"messageId"`
	By        string `json:"by"`
}

// EditedEvent — автор змінив текст повідомлення (серіалізується в подію chat:edited).
type EditedEvent struct {
	ChatID        string `json:"chatId"`
	MessageID     int64  `json:"messageId"`
	By            string `json:"by"`
	EditedAt      int64  `json:"editedAt"`
	Plaintext     string `json:"plaintext,omitempty"`
	DecryptFailed bool   `json:"decryptFailed,omitempty"`
	Ciphertext    string `json:"-"`
	Nonce         string `json:"-"`
}

// PinsEvent — актуальний повний список закріплених діалогу (подія chat:pins).
type PinsEvent struct {
	ChatID    string        `json:"chatId"`
	Pinned    []ChatMessage `json:"pinned"`
	By        string        `json:"by"`
	Action    string        `json:"action"`
	MessageID int64         `json:"messageId"`
}

// ReactionsEvent — актуальний повний список реакцій одного повідомлення (подія chat:reactions).
type ReactionsEvent struct {
	ChatID    string     `json:"chatId"`
	MessageID int64      `json:"messageId"`
	Reactions []Reaction `json:"reactions"`
	By        string     `json:"by"`
	Emoji     string     `json:"emoji"`
	Action    string     `json:"action"`
}

// ServerInviteEvent — вхідне запрошення «Зайти на сервер» (структуроване, не шифрується — план 1.3.3).
type ServerInviteEvent struct {
	ChatID     string `json:"chatId"`
	From       string `json:"from"`
	ServerAddr string `json:"serverAddr"`
	PackID     string `json:"packId"`
	PackName   string `json:"packName"`
	InviteID   string `json:"inviteId"`
}

// ErrQueueFull — вихідна черга WS переповнена (з'єднання відновлюється).
var ErrQueueFull = errors.New("social:queue_full")

var clientMsgIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func validClientMsgID(s string) bool { return clientMsgIDRe.MatchString(s) }

// serverAddrRe — дзеркало validServerAddr у worker/friends.js: hostname/IPv4 з необов'язковим портом.
var serverAddrRe = regexp.MustCompile(`^[A-Za-z0-9.\-]{1,63}(:\d{1,5})?$`)

func sanitizeServerAddr(s string) (string, bool) {
	s = CleanText(s, 64)
	if !serverAddrRe.MatchString(s) {
		return "", false
	}
	return s, true
}
