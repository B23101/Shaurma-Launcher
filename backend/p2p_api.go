// p2p_api.go — методи App для P2P-модуля ("LAN через інтернет"), викликаються з фронтенду.
package main

import (
	"fmt"
	"log"
	"time"

	"shaurma-launcher-backend/internal/p2p"
)

// p2pDisabled — чи вимкнув користувач P2P у налаштуваннях.
func (a *App) p2pDisabled() bool {
	return a.cfg.GetSettings().DisableP2P
}

// errP2PDisabled — однакова помилка для всіх P2P-дій, коли фічу вимкнено.
func errP2PDisabled() error {
	return fmt.Errorf("P2P вимкнено в налаштуваннях лаунчера (Налаштування → Основне)")
}

// p2pAccountCheck повертає (accountID, ownerName, помилка).
func (a *App) p2pAccountCheck() (string, string, error) {
	return a.p2pIdentity()
}

func (a *App) p2pAccountReason() (bool, string) {
	_, _, err := a.p2pAccountCheck()
	if err == nil {
		return true, ""
	}
	return false, err.Error()
}

// GetP2PStatus повертає стан P2P для UI.
func (a *App) GetP2PStatus() p2p.P2PStatus {
	accountOK, reason := a.p2pAccountReason()
	return a.p2pAPI.GetStatus(a.p2pDisabled(), accountOK, reason)
}

// ClaimP2PAddress застовблює P2P-адресу на основі базової назви.
func (a *App) ClaimP2PAddress(baseName string, label string) (p2p.ClaimResult, error) {
	if a.p2pDisabled() {
		return p2p.ClaimResult{}, errP2PDisabled()
	}
	accountID, _, err := a.p2pAccountCheck()
	if err != nil {
		return p2p.ClaimResult{}, err
	}
	if label != p2p.TempLabel && p2p.IsTempBase(baseName) {
		return p2p.ClaimResult{}, fmt.Errorf("назва «%s» зарезервована для тимчасових запрошень — вибери іншу", baseName)
	}
	return a.p2pAPI.ClaimP2PAddress(baseName, accountID, label)
}

// ListP2PAddresses повертає всі адреси.
func (a *App) ListP2PAddresses() []p2p.ClaimedAddress {
	accountID, _, err := a.p2pAccountCheck()
	if err != nil {
		return nil
	}
	return a.p2pAPI.ListClaimedAddresses(accountID)
}

func (a *App) purgeTempP2PAddresses(budget time.Duration) {
	if a.p2pAPI == nil {
		return
	}
	if n := a.p2pAPI.PurgeTempAddresses(budget); n > 0 {
		log.Printf("p2p: прибрано тимчасових адрес: %d", n)
	}
}

// AssignP2PAddress закріплює одну зі збережених адрес за конкретним сервером (label = id сервера).
func (a *App) AssignP2PAddress(subdomain string, serverID string) error {
	if a.p2pDisabled() {
		return errP2PDisabled()
	}
	accountID, _, err := a.p2pAccountCheck()
	if err != nil {
		return err
	}
	return a.p2pAPI.AssignClaimedAddress(subdomain, serverID, accountID)
}

// StartP2PHost піднімає хостинг LAN-світу на вказаному порту під уже застовбленою адресою.
func (a *App) StartP2PHost(minecraftPort string, subdomain string, udpPort int) (p2p.HostStatus, error) {
	if a.p2pDisabled() {
		return p2p.HostStatus{Error: errP2PDisabled().Error()}, errP2PDisabled()
	}
	accountID, ownerName, err := a.p2pAccountCheck()
	if err != nil {
		return p2p.HostStatus{Error: err.Error()}, err
	}
	st, err := a.p2pAPI.StartP2PHost(minecraftPort, subdomain, udpPort, accountID, ownerName)
	a.remoteOnP2PChanged()
	if err == nil {
		a.notifyIfP2PBlocked()
	}
	return st, err
}

// StopP2PHost зупиняє конкретну хост-сесію за її subdomain.
func (a *App) StopP2PHost(subdomain string) error {
	err := a.p2pAPI.StopP2PHost(subdomain)
	a.remoteOnP2PChanged()
	return err
}

// GetP2PHostStatus повертає стан хостингу для конкретної адреси.
func (a *App) GetP2PHostStatus(subdomain string) p2p.HostStatus {
	if a.p2pAPI == nil {
		return p2p.HostStatus{}
	}
	return a.p2pAPI.GetP2PHostStatus(subdomain)
}

// ListP2PHosts повертає стан усіх активних хостингових сесій (мультихостинг: кілька збірок одночасно).
func (a *App) ListP2PHosts() []p2p.HostStatus {
	if a.p2pAPI == nil {
		return nil
	}
	return a.p2pAPI.ListP2PHosts()
}

// HostP2PConnections повертає, хто зараз під'єднаний до конкретного хоста і з яким пінгом.
func (a *App) HostP2PConnections(subdomain string) []p2p.HostConnection {
	if a.p2pAPI == nil {
		return nil
	}
	return a.p2pAPI.HostConnections(subdomain)
}

// SetP2PUDP вмикає/вимикає UDP-тунель голосового чату для приєднання (гість).
func (a *App) SetP2PUDP(enabled bool, voicePort int) error {
	if a.p2pAPI == nil {
		return nil
	}
	if a.p2pDisabled() && enabled {
		return errP2PDisabled()
	}
	return a.p2pAPI.SetP2PUDP(enabled, voicePort)
}

