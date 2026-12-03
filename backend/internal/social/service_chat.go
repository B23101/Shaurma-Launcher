package social

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// ChatEvent — подія нового повідомлення для UI.
type ChatEvent struct {
	ChatID        string `json:"chatId"`
	From          string `json:"from"`
	ID            int64  `json:"id"`
	TS            int64  `json:"ts"`
	Plaintext     string `json:"plaintext,omitempty"`
	DecryptFailed bool   `json:"decryptFailed,omitempty"`
	BodyType      string `json:"bodyType,omitempty"`
	ReplyToID     int64  `json:"replyToId,omitempty"`
	Mine          bool   `json:"mine,omitempty"`
}

// ErrChatDisabled — у збірці немає ключів чату (KeyDir не задано).
var ErrChatDisabled = ErrNotSupported

// onIncomingMessage викликається з WS-горутини: розшифровує (локально) текст і віддає в UI подію.
func (s *Service) onIncomingMessage(m IncomingMessage) {
	ev := ChatEvent{ChatID: m.ChatID, From: m.From, ID: m.ID, TS: m.TS, BodyType: m.BodyType, ReplyToID: m.ReplyToID}
	s.mu.Lock()
	me := s.meLocked()
	s.mu.Unlock()
	mine := me != "" && m.From == me
	peer := m.From
	if mine {
		peer = OtherPartyInChat(m.ChatID, me)
		ev.Mine = true
	}
	if m.BodyType == "text" && s.crypto != nil {
		if peer == "" {
			ev.DecryptFailed = true
		} else if pt, err := s.crypto.DecryptFrom(peer, m.Ciphertext, m.Nonce); err == nil {
			ev.Plaintext = pt
		} else {
			ev.DecryptFailed = true
		}
	}
	if m.BodyType == "text" && m.From != "" && !mine {
		s.mu.Lock()
		if s.st.Unread == nil {
			s.st.Unread = map[string]int{}
		}
		s.st.Unread[m.From]++
		snap := copyUnread(s.st.Unread)
		s.mu.Unlock()
		s.d.Emit("chat:message", ev)
		s.d.Emit("friends:unread", snap)
		return
	}
	s.d.Emit("chat:message", ev)
}

const sendStateTTL = 30 * time.Minute

type SendState struct {
	Status string `json:"status"`
	ChatID string `json:"chatId,omitempty"`
	ID     int64  `json:"id,omitempty"`
	TS     int64  `json:"ts,omitempty"`
	Code   string `json:"code,omitempty"`
	at     time.Time
}

func (s *Service) setSendState(cid string, st SendState) {
	st.at = time.Now()
	s.sendMu.Lock()
	if s.sends == nil {
		s.sends = map[string]SendState{}
	}
	s.sends[cid] = st
	for k, v := range s.sends {
		if time.Since(v.at) > sendStateTTL {
			delete(s.sends, k)
		}
	}
	s.sendMu.Unlock()
}

// ChatSendState — актуальний стан відправленого повідомлення за clientMessageId.
func (s *Service) ChatSendState(cid string) SendState {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if st, ok := s.sends[cid]; ok {
		return st
	}
	return SendState{Status: "unknown"}
}

func (s *Service) onMessageAck(a MessageAck) {
	s.setSendState(a.ClientMessageID, SendState{Status: "acked", ChatID: a.ChatID, ID: a.ID, TS: a.TS})
	s.d.Emit("chat:ack", a)
}

func (s *Service) onMessageFailed(cid, code string) {
	s.setSendState(cid, SendState{Status: "failed", Code: code})
	s.d.Emit("chat:failed", map[string]string{"clientMessageId": cid, "code": code})
}

func (s *Service) SendChatMessage(peerID, text string) (string, error) {
	return s.SendChatMessageWithID(peerID, text, "")
}

// SendChatMessageReply — як SendChatMessage, але з відповіддю на повідомлення (replyToID > 0; 0 = звичайне).
func (s *Service) SendChatMessageReply(peerID, text string, replyToID int64) (string, error) {
	return s.sendChatMessageInner(peerID, text, "", replyToID)
}

