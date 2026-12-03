package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/social"
)

// socialWSURL — WebSocket shaurma-social (Cloudflare Tunnel перед VPS).
const socialWSURL = "wss://social.shaurma-launcher.org/ws"

var (
	socialMu  sync.Mutex
	socialSvc *social.Service
	socialKey string
)

// currentSocialKeyLocked — ключ особистості поточного сервісу (під замком).
func (a *App) currentSocialKeyLocked() string {
	socialMu.Lock()
	defer socialMu.Unlock()
	return socialKey
}

// socialService повертає сервіс поточної особистості.
func (a *App) socialService() *social.Service {
	id := a.currentSocialIdent()

	socialMu.Lock()
	if socialSvc != nil && socialKey == id.key {
		svc := socialSvc
		socialMu.Unlock()
		return svc
	}
	old := socialSvc
	svc := social.NewService(social.Deps{
		Request:   a.socialRequestFor(id),
		Token:     a.socialTokenFor(id),
		Me:        func() string { return a.socialMeFor(id) },
		HWID:      shaurmaHWID,
		WSURL:     socialWSURLNow(),
		KeyDir:    a.socialKeyDirFor(id),
		KeyServer: a.chatKeyServerFor(id),
		Emit: func(event string, payload any) {
			a.emit(event, payload)
			if ev, ok := payload.(social.P2PHostRevokedEvent); ok && event == "p2p:host_revoked" && a.p2pAPI != nil {
				a.p2pAPI.RevokeHostByAddress(ev.Address, ev.Reason)
			}
			a.shareOnSocial(event, payload)
			a.notifyFromSocial(event, payload)
			a.taskbarBadgeOnSocial(event, payload)
		},
		Remote: a.remoteHooks(),
		Logf:   func(string, ...any) {},
	})
	st := a.cfg.GetSettings()
	mode := st.PresenceMode
	if mode == "" && st.NotifyDnd {
		mode = "dnd"
	}
	svc.SetManualPresence(mode)
	socialSvc = svc
	socialKey = id.key
	socialMu.Unlock()

	if old != nil {
		old.Stop()
		notifySeenInvites.mu.Lock()
		notifySeenInvites.m = map[string]bool{}
		notifySeenInvites.mu.Unlock()
		a.remoteOnIdentityChanged()
	}
	return svc
}

// startSocialIfLoggedIn запускає соціальну систему, якщо є з-під чого (Microsoft- або Google-особистість).
func (a *App) startSocialIfLoggedIn() {
	if a.currentSocialIdent().key == "" {
		return
	}
	svc := a.socialService()
	if svc.Running() {
		return
	}
	_ = svc.Start()
	go a.remoteSyncShares()
}

// socialOnAccountChanged — активний акаунт лаунчера змінився.
func (a *App) socialOnAccountChanged() {
	go func() {
		defer crashguard.Recover("socialOnAccountChanged")
		st := a.GetFriendsState()
		a.emit("friends:update", st)
	}()
}

// stopSocial — вихід з акаунта: зупинити й стерти стан у памʼяті.
func (a *App) stopSocial() {
	socialMu.Lock()
	svc := socialSvc
	socialMu.Unlock()
	if svc != nil {
		svc.Stop()
	}
	a.taskbarBadgeUpdate(nil)
	a.remoteOnIdentityChanged()
}

func (a *App) socialGameStarted(id, name, color string) {
	if color == "" {
		color = a.packBaseColor(id)
	}
	a.socialService().GameStarted(id, name, color)
}

// packBaseColor — базовий колір збірки.
func (a *App) packBaseColor(id string) string {
	for _, e := range a.packIndexForView() {
		if e.ID == id {
			return e.Color
		}
	}
	if a.customPacks != nil {
		if cp, ok := a.customPacks.Get(id); ok {
			return cp.Color
		}
	}
	return ""
}

func (a *App) socialGameExited(id string) {
	socialMu.Lock()
	svc := socialSvc
	socialMu.Unlock()
	if svc != nil {
		svc.GameExited(id)
	}
}

