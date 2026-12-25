package main

import (
	"strings"
	"testing"
)

// Кожен інструмент має назву для гравця, а зміни у світах не вмикаються загальним дозволом.
func TestAIWorldToolsPolicy(t *testing.T) {
	for _, n := range []string{"list_worlds", "view_world_map", "set_world_settings", "replace_world_blocks", "create_variant", "diagnose_server"} {
		if _, ok := aiAgentTools[n]; !ok {
			t.Fatalf("немає інструмента %s", n)
		}
		if strings.Contains(aiToolTitle(n), strings.ReplaceAll(n, "_", " ")) {
			t.Errorf("%s без назви для гравця", n)
		}
	}
	for n, tool := range aiAgentTools {
		if aiToolCat[n] == "worlds" && (!tool.write || !aiToolProtected(n)) {
			t.Errorf("%s має бути захищеним", n)
		}
	}
	if (aiAgentState{AllowWrite: true}).allows("worlds") {
		t.Error("загальний дозвіл не поширюється на світи")
	}
	if !(aiAgentState{Perms: map[string]bool{"worlds": true}}).allows("worlds") {
		t.Error("окремий дозвіл не діє")
	}
}

func TestAIWorldToolArgs(t *testing.T) {
	if _, _, err := aiWorldOwner(argMap{}); err == nil {
		t.Error("без власника")
	}
	if _, _, err := aiWorldOwner(argMap{"pack_id": "a", "server_id": "b"}); err == nil {
		t.Error("два власники")
	}
	if k, id, err := aiWorldOwner(argMap{"server_id": "b"}); err != nil || k != worldKindServer || id != "b" {
		t.Error(k, id, err)
	}
	got := aiMap(argMap{"changes": map[string]any{"a": true, "b": 2.0, "c": "x", "d": []any{}, "e": 1.5}}, "changes")
	if len(got) != 4 || got["a"] != "true" || got["b"] != "2" || got["c"] != "x" || got["e"] != "1.5" {
		t.Error(got)
	}
}