// SendChatMessageWithID — як SendChatMessage, але з наперед заданим clientMessageId.
func (s *Service) SendChatMessageWithID(peerID, text, clientMsgID string) (string, error) {
	return s.sendChatMessageInner(peerID, text, clientMsgID, 0)
}

func (s *Service) sendChatMessageInner(peerID, text, clientMsgID string, replyToID int64) (string, error) {
	if !s.Running() {
		return "", ErrNotLoggedIn
	}
	if s.crypto == nil {
		return "", ErrChatDisabled
	}
	if replyToID < 0 {
		return "", ErrBadInput
	}
	s.mu.Lock()
	me, pc := s.meLocked(), s.pc
	s.mu.Unlock()
	if me == "" {
		return "", ErrNotLoggedIn
	}
	if pc == nil {
		return "", ErrNotConnected
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return "", err
	}
	if err := s.limiter.allowMessage(chatID, text); err != nil {
		return "", err
	}
	ct, nonce, err := s.crypto.EncryptFor(peerID, text)
	if err != nil {
		return "", err
	}
	if clientMsgID == "" {
		clientMsgID = randomClientMsgID()
	} else if len(clientMsgID) > 64 || CleanText(clientMsgID, 64) != clientMsgID {
		return "", ErrBadInput
	}
	s.setSendState(clientMsgID, SendState{Status: "pending", ChatID: chatID})
	if err := pc.SendChatMessageReply(chatID, ct, nonce, clientMsgID, replyToID); err != nil {
		s.setSendState(clientMsgID, SendState{Status: "failed", Code: "local_queue"})
		return "", err
	}
	return clientMsgID, nil
}

// SendTyping — індикатор друку (дружній до бюджету: VPS дроселює сам).
func (s *Service) SendTyping(peerID string) error {
	s.mu.Lock()
	me, pc := s.meLocked(), s.pc
	s.mu.Unlock()
	if pc == nil || me == "" {
		return ErrNotConnected
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return err
	}
	if !s.limiter.allowTyping(chatID) {
		return nil
	}
	return pc.SendTyping(chatID)
}

// SendServerInvite — запрошення «Зайти на сервер» (адреса вже від P2P-модуля).
func (s *Service) SendServerInvite(peerID, serverAddr, packID, packName string, ttlMs int64) error {
	if !s.Running() {
		return ErrNotLoggedIn
	}
	s.mu.Lock()
	me, pc := s.meLocked(), s.pc
	s.mu.Unlock()
	if pc == nil || me == "" {
		return ErrNotConnected
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return err
	}
	return pc.SendServerInvite(chatID, serverAddr, packID, packName, ttlMs)
}

// MarkRead — позначити прочитаним до id (у межах бюджету: рідкісна подія).
func (s *Service) MarkRead(peerID string, upToMessageID int64) error {
	s.mu.Lock()
	me, pc := s.meLocked(), s.pc
	s.mu.Unlock()
	if pc == nil || me == "" {
		return ErrNotConnected
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return err
	}
	if err := pc.SendMarkRead(chatID, upToMessageID); err != nil {
		return err
	}
	s.mu.Lock()
	_, had := s.st.Unread[peerID]
	delete(s.st.Unread, peerID)
	snap := copyUnread(s.st.Unread)
	s.mu.Unlock()
	if had {
		s.d.Emit("friends:unread", snap)
	}
	return nil
}

// ChatHistory читає сторінку історії й розшифровує її локально.
func (s *Service) ChatHistory(peerID string, before int64, limit int) (ChatPage, error) {
	return s.chatHistory(peerID, before, 0, limit)
}

// ChatHistoryAfter — сторінка новіших за after (unix ms) повідомлень, за зростанням.
func (s *Service) ChatHistoryAfter(peerID string, after int64, limit int) (ChatPage, error) {
	if after <= 0 {
		return ChatPage{}, ErrBadInput
	}
	return s.chatHistory(peerID, 0, after, limit)
}

