// lobby.go — HTTP-клієнт лобі-API (Worker /p2p/*), v3.
package p2p

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"shaurma-launcher-backend/internal/creds"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/outage"
)

const lobbyUserAgent = "ShaurmaLauncher/2.0 (+p2p)"

// ErrAddressNotFound — lobby відповів 404.
var ErrAddressNotFound = errors.New("p2p: адресу не знайдено в lobby")

// LobbyClient — тонкий HTTP-клієнт над Worker-ендпоінтами /p2p/*.
type LobbyClient struct {
	baseURL string
	token   string
	hc      *http.Client
	auth    AuthFunc
}

// AuthFunc повертає JWT (Bearer) і HWID пристрою.
type AuthFunc func() (bearer, hwid string)

// WithAuth підключає JWT+HWID до всіх запитів клієнта.
func (c *LobbyClient) WithAuth(fn AuthFunc) *LobbyClient {
	c.auth = fn
	return c
}

func NewLobbyClient(baseURL, token string) *LobbyClient {
	return &LobbyClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		hc:      &http.Client{Timeout: 15 * time.Second},
	}
}

// Status — відповідь GET /p2p/status: чи може P2P взагалі працювати на цьому сервері.
type Status struct {
	Configured bool   `json:"configured"`
	RoomDomain string `json:"roomDomain,omitempty"`
	Reason     string `json:"reason,omitempty"`
	ControlURL string `json:"controlUrl,omitempty"`
}

// FetchStatus питає worker, чи налаштований Headscale.
func (c *LobbyClient) FetchStatus(ctx context.Context) (Status, error) {
	var out Status
	err := c.doJSON(ctx, http.MethodGet, "/p2p/status", nil, &out)
	return out, err
}

// ClaimResponse — успішна відповідь /p2p/claim.
type ClaimResponse struct {
	Subdomain string `json:"subdomain"`
}

// ClaimAddress застовблює нову адресу на основі базової назви.
func (c *LobbyClient) ClaimAddress(ctx context.Context, baseName, ownerSecret string) (ClaimResponse, error) {
	return c.ClaimAddressAccess(ctx, baseName, ownerSecret, "")
}

// ClaimAddressAccess — те саме, але з початковим режимом доступу.
func (c *LobbyClient) ClaimAddressAccess(ctx context.Context, baseName, ownerSecret, access string) (ClaimResponse, error) {
	var out ClaimResponse
	req := map[string]string{"baseName": baseName, "ownerSecret": ownerSecret}
	if access != "" {
		req["access"] = access
	}
	err := c.doJSON(ctx, http.MethodPost, "/p2p/claim", req, &out)
	return out, err
}

// HostUpdateRequest — тіло POST /p2p/host-update.
type HostUpdateRequest struct {
	Subdomain    string  `json:"subdomain"`
	OwnerSecret  string  `json:"ownerSecret"`
	HostIP       string  `json:"ip"`
	HostPort     string  `json:"port"`
	OwnerName    string  `json:"ownerName,omitempty"`
	UDPPort      string  `json:"udpPort,omitempty"`
	RoomCode     string  `json:"roomCode,omitempty"`
	SessionToken string  `json:"sessionToken,omitempty"`
	Access       *string `json:"access,omitempty"`
}

// HostUpdateResponse — відповідь /p2p/host-update.
type HostUpdateResponse struct {
	Address        string `json:"address"`
	Disabled       bool   `json:"disabled,omitempty"`
	Access         string `json:"access,omitempty"`
	LeaseExpiresAt int64  `json:"leaseExpiresAt,omitempty"`
}

// HostUpdate оновлює поточні IP/port під уже застовбленою адресою.
func (c *LobbyClient) HostUpdate(ctx context.Context, req HostUpdateRequest) (HostUpdateResponse, error) {
	var out HostUpdateResponse
	err := c.doJSON(ctx, http.MethodPost, "/p2p/host-update", req, &out)
	return out, err
}

// HostOffline повідомляє лобі, що хостинг зупинено.
func (c *LobbyClient) HostOffline(ctx context.Context, subdomain, ownerSecret string) error {
	return c.HostOfflineLease(ctx, subdomain, ownerSecret, "")
}

// HostOfflineLease — offline зі sessionToken оренди.
func (c *LobbyClient) HostOfflineLease(ctx context.Context, subdomain, ownerSecret, sessionToken string) error {
	req := map[string]any{"subdomain": subdomain, "ownerSecret": ownerSecret, "offline": true}
	if sessionToken != "" {
		req["sessionToken"] = sessionToken
	}
	return c.doJSON(ctx, http.MethodPost, "/p2p/host-update", req, nil)
}

// Release явно звільняє адресу (власник сам вирішив видалити свій сервер).
func (c *LobbyClient) Release(ctx context.Context, subdomain, ownerSecret string) error {
	req := map[string]string{"subdomain": subdomain, "ownerSecret": ownerSecret}
	return c.doJSON(ctx, http.MethodPost, "/p2p/release", req, nil)
}

// RoomInfo — відповідь на приєднання (резолв повної адреси в IP+порт хоста).
type RoomInfo struct {
	HostTailscaleIP string `json:"ip"`
	HostPort        string `json:"port"`
	UDPPort         string `json:"udpPort,omitempty"`
	Ticket          string `json:"ticket,omitempty"`
	TicketExpiresAt int64  `json:"ticketExpiresAt,omitempty"`
	Access          string `json:"access,omitempty"`
	Subdomain       string `json:"-"`
}