// GetFriendsState — знімок для UI.
func (a *App) GetFriendsState() social.State {
	a.startSocialIfLoggedIn()
	id := a.currentSocialIdent()
	st := a.socialService().Snapshot()
	if id.key == "" {
		st.LoggedIn = false
		st.Diag = "no_shaurma_account"
		return st
	}
	if st.LoggedIn {
		st.Me = a.socialMeFor(id)
	}
	return st
}

// RefreshFriends — примусове перечитування (кнопка «Оновити»).
func (a *App) RefreshFriends() social.State {
	a.startSocialIfLoggedIn()
	if svc := a.socialService(); svc.Running() {
		svc.Refresh()
	}
	return a.GetFriendsState()
}

// SendFriendInvite — запит у друзі за ID акаунта Шаурми.
func (a *App) SendFriendInvite(accountID string) error {
	a.startSocialIfLoggedIn()
	return a.socialService().SendInvite(accountID)
}

// SendFriendInviteByHandle — запит у друзі за @handle (публічний унікальний ідентифікатор).
func (a *App) SendFriendInviteByHandle(handle string) error {
	a.startSocialIfLoggedIn()
	return a.socialService().SendInviteByHandle(handle)
}

// RespondFriendInvite — прийняти/відхилити вхідний запит.
func (a *App) RespondFriendInvite(inviteID string, accept bool) error {
	return a.socialService().Respond(inviteID, accept)
}

// ListSentFriendInvites — мої вихідні запити в друзі (чекають відповіді).
func (a *App) ListSentFriendInvites() ([]social.Invite, error) {
	return a.socialService().SentInvites()
}

// RemoveFriend — видалити друга.
func (a *App) RemoveFriend(accountID string) error {
	if err := a.socialService().Remove(accountID); err != nil {
		return err
	}
	a.remoteOnFriendRemoved(accountID)
	return nil
}

// SetFriendsPrivacy — зберегти приватність (три «друзівські» перемикачі).
func (a *App) SetFriendsPrivacy(p social.Privacy) error {
	return a.socialService().SetPrivacy(p)
}

// SendChatMessage надсилає повідомлення другові.
func (a *App) SendChatMessage(peerAccountID, text string) (string, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().SendChatMessage(peerAccountID, text)
}

// RetryChatMessage — «Повторити» з тим самим clientMessageId (VPS дедуплікує: дубля не буде).
func (a *App) RetryChatMessage(peerAccountID, text, clientMessageID string) (string, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().SendChatMessageWithID(peerAccountID, text, clientMessageID)
}

// SendChatMessageReply — повідомлення-відповідь на конкретне повідомлення (як у Telegram).
func (a *App) SendChatMessageReply(peerAccountID, text string, replyToID int64) (string, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().SendChatMessageReply(peerAccountID, text, replyToID)
}

// ReactChatMessage — реакція на повідомлення.
func (a *App) ReactChatMessage(peerAccountID string, messageID int64, emoji string) error {
	a.startSocialIfLoggedIn()
	return a.socialService().ReactChatMessage(peerAccountID, messageID, emoji)
}

// GetChatSendState — справжній стан відправки: pending | acked | failed | unknown.
func (a *App) GetChatSendState(clientMessageID string) social.SendState {
	return a.socialService().ChatSendState(clientMessageID)
}

// GetChatHistory повертає сторінку історії (уже розшифровану локально).
func (a *App) GetChatHistory(peerAccountID string, before int64, limit int) (social.ChatPage, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().ChatHistory(peerAccountID, before, limit)
}

// GetChatHistoryAfter — сторінка новіших за after (unix мс) повідомлень, за зростанням.
func (a *App) GetChatHistoryAfter(peerAccountID string, after int64, limit int) (social.ChatPage, error) {
	a.startSocialIfLoggedIn()
	return a.socialService().ChatHistoryAfter(peerAccountID, after, limit)
}

// DeleteChatMessage — видалити своє повідомлення в обох.
func (a *App) DeleteChatMessage(peerAccountID string, messageID int64) error {
	a.startSocialIfLoggedIn()
	return a.socialService().DeleteChatMessage(peerAccountID, messageID)
}

