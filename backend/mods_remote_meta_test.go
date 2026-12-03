package main

import (
	"testing"

	"shaurma-launcher-backend/internal/model"
)

func TestApplyRemoteMetaFillsOnlyGaps(t *testing.T) {
	m := model.ModEntry{FileName: "kotlinforforge-4.12.0-all.jar", Name: "kotlinforforge-4.12.0-all", Version: "unknown"}
	applyRemoteMeta(&m, "Kotlin for Forge", "thedarkcolour", "4.12.0")
	if m.Name != "Kotlin for Forge" || m.Author != "thedarkcolour" || m.Version != "4.12.0" {
		t.Fatalf("прогалини не заповнено: %+v", m)
	}
	full := model.ModEntry{FileName: "a.jar", Name: "A", Author: "me", Version: "1.0"}
	applyRemoteMeta(&full, "Other", "them", "2.0")
	if full.Name != "A" || full.Author != "me" || full.Version != "1.0" {
		t.Fatalf("дані з jar перезаписано: %+v", full)
	}
	ph := model.ModEntry{FileName: "p.jar", Name: "P", Version: "${file.jarVersion}"}
	applyRemoteMeta(&ph, "", "", "unknown")
	if ph.Version != "${file.jarVersion}" {
		t.Fatalf("слабку версію підставлено замість слабкої: %+v", ph)
	}
	if !modNameWeak(&model.ModEntry{FileName: "x-1.jar.disabled", Name: "x-1"}) {
		t.Fatal("назва з імені вимкненого файлу має вважатись непрочитаною")
	}
}

func TestModCacheFileKeyIgnoresDisabled(t *testing.T) {
	if modCacheFileKey("lradd-1.20.1-0.3.0.jar.disabled") != modCacheFileKey("lradd-1.20.1-0.3.0.jar") {
		t.Fatal("вимкнений мод має знаходити свій запис у кеші")
	}
}
