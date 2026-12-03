package custompack

import (
	"errors"
	"fmt"
	"testing"
)

func TestKeyErrorsMatchSentinel(t *testing.T) {
	for _, err := range []error{ErrNoCurseForgeKey, keyRejected(403), fmt.Errorf("wrap: %w", keyRejected(401))} {
		if !errors.Is(err, ErrCurseForgeKey) {
			t.Fatalf("%v must match ErrCurseForgeKey", err)
		}
	}
	if errors.Is(errors.New("CurseForge API: HTTP 500"), ErrCurseForgeKey) {
		t.Fatal("other errors must not match")
	}
	if keyRejected(403).Error() != "CurseForge API відхилив запит (403) — перевірте API-ключ" {
		t.Fatal("user-visible text changed")
	}
}
