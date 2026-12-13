package netstate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlineIfAnyProbeAnswers(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer good.Close()
	urls := []string{"http://127.0.0.1:1", good.URL}
	if !Online(context.Background(), urls, 2*time.Second) {
		t.Fatal("один живий сайт означає, що інтернет є (навіть із 403)")
	}
	if Online(context.Background(), []string{"http://127.0.0.1:1"}, time.Second) {
		t.Fatal("жоден не відповів — офлайн")
	}
}

func TestTrackerDebouncesOffline(t *testing.T) {
	tr := &Tracker{}
	if s, ch := tr.Update(true); !s || !ch {
		t.Fatal("перший результат має повідомити стан")
	}
	if s, ch := tr.Update(false); !s || ch {
		t.Fatal("одна невдача не має перемикати в офлайн")
	}
	if s, ch := tr.Update(false); s || !ch {
		t.Fatal("друга поспіль — офлайн")
	}
	if s, ch := tr.Update(true); !s || !ch {
		t.Fatal("відновлення має показатись одразу")
	}
}

func TestTrackerStartsOfflineImmediately(t *testing.T) {
	tr := &Tracker{}
	if s, ch := tr.Update(false); s || !ch {
		t.Fatal("на старті без мережі одразу повідомляємо офлайн")
	}
}
