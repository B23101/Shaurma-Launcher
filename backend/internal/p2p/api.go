// api.go — Wails API-методи P2P-модуля.
package p2p

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strconv"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/launchlog"
)

// ControlURL — запасна адреса Headscale-сервера. Справжню називає сервер у відповіді /p2p/auth-key
// (resolveControlURL), щоб її можна було змінити (порт, домен) без нового релізу лаунчера.
const ControlURL = "https://vpn.shaurma-launcher.org"

// PlaySuffix — суфікс домену, який гравець вводить у Direct Connect: "<адреса>.play.shaurma-launcher.org".
const PlaySuffix = "play.shaurma-launcher.org"

// ClaimResult — стан після спроби застовбити адресу.
type ClaimResult struct {
	Subdomain string `json:"subdomain"`
	Address   string `json:"address"`
	Reused    bool   `json:"reused"`
}

// HostStatus — стан хостингу для фронтенду (одна картка = одна адреса).
type HostStatus struct {
	Active      bool   `json:"active"`
	Subdomain   string `json:"subdomain"`
	Address     string `json:"address"`
	UDPPort     string `json:"udpPort,omitempty"`
	UDPError    string `json:"udpError,omitempty"`
	PlayerCount int    `json:"playerCount"`
	Error       string `json:"error,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
	Access      string `json:"access,omitempty"`
	ActiveCount int    `json:"activeCount"`
	MaxCount    int    `json:"maxCount"`
}

// API — контекст P2P-модуля.
type API struct {
	dataDir string
	token   func() string
	baseURL func() string
	auth    AuthFunc

	mu          sync.Mutex
	hosts       map[string]*HostSession
	ownerSecret string

	book       *addressBook
	bookLoaded bool

	OnHostStopped  func(subdomain, reason string)
	OnDisabledJoin func(address string)
	// VoiceLimit — вибраний гравцем ліміт голосу для сервера на цьому локальному порту.
	VoiceLimit func(localPort string) int

	guest        *GuestService
	guestStarted bool
	guestErr     error
	disabledNote *disabledNotice

	joins   *joinLog
	netSeen netSeen
}

// NewAPI створює P2P API.
func NewAPI(dataDir string, tokenFn, baseURLFn func() string) *API {
	a := &API{
		dataDir: dataDir,
		token:   tokenFn,
		baseURL: baseURLFn,
		hosts:   make(map[string]*HostSession),
	}
	a.joins = newJoinLog(a.stateDir())
	return a
}

// SetAuth підключає джерело JWT+HWID до всіх запитів лобі (виклик App при старті, до першого запиту).
func (a *API) SetAuth(fn AuthFunc) { a.auth = fn }

func (a *API) stateDir() string { return filepath.Join(a.dataDir, ".shaurma", "p2p") }

func (a *API) lobbyClient() *LobbyClient {
	return NewLobbyClient(a.baseURL(), a.token()).WithAuth(a.auth)
}

// ownerSecretValue повертає (і за потреби генерує+зберігає) локальний секрет власника.
func (a *API) ownerSecretValue() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ownerSecret != "" {
		return a.ownerSecret, nil
	}
	secret, err := loadOrCreateOwnerSecret(a.stateDir())
	if err != nil {
		return "", err
	}
	a.ownerSecret = secret
	return secret, nil
}

// bookLocked повертає книгу адрес, читаючи її з диска при першому зверненні.
func (a *API) bookLocked() (*addressBook, error) {
	if a.bookLoaded {
		return a.book, nil
	}
	book, err := loadAddressBook(a.stateDir())
	if err != nil {
		return nil, err
	}
	a.book = book
	a.bookLoaded = true
	return book, nil
}

// saveBookLocked пише книгу на диск.
func (a *API) saveBookLocked() error {
	if a.book == nil {
		return nil
	}
	return a.book.save(a.stateDir())
}

// P2PStatus — стан доступності P2P для UI.
type P2PStatus struct {
	Configured     bool   `json:"configured"`
	RoomDomain     string `json:"roomDomain,omitempty"`
	Reason         string `json:"reason,omitempty"`
	DisabledByUser bool   `json:"disabledByUser"`
	AccountOK      bool   `json:"accountOk"`
	AccountReason  string `json:"accountReason,omitempty"`
}

// GetStatus повертає стан P2P.
func (a *API) GetStatus(disabledByUser bool, accountOK bool, accountReason string) P2PStatus {
	st := P2PStatus{AccountOK: accountOK, AccountReason: accountReason}
	if disabledByUser {
		st.DisabledByUser = true
		st.Reason = "P2P вимкнено в налаштуваннях лаунчера (Налаштування → Основне)"
		return st
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	remote, err := a.lobbyClient().FetchStatus(ctx)
	if err != nil {
		st.Configured = true
		st.RoomDomain = PlaySuffix
		st.Reason = "Не вдалося перевірити стан P2P: " + err.Error()
		return st
	}
	st.Configured = remote.Configured
	st.RoomDomain = remote.RoomDomain
	st.Reason = remote.Reason
	return st
}

// ListClaimedAddresses повертає адреси, зайняті під цим акаунтом.
func (a *API) ListClaimedAddresses(accountID string) []ClaimedAddress {
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return nil
	}
	_ = accountID
	return book.listAll()
}

// ClaimP2PAddress застовблює адресу на основі базової назви.
func (a *API) ClaimP2PAddress(baseName, accountID, label string) (ClaimResult, error) {
	return a.ClaimP2PAddressAccess(baseName, accountID, label, "")
}

// ClaimP2PAddressAccess — те саме з початковим режимом доступу нової адреси (порожньо = типовий).
func (a *API) ClaimP2PAddressAccess(baseName, accountID, label, access string) (ClaimResult, error) {
	if existing, ok := a.findClaimed(baseName, accountID); ok {
		a.mu.Lock()
		busy := a.hostedForOtherLocked(existing, label)
		a.mu.Unlock()
		if busy {
			return ClaimResult{}, errAddressHostedForOther(existing.Subdomain)
		}
		a.bindClaimed(existing.Subdomain, label)
		return ClaimResult{Subdomain: existing.Subdomain, Address: existing.Address(), Reused: true}, nil
	}

	secret, err := a.ownerSecretValue()
	if err != nil {
		return ClaimResult{}, fmt.Errorf("p2p: локальний секрет: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	resp, err := a.lobbyClient().ClaimAddressAccess(ctx, baseName, secret, access)
	if err != nil {
		return ClaimResult{}, err
	}

	now := time.Now().UnixMilli()
	claimed := ClaimedAddress{
		Subdomain:  resp.Subdomain,
		BaseName:   baseName,
		AccountID:  accountID,
		Label:      label,
		CreatedAt:  now,
		LastUsedAt: now,
	}

	a.mu.Lock()
	book, berr := a.bookLocked()
	if berr == nil {
		book.upsert(claimed)
		_ = a.saveBookLocked()
	}
	a.mu.Unlock()

	return ClaimResult{Subdomain: claimed.Subdomain, Address: claimed.Address()}, nil
}

// findClaimed шукає вже зайняту адресу в книзі.
func (a *API) findClaimed(baseName, accountID string) (ClaimedAddress, bool) {
	baseName = strings.ToLower(strings.TrimSpace(baseName))
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return ClaimedAddress{}, false
	}
	return book.find(baseName, accountID)
}

// touchClaimed оновлює LastUsedAt адреси в книзі (при повторному використанні).
func (a *API) touchClaimed(subdomain string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return
	}
	book.touch(subdomain, time.Now())
	_ = a.saveBookLocked()
}

// bindClaimed закріплює адресу за конкретним сервером (label) і оновлює час використання.
func (a *API) bindClaimed(subdomain, label string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return
	}
	book.touch(subdomain, time.Now())
	book.bind(subdomain, label)
	_ = a.saveBookLocked()
}

// AssignClaimedAddress закріплює вже зайняту адресу за конкретним сервером (label).
func (a *API) AssignClaimedAddress(subdomain, label, accountID string) error {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if subdomain == "" {
		return fmt.Errorf("p2p: не вказано адресу")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return err
	}
	addr, ok := book.get(subdomain)
	if !ok {
		return fmt.Errorf("p2p: адреси %s немає у книзі — спочатку застовбіть її", subdomain)
	}
	if IsTempAddress(addr) {
		return fmt.Errorf("p2p: %s — тимчасова адреса запрошення, закріпити її за сервером не можна", subdomain)
	}
	if a.hostedForOtherLocked(addr, label) {
		return errAddressHostedForOther(subdomain)
	}
	book.bind(subdomain, label)
	book.touch(subdomain, time.Now())
	return a.saveBookLocked()
}

// forgetClaimedErr — як forgetClaimed, але повертає помилку збереження книги.
func (a *API) forgetClaimedErr(subdomain string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return fmt.Errorf("p2p: книга адрес недоступна: %w", err)
	}
	if book.remove(subdomain) {
		if err := a.saveBookLocked(); err != nil {
			return fmt.Errorf("p2p: не вдалося зберегти книгу адрес: %w", err)
		}
	}
	return nil
}

// forgetClaimed прибирає адресу з книги (явний Release).
func (a *API) forgetClaimed(subdomain string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	book, err := a.bookLocked()
	if err != nil {
		return
	}
	if book.remove(subdomain) {
		_ = a.saveBookLocked()
	}
}

// StartP2PHost піднімає хостинг LAN-світу на вказаному порту під уже застовбленою адресою.
func (a *API) StartP2PHost(minecraftPort, subdomain string, udpPort int, accountID, ownerName string) (HostStatus, error) {
	if err := validateHostPorts(minecraftPort, udpPort); err != nil {
		return HostStatus{Error: err.Error()}, err
	}
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if subdomain == "" {
		return HostStatus{}, fmt.Errorf("p2p: не вказано адресу — спочатку викличте ClaimP2PAddress")
	}

	a.mu.Lock()
	if _, already := a.hosts[subdomain]; already {
		a.mu.Unlock()
		return HostStatus{}, fmt.Errorf("p2p: %s вже хоститься — спочатку зупиніть її", subdomain)
	}
	if len(a.hosts) >= MaxConcurrentRooms {
		count := len(a.hosts)
		a.mu.Unlock()
		return HostStatus{}, fmt.Errorf("p2p: досягнуто ліміту %d одночасних P2P-серверів (зараз активно: %d) — спочатку зупиніть один із них", MaxConcurrentRooms, count)
	}
	a.mu.Unlock()

	secret, err := a.ownerSecretValue()
	if err != nil {
		return HostStatus{}, fmt.Errorf("p2p: локальний секрет: %w", err)
	}

	session, err := a.startLeasedSession(minecraftPort, subdomain, udpPort, secret, ownerName)
	if err != nil {
		if errors.Is(err, ErrAddressNotFound) {
			fresh, ferr := a.reclaimAddress(subdomain, accountID)
			if ferr != nil {
				return HostStatus{}, err
			}
			session, err = a.startLeasedSession(minecraftPort, fresh, udpPort, secret, ownerName)
			if err != nil {
				return HostStatus{}, err
			}
			subdomain = fresh
		} else {
			return HostStatus{}, err
		}
	}

	a.mu.Lock()
	if _, already := a.hosts[subdomain]; already || len(a.hosts) >= MaxConcurrentRooms {
		a.mu.Unlock()
		session.Close()
		return HostStatus{}, fmt.Errorf("p2p: %s вже хоститься або досягнуто ліміту %d — спробуйте ще раз", subdomain, MaxConcurrentRooms)
	}
	a.hosts[subdomain] = session
	count := len(a.hosts)
	a.mu.Unlock()

	a.touchClaimed(subdomain)

	return HostStatus{
		Active:      true,
		Subdomain:   subdomain,
		Address:     session.Address,
		UDPPort:     session.UDPPort(),
		UDPError:    errString(session.UDPError()),
		Disabled:    session.Disabled,
		Access:      session.Access(),
		ActiveCount: count,
		MaxCount:    MaxConcurrentRooms,
	}, nil
}

// startLeasedSession бере оренду кімнати (host-start) і піднімає хост-сесію з її токеном.
func (a *API) startLeasedSession(minecraftPort, subdomain string, udpPort int, secret, ownerName string) (*HostSession, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	lease, err := a.lobbyClient().HostStart(ctx, subdomain, secret)
	cancel()
	if err != nil {
		if le, ok := AsLobbyError(err); ok && errors.Is(err, ErrRoomBusy) && le.HostName != "" {
			return nil, fmt.Errorf("p2p: кімнату вже хостить %s", le.HostName)
		}
		return nil, err
	}
	token := ""
	if lease.Shared {
		token = lease.SessionToken
	}
	session, err := a.startHostSession(minecraftPort, subdomain, udpPort, secret, ownerName, token)
	if err != nil && token != "" {
		rctx, rcancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = a.lobbyClient().HostStop(rctx, subdomain, token)
		rcancel()
	}
	return session, err
}

// handleHostRevoked — вузол забрав хост-роль: зупиняємо тунель і повідомляємо UI.
func (a *API) handleHostRevoked(s *HostSession, cause error) {
	reason := "lease_lost"
	switch {
	case errors.Is(cause, ErrHostRevoked), errors.Is(cause, ErrOwnerOnly):
		reason = "revoked"
	case errors.Is(cause, ErrRoomBusy):
		reason = "room_busy"
	}
	a.dropHost(s, reason)
}

// RevokeHostByAddress — WS-кадр p2p_host_revoked: негайно зупиняє тунель кімнати (address — з суфіксом або без).
func (a *API) RevokeHostByAddress(address, reason string) {
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" {
		return
	}
	a.mu.Lock()
	var target *HostSession
	for sub, h := range a.hosts {
		if address == sub || address == strings.ToLower(h.Address) || strings.HasPrefix(address, sub+".") {
			target = h
			break
		}
	}
	a.mu.Unlock()
	if target != nil {
		if reason == "" {
			reason = "revoked"
		}
		a.dropHost(target, reason)
	}
}

func (a *API) dropHost(s *HostSession, reason string) {
	a.mu.Lock()
	if cur, ok := a.hosts[s.Subdomain]; !ok || cur != s {
		a.mu.Unlock()
		return
	}
	delete(a.hosts, s.Subdomain)
	cb := a.OnHostStopped
	a.mu.Unlock()
	go func() {
		defer crashguard.Recover("dropHost")
		_ = s.Close()
		if cb != nil {
			cb(s.Subdomain, reason)
		}
	}()
}

// startHostSession — один підйом хост-сесії (auth key + StartHost).
func (a *API) startHostSession(minecraftPort, subdomain string, udpPort int, secret, ownerName, sessionToken string) (*HostSession, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	authKey, err := a.lobbyClient().RequestAuthKey(ctx, "host")
	if err != nil {
		return nil, fmt.Errorf("p2p: не вдалося отримати доступ до мережі: %w", err)
	}

	return StartHost(ctx, HostConfig{
		MinecraftPort: minecraftPort,
		VoiceLimit: func() int {
			if a.VoiceLimit == nil {
				return 0
			}
			return a.VoiceLimit(minecraftPort)
		},
		StateDir:      a.stateDir(),
		ControlURL:    ControlURL,
		AuthKey:       authKey,
		AuthKeyFunc: func(ctx context.Context) (string, error) {
			return a.lobbyClient().RequestAuthKey(ctx, "host")
		},
		LobbyBaseURL:  a.baseURL(),
		LobbyBaseFunc: a.baseURL,
		LobbyToken:    a.token(),
		LobbyAuth:     a.auth,
		Subdomain:     subdomain,
		OwnerSecret:   secret,
		OwnerName:     ownerName,
		UDPPort:       udpPortString(udpPort),
		SessionToken:  sessionToken,
		OnRevoked:     a.handleHostRevoked,
	})
}

// reclaimAddress займає свіжу адресу з тією самою базовою назвою.
func (a *API) reclaimAddress(oldSubdomain, accountID string) (string, error) {
	baseName := baseNameOf(oldSubdomain)
	secret, err := a.ownerSecretValue()
	if err != nil {
		return "", fmt.Errorf("p2p: локальний секрет: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := a.lobbyClient().ClaimAddress(ctx, baseName, secret)
	if err != nil {
		return "", fmt.Errorf("p2p: не вдалося перезайняти адресу: %w", err)
	}

	releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 8*time.Second)
	if rerr := a.lobbyClient().Release(releaseCtx, oldSubdomain, secret); rerr != nil {
		launchlog.Error("p2p-reclaim", "не вдалося звільнити протухлу адресу %s: %v", oldSubdomain, rerr)
	}
	releaseCancel()

	a.mu.Lock()
	book, berr := a.bookLocked()
	if berr == nil {
		book.remove(oldSubdomain)
		now := time.Now().UnixMilli()
		book.upsert(ClaimedAddress{
			Subdomain:  resp.Subdomain,
			BaseName:   baseName,
			AccountID:  accountID,
			CreatedAt:  now,
			LastUsedAt: now,
		})
		_ = a.saveBookLocked()
	}
	a.mu.Unlock()
	return resp.Subdomain, nil
}

// baseNameOf відрізає випадковий цифровий суфікс ("prlool-482917" → "prlool").
func baseNameOf(subdomain string) string {
	if i := strings.LastIndex(subdomain, "-"); i > 0 {
		return subdomain[:i]
	}
	return subdomain
}

// udpPortString — 0 = «не задано» (порожній рядок).
func udpPortString(port int) string {
	if port == 0 {
		return ""
	}
	return strconv.Itoa(port)
}

// validateHostPorts — строга перевірка портів з UI.
func validateHostPorts(minecraftPort string, udpPort int) error {
	mp, err := strconv.Atoi(strings.TrimSpace(minecraftPort))
	if err != nil || mp < 1 || mp > 65535 {
		return fmt.Errorf("p2p: некоректний TCP-порт %q (потрібно 1..65535)", minecraftPort)
	}
	if udpPort < 0 || udpPort > 65535 {
		return fmt.Errorf("p2p: некоректний UDP-порт %d (потрібно 1..65535, 0 = вимкнено)", udpPort)
	}
	return nil
}

// LocalHostPort повертає локальний TCP-порт гри, якщо цю адресу хостить саме цей лаунчер (той самий ПК).
func (a *API) LocalHostPort(subdomain string) (string, bool) {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	defer a.mu.Unlock()
	host, ok := a.hosts[subdomain]
	if !ok || host.LocalPort == "" {
		return "", false
	}
	return host.LocalPort, true
}

// LocalHostUDPPort — UDP-порт голосу, який публікує локальна хост-сесія цієї адреси (той самий ПК).
func (a *API) LocalHostUDPPort(subdomain string) (string, bool) {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	defer a.mu.Unlock()
	host, ok := a.hosts[subdomain]
	if !ok {
		return "", false
	}
	if p := host.UDPPort(); p != "" {
		return p, true
	}
	return "", false
}

func (a *API) hostedForOtherLocked(addr ClaimedAddress, label string) bool {
	if addr.Label == "" || addr.Label == label {
		return false
	}
	_, hosted := a.hosts[strings.ToLower(strings.TrimSpace(addr.Subdomain))]
	return hosted
}

func errAddressHostedForOther(subdomain string) error {
	return fmt.Errorf("p2p: адреса %s зараз працює для іншого сервера — спершу зупини його P2P", subdomain)
}

// HostLocalPort — локальний порт гри, який обслуговує активна хост-сесія цієї адреси ("" — сесії немає).
func (a *API) HostLocalPort(subdomain string) string {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	defer a.mu.Unlock()
	if h, ok := a.hosts[subdomain]; ok {
		return h.LocalPort
	}
	return ""
}

// StopP2PHost закриває конкретну хост-сесію за її subdomain (якщо є).
func (a *API) StopP2PHost(subdomain string) error {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	host, ok := a.hosts[subdomain]
	if !ok {
		a.mu.Unlock()
		return nil
	}
	delete(a.hosts, subdomain)
	a.mu.Unlock()

	return a.stopHostSession(host)
}

// HasActiveSessions — чи лаунчер зараз обслуговує P2P.
func (a *API) HasActiveSessions() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Відкритий тунель без гравців не рахується: його вимкне вихід із лаунчера.
	for _, h := range a.hosts {
		if len(h.Connections()) > 0 {
			return true
		}
	}
	return a.guest != nil && a.guest.hasLiveConns()
}

// StopAllP2PHosts зупиняє усі активні хостингові сесії (закриття лаунчера).
func (a *API) StopAllP2PHosts() error {
	a.mu.Lock()
	hosts := a.hosts
	a.hosts = make(map[string]*HostSession)
	a.mu.Unlock()

	var firstErr error
	for _, host := range hosts {
		if err := a.stopHostSession(host); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// stopHostSession — спершу повідомляємо лобі «IP більше не дійсний», і лише потім гасимо tsnet-ноду.
func (a *API) stopHostSession(host *HostSession) error {
	if host.Subdomain != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		if tok := host.SessionToken(); tok != "" {
			_ = a.lobbyClient().HostStop(ctx, host.Subdomain, tok)
		} else if secret, err := a.ownerSecretValue(); err == nil {
			_ = a.lobbyClient().HostOffline(ctx, host.Subdomain, secret)
		}
		cancel()
	}
	return host.Close()
}

// GetP2PHostStatus повертає стан хостингу для конкретної адреси.
func (a *API) GetP2PHostStatus(subdomain string) HostStatus {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	defer a.mu.Unlock()
	host, ok := a.hosts[subdomain]
	count := len(a.hosts)
	if !ok {
		st := HostStatus{Active: false, Subdomain: subdomain, ActiveCount: count, MaxCount: MaxConcurrentRooms}
		if subdomain != "" {
			st.Address = subdomain + "." + PlaySuffix
		}
		return st
	}
	return HostStatus{
		Active:      true,
		Subdomain:   host.Subdomain,
		Address:     host.Address,
		UDPPort:     host.UDPPort(),
		UDPError:    errString(host.UDPError()),
		Disabled:    host.Disabled,
		Access:      host.Access(),
		PlayerCount: len(host.Connections()),
		ActiveCount: count,
		MaxCount:    MaxConcurrentRooms,
	}
}

// ListP2PHosts повертає стан усіх активних хостингових сесій (мультихостинг).
func (a *API) ListP2PHosts() []HostStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := len(a.hosts)
	out := make([]HostStatus, 0, count)
	for _, host := range a.hosts {
		out = append(out, HostStatus{
			Active:      true,
			Subdomain:   host.Subdomain,
			Address:     host.Address,
			UDPPort:     host.UDPPort(),
			UDPError:    errString(host.UDPError()),
			Disabled:    host.Disabled,
			Access:      host.Access(),
			PlayerCount: len(host.Connections()),
			ActiveCount: count,
			MaxCount:    MaxConcurrentRooms,
		})
	}
	return out
}

// HostConnections повертає список підключень із пінгом і маршрутом для UI хоста.
func (a *API) HostConnections(subdomain string) []HostConnection {
	a.mu.Lock()
	host := a.hosts[strings.ToLower(strings.TrimSpace(subdomain))]
	a.mu.Unlock()
	if host == nil {
		return nil
	}
	return host.connectionsWithRoutes()
}

// P2PUDPStatus — стан UDP-тунелю для UI гостя.
type P2PUDPStatus struct {
	Enabled     bool   `json:"enabled"`
	VoicePort   int    `json:"voicePort"`
	TunnelPort  int    `json:"tunnelPort,omitempty"`
	RoomAddress string `json:"roomAddress,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// SetP2PUDP вмикає/вимикає UDP-тунель голосового чату для гостьової сторони.
func (a *API) SetP2PUDP(enabled bool, voicePort int) error {
	if enabled {
		a.mu.Lock()
		err := a.ensureGuestLocked()
		guest := a.guest
		a.mu.Unlock()
		if err != nil {
			return err
		}
		return guest.SetVoicePort(true, voicePort)
	}

	a.mu.Lock()
	guest := a.guest
	a.mu.Unlock()
	if guest == nil {
		return nil
	}
	return guest.SetVoicePort(false, voicePort)
}

// GetP2PUDPStatus повертає стан UDP-тунелю гостя для UI.
func (a *API) GetP2PUDPStatus() P2PUDPStatus {
	a.mu.Lock()
	guest := a.guest
	a.mu.Unlock()
	if guest == nil {
		return P2PUDPStatus{}
	}

	on, voicePort, tunnelPort := guest.UDPStatus()
	if !on {
		return P2PUDPStatus{Enabled: false, Reason: "голос ще не тунелюється: зайдіть у гру по P2P-адресі — якщо хост публікує UDP, тунель піднімається автоматично"}
	}

	st := P2PUDPStatus{Enabled: true, VoicePort: voicePort, TunnelPort: tunnelPort}
	if room := guest.lastRoomSnapshot(); room != nil && room.HostTailscaleIP != "" && room.UDPPort != "" {
		st.RoomAddress = room.HostTailscaleIP + ":" + room.UDPPort
	} else {
		st.Reason = "голос поки не тунелюється: або хост цього сервера не публікує UDP, або ще не заходили в гру по P2P-адресі"
	}
	return st
}

// ReleaseP2PAddress явно звільняє адресу (гравець видаляє свій сервер).
func (a *API) ReleaseP2PAddress(subdomain string) error {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	if subdomain == "" {
		return fmt.Errorf("p2p: не вказано адресу")
	}

	a.mu.Lock()
	host, hosted := a.hosts[subdomain]
	if hosted {
		delete(a.hosts, subdomain)
	}
	a.mu.Unlock()
	if hosted {
		_ = a.stopHostSession(host)
	}

	if err := a.forgetClaimedErr(subdomain); err != nil {
		return err
	}

	secret, serr := a.ownerSecretValue()
	if serr == nil {
		go func() {
			defer crashguard.Recover("ReleaseP2PAddress")
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = a.lobbyClient().Release(ctx, subdomain, secret)
		}()
	}
	return nil
}

// EnsureP2PGuestService піднімає фоновий гостьовий слухач, якщо він ще не запущений.
func (a *API) EnsureP2PGuestService() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ensureGuestLocked()
}