func (s *Service) chatHistory(peerID string, before, after int64, limit int) (ChatPage, error) {
	if !s.Running() {
		return ChatPage{}, ErrNotLoggedIn
	}
	s.mu.Lock()
	me := s.meLocked()
	s.mu.Unlock()
	if me == "" {
		return ChatPage{}, ErrNotLoggedIn
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return ChatPage{}, err
	}
	s.mu.Lock()
	pc := s.pc
	s.mu.Unlock()
	var page ChatPage
	if pc != nil {
		page, err = pc.RequestHistory(chatID, before, after, limit)
	} else {
		err = ErrNotConnected
	}
	if err != nil {
		if after > 0 {
			return ChatPage{}, err
		}
		page, err = s.client.ChatHistory(chatID, before, limit)
		if err != nil {
			return ChatPage{}, err
		}
	}
	s.decryptMessages(me, peerID, page.Messages)
	s.decryptMessages(me, peerID, page.Pinned)
	if page.Pinned == nil {
		page.Pinned = []ChatMessage{}
	}
	return page, nil
}

// decryptMessages розшифровує повідомлення діалогу me↔peer на місці.
func (s *Service) decryptMessages(me, peerID string, msgs []ChatMessage) {
	if s.crypto == nil {
		return
	}
	for i := range msgs {
		m := &msgs[i]
		if m.BodyType != "text" {
			continue
		}
		other := m.From
		if other == me {
			other = peerID
		}
		if !ValidAccountID(other) {
			m.DecryptFailed = true
			continue
		}
		pt, derr := s.crypto.DecryptFrom(other, m.Ciphertext, m.Nonce)
		if derr != nil {
			m.DecryptFailed = true
			continue
		}
		m.Plaintext = pt
	}
}

// DeleteChatMessage видаляє своє повідомлення в обох (і з серверу).
func (s *Service) DeleteChatMessage(peerID string, messageID int64) error {
	chatID, pc, err := s.chatOpTarget(peerID)
	if err != nil {
		return err
	}
	return pc.RequestOp("delete_message", chatID, messageID, nil)
}

// EditChatMessage змінює текст свого повідомлення в обох.
func (s *Service) EditChatMessage(peerID string, messageID int64, text string) error {
	if s.crypto == nil {
		return ErrChatDisabled
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return ErrBadInput
	}
	chatID, pc, err := s.chatOpTarget(peerID)
	if err != nil {
		return err
	}
	ct, nonce, err := s.crypto.EncryptFor(peerID, text)
	if err != nil {
		return err
	}
	return pc.RequestOp("edit_message", chatID, messageID, map[string]any{"ciphertext": ct, "nonce": nonce})
}

// PinChatMessage закріплює (pin=true) або відкріплює повідомлення — для обох учасників.
func (s *Service) PinChatMessage(peerID string, messageID int64, pin bool) error {
	chatID, pc, err := s.chatOpTarget(peerID)
	if err != nil {
		return err
	}
	return pc.RequestOp("pin_message", chatID, messageID, map[string]any{"pin": pin})
}

// ReactChatMessage ставить/прибирає реакцію на повідомлення (один емодзі на акаунт).
func (s *Service) ReactChatMessage(peerID string, messageID int64, emoji string) error {
	chatID, pc, err := s.chatOpTarget(peerID)
	if err != nil {
		return err
	}
	if messageID <= 0 || len([]rune(emoji)) > 16 {
		return ErrBadInput
	}
	return pc.RequestOp("react_message", chatID, messageID, map[string]any{"emoji": CleanText(emoji, 64)})
}

func (s *Service) chatOpTarget(peerID string) (string, *PresenceClient, error) {
	if !s.Running() {
		return "", nil, ErrNotLoggedIn
	}
	s.mu.Lock()
	me, pc := s.meLocked(), s.pc
	s.mu.Unlock()
	if me == "" {
		return "", nil, ErrNotLoggedIn
	}
	if pc == nil {
		return "", nil, ErrNotConnected
	}
	chatID, err := ConversationID(me, peerID)
	if err != nil {
		return "", nil, err
	}
	return chatID, pc, nil
}

