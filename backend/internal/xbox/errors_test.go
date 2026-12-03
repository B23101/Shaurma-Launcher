package xbox

import (
	"errors"
	"fmt"
	"testing"
)

func TestHTTPErrorUnauthorized(t *testing.T) {
	e401 := fmt.Errorf("додавання в друзі: %w", &HTTPError{URL: "u", Status: 401, Body: "x"})
	if !errors.Is(e401, ErrUnauthorized) {
		t.Fatal("401 must match ErrUnauthorized through wrapping")
	}
	e403 := &HTTPError{URL: "u", Status: 403, Body: "token 401 in body"}
	if errors.Is(e403, ErrUnauthorized) {
		t.Fatal("403 with 401 text must not match")
	}
	if e403.Error() != "xbox API u: HTTP 403: token 401 in body" {
		t.Fatalf("message changed: %q", e403.Error())
	}
}