// GetP2PUDPPref — збережені UDP-налаштування сервера (serverID або "port-N").
func (a *App) GetP2PUDPPref(serverID string) map[string]any {
	if a.p2pDisabled() || a.p2pAPI == nil {
		return map[string]any{"found": false, "enabled": false, "port": 0}
	}
	p, ok := a.p2pAPI.GetUDPPref(serverID)
	return map[string]any{"found": ok, "enabled": p.Enabled, "port": p.Port}
}

// SetP2PUDPPref — постійно зберігає UDP-налаштування сервера (port=0 → «як порт сервера»).
func (a *App) SetP2PUDPPref(serverID string, enabled bool, port int) error {
	if a.p2pDisabled() {
		return errP2PDisabled()
	}
	return a.p2pAPI.SetUDPPref(serverID, enabled, port)
}

// GetP2PUDPStatus — стан UDP-тунелю для UI.
func (a *App) GetP2PUDPStatus() p2p.P2PUDPStatus {
	if a.p2pAPI == nil {
		return p2p.P2PUDPStatus{}
	}
	return a.p2pAPI.GetP2PUDPStatus()
}

// ReleaseP2PAddress явно звільняє адресу (видаляє її з lobby і з локальної книги адрес).
func (a *App) ReleaseP2PAddress(subdomain string) error {
	if a.p2pDisabled() {
		return errP2PDisabled()
	}
	return a.p2pAPI.ReleaseP2PAddress(subdomain)
}

// EnsureP2PGuestService піднімає фоновий гостьовий слухач (127.0.0.2:25565), якщо він ще не запущений.
func (a *App) EnsureP2PGuestService() error {
	if a.p2pAPI == nil {
		return nil
	}
	if a.p2pDisabled() {
		return a.p2pAPI.SetGuestEnabled(false)
	}
	return a.p2pAPI.EnsureP2PGuestService()
}

// applyP2PToggle застосовує вимикач P2P одразу після збереження налаштувань — без перезапуску лаунчера.
func (a *App) applyP2PToggle() {
	if a.p2pAPI == nil {
		return
	}
	enabled := !a.p2pDisabled()
	if err := a.p2pAPI.SetGuestEnabled(enabled); err != nil {
		log.Printf("p2p: застосування вимикача: %v", err)
	}
}

// wireP2PEvents підключає події вузла до UI.
func (a *App) wireP2PEvents() {
	if a.p2pAPI == nil {
		return
	}
	p2p.SetNetworkFailureHandler(func() { a.emit("p2p:network_failure", nil) })
	p2p.SetBaseFailureHandler(func(base string) { vpsPool().MarkBadURL(base) })
	a.p2pAPI.OnJoins(a.onP2PJoins)
	a.p2pAPI.OnHostStopped = func(subdomain, reason string) {
		a.emit("p2p:host_stopped", map[string]string{"subdomain": subdomain, "reason": reason})
	}
	a.p2pAPI.OnDisabledJoin = func(address string) {
		a.emit("p2p:disabled_join", map[string]string{"address": address})
	}
}

// P2PHostStartCohost — співхост запускає хостинг чужої спільної кімнати.
func (a *App) P2PHostStartCohost(minecraftPort, address string, udpPort int) (p2p.HostStatus, error) {
	if a.p2pDisabled() {
		return p2p.HostStatus{Error: errP2PDisabled().Error()}, errP2PDisabled()
	}
	_, ownerName, err := a.p2pAccountCheck()
	if err != nil {
		return p2p.HostStatus{Error: err.Error()}, err
	}
	st, err := a.p2pAPI.StartCohostSession(minecraftPort, address, udpPort, ownerName)
	if err == nil {
		a.notifyIfP2PBlocked()
	}
	return st, err
}

// P2PHostStop — зупинка хостингу (віддає оренду).
func (a *App) P2PHostStop(address string) error { return a.p2pAPI.StopP2PHost(address) }

// P2PSetAccess міняє режим доступу кімнати.
func (a *App) P2PSetAccess(subdomain, access string) error {
	if a.p2pAPI == nil {
		return nil
	}
	return a.p2pAPI.SetAccessMode(subdomain, access)
}

// P2PRoomAccess — поточний режим доступу кімнати.
func (a *App) P2PRoomAccess(subdomain string) string {
	if a.p2pAPI == nil {
		return ""
	}
	access, err := a.p2pAPI.RoomAccess(subdomain)
	if err != nil {
		return ""
	}
	return access
}
func (a *App) P2PKick(address string) (bool, error) { return a.p2pAPI.KickHost(address) }
func (a *App) P2PShared() ([]p2p.SharedRoom, error) { return a.p2pAPI.SharedRooms() }
func (a *App) P2PCohosts(address string) (p2p.CohostList, error) {
	return a.p2pAPI.Cohosts(address)
}
func (a *App) P2PCohostsApply(address string, add, remove []p2p.ACLEntry) (p2p.CohostApplyResult, error) {
	return a.p2pAPI.CohostApply(address, add, remove)
}
func (a *App) P2PACL(address string) (p2p.ACLList, error) { return a.p2pAPI.ACLList(address) }
func (a *App) P2PACLApply(address string, add, remove []p2p.ACLEntry) (p2p.ACLApplyResult, error) {
	return a.p2pAPI.ACLApply(address, add, remove)
}

// SetP2PRejectTexts приймає від фронтенду переклади повідомлень.
func (a *App) SetP2PRejectTexts(texts map[string]string) {
	p2p.SetRejectTexts(texts)
}

// getP2PRejectKeys — ключі повідомлень про відмову (для фронтенду й перевірки перекладів).
func (a *App) getP2PRejectKeys() []string {
	return p2p.RejectKeys()
}
