package social

import (
	"net/http"
	"strings"
	"testing"
)

func TestConversationIDCanonical(t *testing.T) {
	a, b := "aaaa1111", "bbbb2222"
	ab, err := ConversationID(a, b)
	if err != nil {
		t.Fatal(err)
	}
	ba, _ := ConversationID(b, a)
	if ab != ba || ab != a+"_"+b {
		t.Fatalf("неканонічний chatId: %q vs %q", ab, ba)
	}
	for _, c := range [][2]string{{a, a}, {"", b}, {"zzz", b}, {a, "x"}} {
		if _, err := ConversationID(c[0], c[1]); err == nil {
			t.Fatalf("прийнято некоректну пару %v", c)
		}
	}
}

func TestOtherPartyInChat(t *testing.T) {
	a, b := "aaaa1111", "bbbb2222"
	chat := a + "_" + b
	if got := OtherPartyInChat(chat, a); got != b {
		t.Fatalf("для A отримали %q", got)
	}
	if got := OtherPartyInChat(chat, b); got != a {
		t.Fatalf("для B отримали %q", got)
	}
	if got := OtherPartyInChat(chat, "cccc3333"); got != "" {
		t.Fatalf("сторонній отримав %q", got)
	}
	if got := OtherPartyInChat("сміття", a); got != "" {
		t.Fatalf("сміття отримало %q", got)
	}
}

func TestChatHistoryParsing(t *testing.T) {
	body := `{"hasMore":true,"messages":[
		{"id":2,"fromAccountId":"aaaa1111","bodyType":"text","ciphertext":"Y2lwaGVy","nonce":"bm9uY2U=","createdAt":20},
		{"id":1,"fromAccountId":"bbbb2222","bodyType":"server_invite","ciphertext":"","nonce":"","createdAt":10,
		 "invite":{"id":"inv-1","serverAddr":"host.example:25565","packId":"p1","packName":"Моя збірка","expiresAt":99,"revoked":false,"active":true}},
		{"id":3,"fromAccountId":"bad","bodyType":"text","ciphertext":"x","nonce":"y","createdAt":30}
	]}`
	c := NewClient(func(method, path string, b []byte) (*http.Response, error) {
		if method != http.MethodGet || !strings.HasPrefix(path, "/friends/chat/") {
			t.Fatalf("неочікуваний запит %s %s", method, path)
		}
		return stubResponse(200, body), nil
	})
	page, err := c.ChatHistory("aaaa1111_bbbb2222", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !page.HasMore {
		t.Fatal("hasMore не розібрано")
	}
	if len(page.Messages) != 2 {
		t.Fatalf("повідомлень %d, очікували 2", len(page.Messages))
	}
	inv := page.Messages[1]
	if inv.BodyType != "server_invite" || inv.Invite == nil || !inv.Invite.Active {
		t.Fatalf("invite не розібрано: %+v", inv)
	}
	if inv.Invite.ServerAddr != "host.example:25565" || inv.Invite.PackName != "Моя збірка" {
		t.Fatalf("поля invite: %+v", inv.Invite)
	}
}
