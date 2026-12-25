package main

import (
	"testing"

	"shaurma-launcher-backend/internal/cloud"
)

// Невибране при повторному відправленні лишається в хмарі, вибране й видалене — зникає.
func TestCloudNotSentKeepsUnselected(t *testing.T) {
	prev := &cloud.Snapshot{Files: []cloud.File{{Path: "mods/a.jar"}, {Path: "config/a.toml"}, {Path: "config/old.toml"}, {Path: "@look.json"}, {Path: "@settings.json"}}}
	link := &cloudLink{Selection: cloud.Selection{Included: []string{"config"}}, Look: true}
	carry := notSent(prev, link, []cloud.Item{{Path: "config/a.toml"}, {Path: "@look.json"}})
	got := map[string]bool{}
	for _, f := range carry {
		got[f.Path] = true
	}
	if len(got) != 2 || !got["mods/a.jar"] || !got["@settings.json"] {
		t.Fatalf("перенесено не те: %v", got)
	}
	sel := withCarried(link.Selection, carry)
	if !sel.Has("mods/a.jar") || !sel.Has("config/a.toml") {
		t.Fatalf("вибір копії не бачить перенесеного: %+v", sel)
	}
	only := &cloudLink{Look: true, Settings: true}
	if n := len(notSent(prev, only, []cloud.Item{{Path: "@look.json"}, {Path: "@settings.json"}})); n != 3 {
		t.Fatalf("лише вигляд не має прибирати файли, перенесено %d", n)
	}
}

// Копія без відмінностей приймається, інакше «є новіша версія» висіла б вічно.
func TestCloudAcceptSnapshot(t *testing.T) {
	link := &cloudLink{Base: "old", Update: &cloudUpdate{}, Files: map[string]cloudKnown{"config/a": {Hash: "1"}, "config/gone": {Hash: "2"}, "mods/mine": {Hash: "3"}}}
	acceptSnapshot(link, &cloud.Snapshot{ID: "new", Selection: cloud.Selection{Included: []string{"config"}}, Files: []cloud.File{{Path: "config/a", Hash: "9"}}})
	if link.Base != "new" || link.Update != nil || link.Files["config/a"].Hash != "9" || len(link.Files) != 2 || link.Files["mods/mine"].Hash != "3" {
		t.Fatalf("база не та: %+v", link)
	}
}
