// Package social — клієнт соціальної системи Shaurma (фаза 1, лише друзі).
package social

import "time"

// Статуси присутності.
const (
	StatusOnline    = "online"
	StatusAway      = "away"
	StatusInGame    = "in_game"
	StatusOffline   = "offline"
	StatusInvisible = "invisible"
)

// Friend — друг із Worker (/friends/list) + живий стан із VPS.
type Friend struct {
	AccountID string   `json:"accountId"`
	Nickname  string   `json:"nickname"`
	Handle    string   `json:"handle,omitempty"`
	Bio       string   `json:"bio,omitempty"`
	Color     string   `json:"color,omitempty"`
	Since     int64    `json:"since"`
	Presence  Presence `json:"presence"`
}

// Presence — живий стан друга.
type Presence struct {
	Status     string `json:"status"`
	PackName   string `json:"packName,omitempty"`
	PackColor  string `json:"packColor,omitempty"`
	UpdatedAt  int64  `json:"updatedAt"`
	LastSeenAt int64  `json:"lastSeenAt,omitempty"`
}

// Invite — вхідний запит у друзі.
type Invite struct {
	ID            string `json:"id"`
	FromAccountID string `json:"fromAccountId"`
	FromNickname  string `json:"fromNickname"`
	FromHandle    string `json:"fromHandle,omitempty"`
	CreatedAt     int64  `json:"createdAt"`
}

// Privacy — перемикачі приватності, які стосуються саме друзів (розділ 1.8 плану).
type Privacy struct {
	ShowStatusTo  string `json:"showStatusTo"`
	ShowServerTo  string `json:"showServerTo"`
	FriendRequest string `json:"friendRequests"`
	WhoCanMessage string `json:"whoCanMessage"`
}

// DefaultPrivacy — приватність нового акаунта.
func DefaultPrivacy() Privacy {
	return Privacy{ShowStatusTo: "friends", ShowServerTo: "friends", FriendRequest: "everyone", WhoCanMessage: "friends"}
}

// ConnState — стан з'єднання з VPS для індикатора в UI.
type ConnState string

const (
	ConnOff        ConnState = "off"
	ConnConnecting ConnState = "connecting"
	ConnOnline     ConnState = "online"
)

// reauthEvery — змінна лише для тестів.
var reauthEvery = 8 * time.Minute

// Ліміти.
const (
	MaxNicknameLen    = 32
	MaxPackNameLen    = 48
	MaxBioRunes       = 120
	MaxFriends        = 1001
	maxHTTPBody       = 1 << 20
	maxWSFrame        = 256 << 10
	historyTimeout    = 6 * time.Second // далі — HTTP-запасний шлях
	opTimeout         = 15 * time.Second
	httpTimeout       = 15 * time.Second
	wsDialTimeout     = 15 * time.Second
	wsWriteTimeout    = 10 * time.Second
	wsPingEvery       = 25 * time.Second
	wsHelloTimeout    = 10 * time.Second
	backoffMin        = 1 * time.Second
	backoffMax        = 60 * time.Second
	pendingTTL        = 60 * time.Second
	maxOutboundPerSec = 5
)
