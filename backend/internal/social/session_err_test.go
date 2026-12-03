package social

import (
	"errors"
	"fmt"
	"testing"
)

// Регрес: збій сервера (401 при наявному локальному акаунті) не можна показувати як «немає акаунта».
func TestSessionErrCodes(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{
		{ErrServerRejected, "server_rejected"},
		{fmt.Errorf("wrap: %w", ErrServerRejected), "server_rejected"},
		{ErrWrongDevice, "wrong_device"},
		{ErrNotLoggedIn, "not_logged_in"},
	} {
		if got := ErrorCode(c.err); got != c.code {
			t.Errorf("%v → %q, треба %q", c.err, got, c.code)
		}
		if !errors.Is(c.err, ErrNotLoggedIn) {
			t.Errorf("%v має лишатися ErrNotLoggedIn для логіки сесії", c.err)
		}
	}
	if errors.Is(ErrNotLoggedIn, ErrServerRejected) {
		t.Error("ErrNotLoggedIn не повинен бути ErrServerRejected")
	}
}