// ensureGuestLocked — власне запуск.
func (a *API) ensureGuestLocked() error {
	a.stopDisabledNoticeLocked()
	if a.guestStarted {
		if a.guestErr != nil && a.guest != nil {
			a.guestErr = a.guest.Start()
		}
		return a.guestErr
	}
	a.guest = NewGuestService(GuestConfig{
		StateDir:      a.stateDir(),
		ControlURL:    ControlURL,
		PlaySuffix:    PlaySuffix,
		LobbyBaseURL:  a.baseURL(),
		LobbyBaseFunc: a.baseURL,
		LobbyToken:    a.token(),
		LobbyAuth:     a.auth,
		AuthKeyFunc: func(ctx context.Context) (string, error) {
			return a.lobbyClient().RequestAuthKey(ctx, "guest")
		},
		LocalHostPort:    a.LocalHostPort,
		LocalHostUDPPort: a.LocalHostUDPPort,
		Joins:            a.joins,
	})
	a.guestErr = a.guest.Start()
	a.guestStarted = true
	return a.guestErr
}

// StopP2PGuestService зупиняє гостьовий сервіс.
func (a *API) StopP2PGuestService() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopGuestLocked()
}

func (a *API) stopGuestLocked() error {
	guest := a.guest
	a.guest = nil
	a.guestStarted = false
	a.guestErr = nil
	if guest == nil {
		return nil
	}
	return guest.Stop()
}

