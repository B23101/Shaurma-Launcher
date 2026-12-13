package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/auth"
	"shaurma-launcher-backend/internal/model"
)

func TestWrapRefreshErr(t *testing.T) {
	rej := fmt.Errorf("refresh не вдався (400): AADSTS70000: %w", auth.ErrRefreshRejected)
	got := wrapRefreshErr("token refresh", rej)
	if !errors.Is(got, auth.ErrRefreshRejected) {
		t.Fatal("має зберігати ErrRefreshRejected")
	}
	if !strings.Contains(got.Error(), "Налаштування → Акаунти") || !strings.Contains(got.Error(), "AADSTS70000") || !strings.Contains(got.Error(), ReloginMarker) {
		t.Fatalf("немає інструкції або технічної причини: %v", got)
	}
	other := wrapRefreshErr("token refresh", errors.New("boom"))
	if other.Error() != "token refresh: boom" {
		t.Fatalf("інша помилка не має змінюватись: %v", other)
	}
}

func TestReloginMessageIsShort(t *testing.T) {
	blob := `refresh не вдався (400): {"error":"invalid_grant","error_description":"AADSTS70000: The request was denied. Trace ID: a367a3ed Correlation ID: 60fd1b74","error_codes":[70000],"error_uri":"https://login.microsoftonline.com/error?code=70000"}`
	got := wrapRefreshErr("token refresh", fmt.Errorf("%s: %w", blob, auth.ErrRefreshRejected)).Error()
	if strings.Contains(got, "Trace ID") || strings.Contains(got, "https://") || len([]rune(got)) > 260 {
		t.Fatalf("повідомлення має бути коротким, без JSON і посилань: %q", got)
	}
	if !strings.Contains(got, "invalid_grant") || !strings.Contains(got, "AADSTS70000") || !strings.Contains(got, ReloginMarker) {
		t.Fatalf("немає коду причини чи маркера: %q", got)
	}
}

func TestReloginNamesTheAccount(t *testing.T) {
	acc := model.Account{ID: "acc-123", Username: "Steve_UA"}
	got := wrapRefreshErrFor("token refresh", acc, fmt.Errorf("x: %w", auth.ErrRefreshRejected)).Error()
	if !strings.Contains(got, "«Steve_UA»") || !strings.Contains(got, "ms_relogin:acc-123") {
		t.Fatalf("немає ніка чи ID акаунта: %q", got)
	}
	bad := wrapRefreshErrFor("token refresh", model.Account{ID: "a b]c", Username: "N"}, fmt.Errorf("x: %w", auth.ErrRefreshRejected)).Error()
	if strings.Contains(bad, "a b]c") {
		t.Fatalf("небезпечний ID не має потрапляти в маркер: %q", bad)
	}
}