// JoinAddress резолвить повну адресу друга.
func (c *LobbyClient) JoinAddress(ctx context.Context, subdomain string) (RoomInfo, error) {
	var out RoomInfo
	path := "/p2p/join/" + strings.ToLower(strings.TrimSpace(subdomain))
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

// authKeyResponse — відповідь POST /p2p/auth-key.
type authKeyResponse struct {
	AuthKey string `json:"authKey"`
	// ControlURL — адреса Headscale, яку називає сам сервер (напр. з нестандартним портом).
	// Якщо її немає, діє вбудована ControlURL.
	ControlURL string `json:"controlUrl"`
}

// RequestAuthKey запитує одноразовий ephemeral Headscale auth key.
func (c *LobbyClient) RequestAuthKey(ctx context.Context, role string) (string, error) {
	var out authKeyResponse
	if err := c.doJSON(ctx, http.MethodPost, "/p2p/auth-key", map[string]string{"role": role}, &out); err != nil {
		return "", err
	}
	if out.AuthKey == "" {
		return "", fmt.Errorf("p2p: lobby повернув порожній auth key")
	}
	rememberServerControlURL(out.ControlURL)
	return out.AuthKey, nil
}

func (c *LobbyClient) doJSON(ctx context.Context, method, path string, body, out any) error {
	return c.doJSONH(ctx, method, path, nil, body, out)
}

// doJSONH — doJSON з додатковими заголовками.
func (c *LobbyClient) doJSONH(ctx context.Context, method, path string, hdr map[string]string, body, out any) error {
	rid := newTraceID("L")
	sw := startWatch()
	tm := &httpTimings{}

	var rd io.Reader
	bodyLog := "—"
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
		bodyLog = snippet(data, 300)
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, tm.clientTrace()), method, c.baseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", lobbyUserAgent)
	creds.Apply(req.Header, c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.auth != nil {
		if bearer, hwid := c.auth(); bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
			if hwid != "" {
				req.Header.Set("X-Shaurma-HWID", hwid)
			}
		}
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}

	launchlog.Debug(compLobby, "[%s] → %s %s%s тіло=%s токен=%s авторизація=%s", rid, method, c.baseURL, path, bodyLog, maskSecret(c.token), describeAuth(req.Header))

	resp, err := c.doWithRetry(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // скасували ми самі, зв'язок тут ні до чого
		}
		wrapped := &noAnswerError{code: outage.OfRequest(err), cause: err}
		launchlog.Error(compLobby, "[%s] ✗ %s %s: ПОМИЛКА ЗАПИТУ за %s: %v | %s  ⇒ %s",
			rid, method, path, sw, err, tm, explainLobbyErr(wrapped))
		return wrapped
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	checkClockSkew(resp.Header, rid)

	if code, failed := outage.OfResponse(resp.StatusCode, data); failed {
		return lobbyOutage(resp, data, code, rid, c.baseURL)
	}
	if resp.StatusCode >= 300 {
		var apiErr struct {
			Error        string `json:"error"`
			ErrorMessage string `json:"errorMessage"`
			HostName     string `json:"hostName"`
			Limit        int    `json:"limit"`
			Scope        string `json:"scope"`
			Access       string `json:"access"`
		}
		_ = json.Unmarshal(data, &apiErr)
		msg := apiErr.ErrorMessage
		if msg == "" {
			msg = apiErr.Error
		}

		var text string
		switch {
		case resp.StatusCode == http.StatusNotFound:
			text = fmt.Sprintf("%s: %s", msg, ErrAddressNotFound.Error())
		case resp.StatusCode == http.StatusTooManyRequests:
			if msg != "" {
				text = "p2p: " + msg
			} else {
				text = "p2p: забагато спроб, зачекайте кілька хвилин і спробуйте ще раз"
			}
		case msg != "":
			text = fmt.Sprintf("p2p: %s (HTTP %d)", msg, resp.StatusCode)
		default:
			text = fmt.Sprintf("p2p: lobby HTTP %d", resp.StatusCode)
		}
		if isTypedCode(apiErr.Error) && apiErr.ErrorMessage != "" && resp.StatusCode != http.StatusTooManyRequests {
			text = "p2p: " + apiErr.ErrorMessage
		}
		if apiErr.Error == CodeLimitReached {
			text += fmt.Sprintf(" [[limit:%s:%d]]", apiErr.Scope, apiErr.Limit)
		}
		rerr := &LobbyError{
			Status: resp.StatusCode, Code: apiErr.Error, Message: msg, Text: text,
			HostName: apiErr.HostName, Limit: apiErr.Limit, Scope: apiErr.Scope,
			Access: apiErr.Access, Base: c.baseURL,
			Source: classifyFailureSource(resp.StatusCode, resp.Header, apiErr.Error, msg),
		}
		launchlog.Warn(compLobby, "[%s] ✗ %s %s → HTTP %d (%s) код=%q повідомлення=%q тіло=%s джерело=%q %s авторизація=[%s] | %s ⇒ %s",
			rid, method, path, resp.StatusCode, sw, apiErr.Error, msg, snippet(data, 400), rerr.Source, edgeInfo(resp.Header), describeAuth(req.Header), tm, explainLobbyErr(rerr))
		return rerr
	}

	lvl := launchlog.Info
	if path == "/p2p/status" {
		lvl = launchlog.Debug
	}
	lvl(compLobby, "[%s] ✓ %s %s → HTTP %d (%s, %s) тіло=%s | %s",
		rid, method, path, resp.StatusCode, sw, fmtBytes(int64(len(data))), snippet(data, 400), tm)

	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		launchlog.Error(compLobby, "[%s] відповідь lobby не є валідним JSON для %s: %v | тіло=%s", rid, path, err, snippet(data, 200))
		return err
	}
	return nil
}