// SetGuestEnabled застосовує вимикач у налаштуваннях НА ходу.
func (a *API) SetGuestEnabled(enabled bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !enabled {
		err := a.stopGuestLocked()
		a.startDisabledNoticeLocked()
		return err
	}
	return a.ensureGuestLocked()
}

// startDisabledNoticeLocked піднімає автовідповідач на вході P2P (лише коли P2P вимкнено).
func (a *API) startDisabledNoticeLocked() {
	if a.disabledNote != nil {
		return
	}
	d, err := startDisabledNotice(PlaySuffix, func(address string) {
		a.joins.begin("off", address).fail(RejP2PDisabled)
		if cb := a.OnDisabledJoin; cb != nil {
			cb(address)
		}
	})
	if err != nil {
		launchlog.Warn(compGuest, "автовідповідач «P2P вимкнено» не запущено: %v", err)
		return
	}
	a.disabledNote = d
}

func (a *API) stopDisabledNoticeLocked() {
	a.disabledNote.stop()
	a.disabledNote = nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// HostLive — жива картина хоста.
func (a *API) HostLive(subdomain string, withSelfCheck, force bool) HostLive {
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	host := a.hosts[subdomain]
	a.mu.Unlock()
	if host == nil {
		return HostLive{Active: false, Subdomain: subdomain}
	}
	return host.Live(withSelfCheck, force)
}

// RefreshVoiceLimit одразу застосовує новий ліміт до запущеного хоста.
func (a *API) RefreshVoiceLimit(subdomain string) {
	a.mu.Lock()
	host := a.hosts[strings.ToLower(strings.TrimSpace(subdomain))]
	a.mu.Unlock()
	if host == nil {
		return
	}
	host.udpMu.Lock()
	relay := host.udpRelay
	host.udpMu.Unlock()
	if relay != nil {
		host.applyVoiceLimit(relay)
	}
}

// SetHostUDP вмикає/вимикає/перемикає UDP-тунель голосу НА запущеному хості.
func (a *API) SetHostUDP(subdomain string, udpPort int) (HostStatus, error) {
	if udpPort < 0 || udpPort > 65535 {
		return HostStatus{}, fmt.Errorf("p2p: некоректний UDP-порт %d (потрібно 1..65535, 0 = вимкнено)", udpPort)
	}
	subdomain = strings.ToLower(strings.TrimSpace(subdomain))
	a.mu.Lock()
	host := a.hosts[subdomain]
	a.mu.Unlock()
	if host == nil {
		return a.GetP2PHostStatus(subdomain), nil
	}
	if err := host.SetUDP(udpPortString(udpPort)); err != nil {
		return a.GetP2PHostStatus(subdomain), err
	}
	return a.GetP2PHostStatus(subdomain), nil
}