// EditChatMessage — змінити текст свого повідомлення (в обох).
func (a *App) EditChatMessage(peerAccountID string, messageID int64, text string) error {
	a.startSocialIfLoggedIn()
	return a.socialService().EditChatMessage(peerAccountID, messageID, text)
}

// PinChatMessage / UnpinChatMessage — закріпити або відкріпити повідомлення (для обох).
func (a *App) PinChatMessage(peerAccountID string, messageID int64) error {
	a.startSocialIfLoggedIn()
	return a.socialService().PinChatMessage(peerAccountID, messageID, true)
}

func (a *App) UnpinChatMessage(peerAccountID string, messageID int64) error {
	a.startSocialIfLoggedIn()
	return a.socialService().PinChatMessage(peerAccountID, messageID, false)
}

// SendChatTyping — індикатор друку.
func (a *App) SendChatTyping(peerAccountID string) error {
	return a.socialService().SendTyping(peerAccountID)
}

// MarkChatRead — позначити прочитаним до id.
func (a *App) MarkChatRead(peerAccountID string, upToMessageID int64) error {
	return a.socialService().MarkRead(peerAccountID, upToMessageID)
}

// SendChatServerInvite — «Зайти на сервер» у чаті (адреса з P2P-модуля).
func (a *App) SendChatServerInvite(peerAccountID, serverAddr, packID, packName string, ttlMs int64) error {
	return a.socialService().SendServerInvite(peerAccountID, serverAddr, packID, packName, ttlMs)
}

// GroupRequest виконує операцію над групами.
func (a *App) GroupRequest(op string, fields map[string]any) (map[string]any, error) {
	a.startSocialIfLoggedIn()
	raw, err := a.socialService().GroupOp(op, fields)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil, errors.New("некоректна відповідь сервера")
	}
	return out, nil
}

// GroupSendTyping — індикатор друку в групі.
func (a *App) GroupSendTyping(groupID string) error {
	return a.socialService().GroupTyping(groupID)
}

// SetWhoCanAddToGroup — приватність: хто може додавати мене в групи (friends | everyone | nobody).
func (a *App) SetWhoCanAddToGroup(v string) error {
	return a.socialService().SetWhoCanAddToGroup(v)
}

// notifySeenInvites — запрошення, про які ми вже повідомили (щоб повторне friends:update не спамило тостами).
var notifySeenInvites = struct {
	mu sync.Mutex
	m  map[string]bool
}{m: map[string]bool{}}

// currentSocialService — існуючий сервіс або nil (без створення).
func currentSocialService() *social.Service {
	socialMu.Lock()
	defer socialMu.Unlock()
	return socialSvc
}

// socialView — що користувач зараз дивиться у лаунчері: відкрита шухляда «Друзі» і, можливо, конкретний діалог.
var socialView = struct {
	mu     sync.Mutex
	drawer bool
	peer   string
}{}

// SetSocialView — фронтенд повідомляє, чи відкрита шухляда «Друзі» і з ким відкритий діалог (порожньо — список).
func (a *App) SetSocialView(drawerOpen bool, peerAccountID string) {
	socialView.mu.Lock()
	socialView.drawer, socialView.peer = drawerOpen, peerAccountID
	socialView.mu.Unlock()
}

// socialViewCovers — чи користувач просто зараз бачить цю подію на екрані лаунчера.
func socialViewCovers(peerAccountID string) bool {
	if !notifyMainActive.Load() {
		return false
	}
	socialView.mu.Lock()
	defer socialView.mu.Unlock()
	if !socialView.drawer {
		return false
	}
	if peerAccountID == "" {
		return true
	}
	return socialView.peer == peerAccountID
}

// socialWindowActive — активність головного вікна → статус «відійшов» (internal/social).
func (a *App) socialWindowActive(active bool) {
	if socialIdleSupported() {
		return
	}
	if svc := currentSocialService(); svc != nil {
		svc.SetWindowActive(active)
	}
}

