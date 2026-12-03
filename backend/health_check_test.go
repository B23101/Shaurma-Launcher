package main

import (
	"testing"

	"shaurma-launcher-backend/internal/model"
)

func TestSuggestRAM(t *testing.T) {
	cases := []struct {
		alloc, rec int
		avail      int64
		want       int
	}{
		{13824, 0, 9226, 8192},
		{4096, 8192, 32000, 8192},
		{4096, 8192, 5000, 3584},
		{6144, 0, 1500, 2048},
		{6000, 0, 0, 5632},
	}
	for _, c := range cases {
		if got := suggestRAM(c.alloc, c.rec, c.avail); got != c.want {
			t.Errorf("suggestRAM(%d,%d,%d) = %d, want %d", c.alloc, c.rec, c.avail, got, c.want)
		}
	}
}

func TestHealthRAMItemUsesLaunchWarnings(t *testing.T) {
	base := model.LaunchWarnings{
		WarningsEnabled: true, EffectiveRAMMB: 8192, RecommendedRAMMB: 12288,
		AvailableRAMMB: 6000, TotalRAMMB: 32768,
	}
	disabled := base
	disabled.WarningsEnabled = false
	if item := healthRAMItem(disabled); item != nil {
		t.Fatalf("disabled RAM warnings produced an item: %+v", item)
	}

	for _, tc := range []struct {
		name             string
		low, recommended bool
		wantIssue        string
		wantSeverity     HealthCheckSeverity
	}{
		{"dismissed warnings", false, false, "", HealthOK},
		{"below recommendation", false, true, "recommended", HealthWarning},
		{"exceeds available", true, false, "low", HealthWarning},
		{"both warnings", true, true, "low", HealthWarning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := base
			w.ShowLowRam, w.ShowRecommended = tc.low, tc.recommended
			item := healthRAMItem(w)
			if item.RAMIssue != tc.wantIssue || item.Severity != tc.wantSeverity {
				t.Fatalf("unexpected health item: %+v", item)
			}
			if item.AllocatedMB != w.EffectiveRAMMB || item.AvailableMB != w.AvailableRAMMB ||
				item.TotalMB != w.TotalRAMMB || item.RecommendedMB != w.RecommendedRAMMB {
				t.Fatalf("health item changed the memory amounts: %+v", item)
			}
		})
	}
}

func TestLaunchMaxRAM(t *testing.T) {
	custom := &launchBuild{UseCustomRAM: true, MaxRAMMB: 6144}
	for _, tc := range []struct {
		build                  *launchBuild
		global, override, want int
	}{
		{nil, 8192, 0, 8192},
		{custom, 8192, 0, 6144},
		{custom, 8192, 10240, 10240},
		{&launchBuild{MaxRAMMB: 4096}, 8192, 0, 8192},
		{custom, 8192, 512, 2048},
	} {
		if got := launchMaxRAM(tc.build, tc.global, tc.override); got != tc.want {
			t.Errorf("launchMaxRAM(%+v, %d, %d) = %d, want %d", tc.build, tc.global, tc.override, got, tc.want)
		}
	}
}
