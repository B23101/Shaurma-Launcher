package shaurmaid

import (
	"context"
	"time"
)

// HWIDGenerator — апаратний відбиток ПК (sha256 hex, 64 символи).
type HWIDGenerator interface {
	HWID() (string, error)
}

// Identity — довгостроковий ключ комірки.
type Identity struct {
	PublicKey string
	Slot      string
	private   []byte
}

// CryptoService — криптографія акаунта.
type CryptoService interface {
	NewIdentity() (*Identity, error)
	Sign(id *Identity, message string) (string, error)
	SolvePoW(publicKey string, ts int64, bits int) (string, error)
}

// LocalSecureStorage — локальне захищене сховище секретів (OS-кредитне сховище там, де воно є).
type LocalSecureStorage interface {
	Put(key string, value []byte) error
	Get(key string) ([]byte, error)
	Delete(key string) error
}

// Тип акаунта Шаурми (дзеркало accounts.TypeLicensed/TypeUnlicensed на VPS).
const (
	TypeLicensed   = "licensed"
	TypeUnlicensed = "unlicensed"
)

// Cell — публічний вигляд комірки.
type Cell struct {
	AccountID string
	Nickname  string
	Type      string
	UUID      string
	CreatedAt int64
}

// Licensed — акаунт ліцензійного типу (нік заблоковано: лише з Mojang).
func (c *Cell) Licensed() bool { return c != nil && c.Type == TypeLicensed }

// RegisterOpts — що лаунчер повідомляє серверу при створенні акаунта.
type RegisterOpts struct {
	Nickname string
	Provider string
	Type     string
	UUID     string
}

// Pending — «заготовка» комірки до OAuth.
type Pending struct {
	ident *Identity
	nonce string
}

// Nonce — значення nonce для OAuth-запиту (прив'язує id_token до цього ключа).
func (p *Pending) Nonce() string {
	if p == nil {
		return ""
	}
	return p.nonce
}

// Profile — стан акаунта за даними сервера (сторінка профілю).
type Profile struct {
	AccountID          string `json:"accountId"`
	Nickname           string `json:"nickname"`
	Type               string `json:"type"`
	UUID               string `json:"uuid"`
	CreatedAt          int64  `json:"createdAt"`
	NickLocked         bool   `json:"nickLocked"`
	NickChangesLeft    int    `json:"nickChangesLeft"`
	NickResetAt        int64  `json:"nickResetAt,omitempty"`
	Handle             string `json:"handle,omitempty"`
	HandleNextChangeAt int64  `json:"handleNextChangeAt,omitempty"`
	Bio                string `json:"bio,omitempty"`
	Color              string `json:"color,omitempty"`
}

// Session — короткоживуча сесія (access-JWT живе в пам'яті, на диск не пишеться).
type Session struct {
	AccountID   string
	Nickname    string
	AccessToken string
	ExpiresAt   time.Time
	DeviceID    string
}

// IDTokenSource виконує OAuth (лише scope openid) і повертає id_token із заданим nonce.
type IDTokenSource func(ctx context.Context, provider, nonce string) (idToken string, err error)

// AuthManager — керування комірками акаунтів Шаурми.
type AuthManager interface {
	Cell(launcherAccountID string) (*Cell, bool)
	Register(ctx context.Context, launcherAccountID string, opts RegisterOpts, src IDTokenSource) (*Cell, error)
	Prepare() (*Pending, error)
	RegisterWithToken(ctx context.Context, launcherAccountID string, opts RegisterOpts, p *Pending, idToken string) (*Cell, error)
	Session(ctx context.Context, launcherAccountID string) (*Session, error)
	SetNickname(ctx context.Context, launcherAccountID, nickname string) error
	SyncNickname(ctx context.Context, launcherAccountID string) (string, error)
	SetHandle(ctx context.Context, launcherAccountID, handle string) error
	SetProfileStyle(ctx context.Context, launcherAccountID, bio, color string) error
	Profile(ctx context.Context, launcherAccountID string) (*Profile, error)
	Delete(ctx context.Context, launcherAccountID string) error
	Forget(launcherAccountID string) error
}