// notifyFromSocial — розподіл подій соціальної системи на тости віджета.
func (a *App) notifyFromSocial(event string, payload any) {
	if event == "group:event" {
		a.notifyGroupEvent(payload)
		return
	}
	if !a.notificationsAllowed() {
		return
	}
	switch event {
	case "chat:message":
		ev, ok := payload.(social.ChatEvent)
		if !ok || ev.ChatID == "" || ev.From == "" {
			return
		}
		if ev.BodyType != "" && ev.BodyType != "text" {
			return
		}
		if ev.DecryptFailed || ev.Plaintext == "" {
			return
		}
		if shareIsControlText(ev.Plaintext) {
			return
		}
		if socialViewCovers(ev.From) {
			return
		}
		if a.isChatMuted(ev.From) {
			return
		}
		nick := a.socialNickname(ev.From)
		if nick == "" {
			nick = a.strangerNickname(ev.From)
		}
		if nick == "" {
			return
		}
		if rp, handled := a.richChatPayload(ev, nick); handled {
			if rp.Event != "" {
				a.pushNotify(rp)
			}
			return
		}
		a.pushNotify(NotifyPayload{
			Kind:      "chat",
			Title:     nick,
			Body:      notifyPreviewText(ev.Plaintext),
			AccountID: ev.From,
			TS:        ev.TS,
			ID:        fmt.Sprintf("chat-%d", ev.ID),
		})

	case "chat:server_invite":
		ev, ok := payload.(social.ServerInviteEvent)
		if !ok || ev.From == "" || ev.ServerAddr == "" || socialViewCovers(ev.From) || a.isChatMuted(ev.From) {
			return
		}
		if svc := currentSocialService(); svc != nil && svc.Snapshot().Me == ev.From {
			return
		}
		if nick := a.socialNickname(ev.From); nick != "" {
			go a.notifyServerInvite(ev, nick)
		}

	case "profile:activity":
		ev, ok := payload.(social.ProfileActivityEvent)
		if !ok || ev.From == "" || (ev.Kind != "comment" && ev.Kind != "reaction") {
			return
		}
		if !a.cfg.GetSettings().NotifyProfileActivity {
			return
		}
		if !notifyThrottleAllow("profile:"+ev.Kind+":"+ev.From, 15*time.Second) {
			return
		}
		nick := a.socialNickname(ev.From)
		if nick == "" {
			return
		}
		p := NotifyPayload{
			Kind:      "event",
			Event:     "profile_" + ev.Kind,
			Title:     nick,
			AccountID: ev.From,
			TS:        time.Now().UnixMilli(),
			ID:        fmt.Sprintf("profile-%s-%d-%s-%d", ev.Kind, ev.CommentID, ev.From, time.Now().UnixMilli()),
		}
		if ev.Kind == "comment" {
			p.Body = notifyPreviewText(ev.Text)
		} else {
			p.Body = ev.Emoji
			p.Sub = notifyPreviewText(ev.Text)
		}
		a.pushNotify(p)

	case "friends:update":
		st, ok := payload.(social.State)
		if !ok {
			return
		}
		covered := socialViewCovers("")
		notifySeenInvites.mu.Lock()
		for _, inv := range st.Invites {
			if notifySeenInvites.m[inv.ID] {
				continue
			}
			notifySeenInvites.m[inv.ID] = true
			if covered {
				continue
			}
			nick := cleanNotifyText(inv.FromNickname)
			if nick == "" {
				nick = inv.FromAccountID
			}
			a.pushNotify(NotifyPayload{
				Kind:      "invite",
				Event:     "friend_request",
				Title:     nick,
				Body:      "",
				AccountID: inv.FromAccountID,
				Ref:       inv.ID,
				TS:        inv.CreatedAt,
				ID:        "invite-" + inv.ID,
			})
		}
		live := make(map[string]bool, len(st.Invites))
		for _, inv := range st.Invites {
			live[inv.ID] = true
		}
		for id := range notifySeenInvites.m {
			if !live[id] {
				delete(notifySeenInvites.m, id)
			}
		}
		notifySeenInvites.mu.Unlock()
	}
}