// onMessageDeleted — повідомлення видалено «для всіх»: UI прибирає його зі стрічки.
func (s *Service) onMessageDeleted(e DeletedEvent) {
	s.d.Emit("chat:deleted", e)
}

// onMessageEdited розшифровує нову версію тексту й віддає її в UI (подія chat:edited).
func (s *Service) onMessageEdited(e EditedEvent) {
	s.mu.Lock()
	me := s.meLocked()
	s.mu.Unlock()
	peer := OtherPartyInChat(e.ChatID, me)
	switch {
	case s.crypto == nil || !ValidAccountID(peer):
		e.DecryptFailed = true
	default:
		if pt, err := s.crypto.DecryptFrom(peer, e.Ciphertext, e.Nonce); err == nil {
			e.Plaintext = pt
		} else {
			e.DecryptFailed = true
		}
	}
	s.d.Emit("chat:edited", e)
}

// onPinsUpdated розшифровує закріплені й віддає в UI повний актуальний список.
func (s *Service) onPinsUpdated(e PinsEvent) {
	s.mu.Lock()
	me := s.meLocked()
	s.mu.Unlock()
	if peer := OtherPartyInChat(e.ChatID, me); peer != "" {
		s.decryptMessages(me, peer, e.Pinned)
	}
	if e.Pinned == nil {
		e.Pinned = []ChatMessage{}
	}
	s.d.Emit("chat:pins", e)
}

func (s *Service) onReactionsUpdated(e ReactionsEvent) {
	if e.Reactions == nil {
		e.Reactions = []Reaction{}
	}
	s.d.Emit("chat:reactions", e)
}

// ErrNotConnected — WS-з'єднання не активне.
var ErrNotConnected = errNotConnected{}

type errNotConnected struct{}

func (errNotConnected) Error() string { return "social:not_connected" }

// randomClientMsgID — ідемпотентний id повідомлення (ретрай не дублює запис).
func randomClientMsgID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

// GroupEvent — жива подія групи для UI: тип кадру й його JSON як є (UI екранує текст при показі).
type GroupEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func (s *Service) groupClient() (*PresenceClient, error) {
	if !s.Running() {
		return nil, ErrNotLoggedIn
	}
	s.mu.Lock()
	pc := s.pc
	s.mu.Unlock()
	if pc == nil {
		return nil, ErrNotConnected
	}
	return pc, nil
}

// GroupOp виконує операцію над групами і повертає JSON відповіді.
func (s *Service) GroupOp(op string, fields map[string]any) (json.RawMessage, error) {
	pc, err := s.groupClient()
	if err != nil {
		return nil, err
	}
	return pc.GroupOp(op, fields)
}

// GroupTyping — «друкує…» у групі (з тим самим обмеженням частоти, що й у приватних чатах).
func (s *Service) GroupTyping(groupID string) error {
	pc, err := s.groupClient()
	if err != nil {
		return err
	}
	if !s.limiter.allowTyping(groupID) {
		return nil
	}
	return pc.SendGroupTyping(groupID)
}

// GroupShareCard / GroupShareDeny — відповідь відправника збірки на заявку учасника групи.
func (s *Service) GroupShareCard(claimID, card string) error {
	pc, err := s.groupClient()
	if err != nil {
		return err
	}
	return pc.SendGroupShareCard(claimID, card)
}

func (s *Service) GroupShareDeny(claimID, reason string) error {
	pc, err := s.groupClient()
	if err != nil {
		return err
	}
	return pc.SendGroupShareDeny(claimID, reason)
}

// SetWhoCanAddToGroup зберігає налаштування «хто може додавати мене в групи».
func (s *Service) SetWhoCanAddToGroup(v string) error {
	if !s.Running() {
		return ErrNotLoggedIn
	}
	return s.client.SetWhoCanAddToGroup(v)
}
