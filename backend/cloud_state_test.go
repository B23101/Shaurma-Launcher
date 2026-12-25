package main

import (
	"testing"

	"shaurma-launcher-backend/internal/cloud"
)

// Перевіряє вміст копії за верхніми шляхами та перелік невідправлених змін.
func TestCloudPartsAndLocalChanges(t *testing.T) {
	link := &cloudLink{
		Selection: cloud.Selection{Included: []string{"mods", "config"}},
		Files: map[string]cloudKnown{
			"mods/a.jar": {Hash: "1", Size: 10}, "mods/b.jar": {Hash: "2", Size: 5},
			"config/x": {Hash: "3", Size: 1}, "@look.json": {Hash: "4", Size: 9},
		},
	}
	parts := cloudParts(link.Files)
	if len(parts) != 2 || parts[1] != (CloudPart{Path: "mods", Files: 2, Bytes: 15}) {
		t.Fatalf("parts: %+v", parts)
	}
	got := localChanges([]cloud.Item{
		{Path: "mods/a.jar", Hash: "1"}, {Path: "mods/c.jar", Hash: "5", Size: 7},
		{Path: "config/x", Hash: "changed", Size: 2}, {Path: "@look.json", Hash: "4"},
	}, link)
	want := []CloudLocalChange{{"config/x", "update", 2}, {"mods/b.jar", "delete", 5}, {"mods/c.jar", "add", 7}}
	if len(got) != len(want) {
		t.Fatalf("changes: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("changes[%d]: %+v", i, got[i])
		}
	}
}