// socialNickname — нік друга за accountId або "" якщо це не друг.
func (a *App) socialNickname(accountID string) string {
	svc := currentSocialService()
	if svc == nil || accountID == "" {
		return ""
	}
	st := svc.Snapshot()
	for _, f := range st.Friends {
		if f.AccountID == accountID {
			return cleanNotifyText(f.Nickname)
		}
	}
	return ""
}

// cleanNotifyText — мінімальна санітизація для тоста.
func cleanNotifyText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f,
			r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e,
			r >= 0x2066 && r <= 0x2069, r == 0xfeff:
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// notifyPreviewText — текст для тоста.
func notifyPreviewText(plain string) string {
	lines := strings.Split(strings.TrimSpace(plain), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasPrefix(last, "https://") || !strings.Contains(last, "#shaurma=") {
		return plain
	}
	bare := last[:strings.Index(last, "#shaurma=")]
	bare = strings.TrimRight(bare, "/")
	slug := bare[strings.LastIndex(bare, "/")+1:]
	if slug == "" || len(slug) > 64 {
		return plain
	}
	return "\U0001F4E6 " + slug
}

// Group metadata comes only from authenticated server snapshots, never message text.
type notifyGroupInfo struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Settings struct {
		Icon  string `json:"icon"`
		Color string `json:"color"`
	} `json:"settings"`
	Members []struct {
		AccountID string `json:"accountId"`
		Nickname  string `json:"nickname"`
	} `json:"members"`
}

var notifyGroups = struct {
	sync.Mutex
	owner  string
	groups map[string]notifyGroupInfo
}{groups: map[string]notifyGroupInfo{}}

func (a *App) notifyGroupEvent(payload any) {
	ev, ok := payload.(social.GroupEvent)
	if !ok {
		return
	}
	svc := currentSocialService()
	if svc == nil {
		return
	}
	me := svc.Snapshot().Me
	var d struct {
		Groups  []notifyGroupInfo `json:"groups"`
		Group   notifyGroupInfo   `json:"group"`
		GroupID string            `json:"groupId"`
		Message struct {
			ID      int64  `json:"id"`
			GroupID string `json:"groupId"`
			From    string `json:"from"`
			Kind    string `json:"kind"`
			Body    string `json:"body"`
			TS      int64  `json:"ts"`
		} `json:"message"`
	}
	if json.Unmarshal(ev.Data, &d) != nil {
		return
	}
	notifyGroups.Lock()
	if notifyGroups.owner != me {
		notifyGroups.owner = me
		notifyGroups.groups = map[string]notifyGroupInfo{}
	}
	switch ev.Type {
	case "groups_snapshot":
		notifyGroups.groups = map[string]notifyGroupInfo{}
		for _, g := range d.Groups {
			notifyGroups.groups[g.ID] = g
		}
	case "group_changed":
		notifyGroups.groups[d.Group.ID] = d.Group
	case "group_removed":
		delete(notifyGroups.groups, d.GroupID)
	}
	g, known := notifyGroups.groups[d.Message.GroupID]
	notifyGroups.Unlock()
	m := d.Message
	if ev.Type != "group_message" || !known || m.From == me || m.Kind != "text" || m.ID <= 0 || !a.notificationsAllowed() || a.isChatMuted(g.ID) || socialViewCovers(g.ID) {
		return
	}
	sender := ""
	for _, member := range g.Members {
		if member.AccountID == m.From {
			sender = social.CleanText(member.Nickname, 40)
			break
		}
	}
	body := notifyPreviewText(m.Body)
	if sender != "" {
		body = sender + ": " + body
	}
	a.pushNotify(NotifyPayload{Kind: "group", Title: social.CleanText(g.Title, 60), Body: body, AccountID: g.ID, GroupIcon: g.Settings.Icon, GroupColor: g.Settings.Color, TS: m.TS, ID: fmt.Sprintf("group-%s-%d", g.ID, m.ID)})
}
