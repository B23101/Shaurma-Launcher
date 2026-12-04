// lobby_errors.go — типізовані помилки відповідей вузла лобі.
package p2p

import (
	"errors"
	"net/http"
	"strings"
)

// Машинні коди поля error у відповідях вузла.
const (
	CodeRoomBusy        = "p2p_room_busy"
	CodeLeaseRequired   = "p2p_lease_required"
	CodeLeaseLost       = "p2p_lease_lost"
	CodeHostRevoked     = "p2p_host_revoked"
	CodeOwnerOnly       = "p2p_owner_only"
	CodeNotAllowed      = "p2p_not_allowed"
	CodeTunnelDisabled  = "p2p_tunnel_disabled"
	CodeLimitReached    = "p2p_limit_reached"
	CodeAccountRequired = "p2p_account_required"
	CodeBadAccess       = "p2p_bad_access"
)

// Сентінели для errors.Is.
var (
	ErrRoomBusy        = errors.New("p2p: кімнату хостить інший гравець")
	ErrLeaseRequired   = errors.New("p2p: потрібна оренда хоста")
	ErrLeaseLost       = errors.New("p2p: оренду хоста втрачено")
	ErrHostRevoked     = errors.New("p2p: доступ співхоста забрано")
	ErrOwnerOnly       = errors.New("p2p: лише для власника кімнати")
	ErrNotAllowed      = errors.New("p2p: доступ до кімнати заборонено")
	ErrTunnelDisabled  = errors.New("p2p: тунель вимкнено адміністратором")
	ErrLimitReached    = errors.New("p2p: досягнуто ліміт кімнат")
	ErrAccountRequired = errors.New("p2p: потрібен акаунт Шаурми")
)

var codeSentinels = map[string]error{
	CodeRoomBusy: ErrRoomBusy, CodeLeaseRequired: ErrLeaseRequired, CodeLeaseLost: ErrLeaseLost,
	CodeHostRevoked: ErrHostRevoked, CodeOwnerOnly: ErrOwnerOnly, CodeNotAllowed: ErrNotAllowed,
	CodeTunnelDisabled: ErrTunnelDisabled, CodeLimitReached: ErrLimitReached, CodeAccountRequired: ErrAccountRequired,
}

func isTypedCode(code string) bool { _, ok := codeSentinels[code]; return ok }

// LobbyError — помилка відповіді вузла (HTTP ≥ 300).
type LobbyError struct {
	Status   int
	Code     string
	Message  string
	Text     string
	HostName string
	Limit    int
	Scope    string
	Access   string
	Source   string
	Base     string // база лобі, на яку пішов запит
}

// IsGateDenied — 403 без пояснення (порожнє тіло або голе {"error":"Forbidden"}).
func (e *LobbyError) IsGateDenied() bool {
	if e == nil || e.Status != http.StatusForbidden {
		return false
	}
	return (e.Code == "" || strings.EqualFold(e.Code, "forbidden")) &&
		(e.Message == "" || strings.EqualFold(e.Message, "forbidden"))
}

func (e *LobbyError) Error() string { return e.Text }

// Is зіставляє помилку з сентінелами: ErrAddressNotFound (404) і кодами p2p_*.
func (e *LobbyError) Is(target error) bool {
	if target == ErrAddressNotFound {
		return e.Status == http.StatusNotFound
	}
	if s, ok := codeSentinels[e.Code]; ok {
		return target == s
	}
	return false
}

// AsLobbyError витягує *LobbyError з ланцюжка помилок.
func AsLobbyError(err error) (*LobbyError, bool) {
	var le *LobbyError
	if errors.As(err, &le) {
		return le, true
	}
	return nil, false
}
