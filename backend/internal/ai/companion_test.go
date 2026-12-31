package ai

import (
	"strings"
	"testing"
)

func TestParseCompanion(t *testing.T) {
	packs := []string{"Create", "Небо"}
	r, err := parseCompanion("```json\n{\"say\":\" Ходімо! \",\"pack\":\"небо\"}\n```", packs)
	if err != nil || r.Say != "Ходімо!" || r.Pack != "Небо" {
		t.Fatalf("%+v %v", r, err)
	}
	// Вигаданої збірки персонаж не радить, а довгу промову вкорочує.
	r, err = parseCompanion(`{"say":"`+strings.Repeat("а", 900)+`","pack":"Вигадана"}`, packs)
	if err != nil || r.Pack != "" || len([]rune(r.Say)) != companionSay {
		t.Fatalf("%q %v", r.Pack, err)
	}
	for _, bad := range []string{"", "привіт", `{"say":"  "}`} {
		if _, err := parseCompanion(bad, packs); err == nil {
			t.Fatalf("прийнято %q", bad)
		}
	}
}
