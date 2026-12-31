package social

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

const (
	meID   = "aaaa1111"
	peerID = "bbbb2222"
)

func TestTextLimits(t *testing.T) {
	if _, _, err := PackText(peerID, "   "); !errors.Is(err, ErrBadInput) {
		t.Fatalf("порожнє: %v", err)
	}
	if _, _, err := PackText("не-id!", "x"); !errors.Is(err, ErrBadInput) {
		t.Fatalf("поганий id: %v", err)
	}
	if _, _, err := PackText(peerID, strings.Repeat("я", MaxTextBytes)); err == nil {
		t.Fatal("надто довге мало б відхилитись")
	}
	big := strings.Repeat("a", MaxTextBytes)
	body, n, err := PackText(peerID, big)
	if err != nil || len(body) > maxBodyLen {
		t.Fatalf("максимум має влізати в ліміт сервера: %v len=%d", err, len(body))
	}
	if got, err := ReadText(body, n); err != nil || got != big {
		t.Fatalf("roundtrip: %v", err)
	}
	if _, err := ReadText("!!!не-base64", textFormat); !errors.Is(err, ErrUnreadableText) {
		t.Fatalf("сміття: %v", err)
	}
}

// Повідомлення, написане на іншому своєму ПК, потрапляє в діалог із другом і не рахується непрочитаним.
func TestSelfEchoIsRoutedToCorrectPeer(t *testing.T) {
	var events []ChatEvent
	var mu sync.Mutex
	svc := NewService(Deps{
		Token: func() (string, error) { return "", ErrNotLoggedIn },
		Emit: func(ev string, p any) {
			if ce, ok := p.(ChatEvent); ok && ev == "chat:message" {
				mu.Lock()
				events = append(events, ce)
				mu.Unlock()
			}
		},
	})
	svc.mu.Lock()
	svc.st.Me = meID
	svc.mu.Unlock()
	body, n, err := PackText(peerID, "написав із ноутбука")
	if err != nil {
		t.Fatal(err)
	}
	chat := meID + "_" + peerID
	svc.onIncomingMessage(IncomingMessage{ChatID: chat, From: meID, BodyType: "text", Body: body, Format: n, TS: 1, ID: 7})
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 || !events[0].Mine || events[0].Plaintext != "написав із ноутбука" || events[0].Unreadable {
		t.Fatalf("%+v", events)
	}
	if svc.st.Unread[peerID] != 0 || svc.st.Unread[meID] != 0 {
		t.Fatalf("власне повідомлення не має збільшувати непрочитане: %v", svc.st.Unread)
	}
}
