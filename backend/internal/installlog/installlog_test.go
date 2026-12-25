package installlog

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJobLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j.json")
	l := Open(path, nil)
	l.Observe(Event{Kind: KindPack, Target: "p", Title: "Pack", State: Running, Stage: "extracting"})
	l.Observe(Event{Kind: KindPack, Target: "p", State: Running, Stage: "downloading", File: "a.jar", Files: 1, FilesTotal: 5, Percent: 20})
	l.Observe(Event{Kind: KindPack, Target: "p", State: Failed, Err: "HTTP 500"})
	// Друга подія про ту саму помилку не створює новий запис.
	l.Observe(Event{Kind: KindPack, Target: "p", State: Failed, Err: "HTTP 500"})
	jobs := Open(path, nil).List()
	if len(jobs) != 1 {
		t.Fatalf("записів %d", len(jobs))
	}
	j := jobs[0]
	if j.State != Failed || j.Error != "HTTP 500" || len(j.Stages) != 2 || j.File != "a.jar" || j.EndedAt == 0 {
		t.Fatalf("%+v", j)
	}
	rep := j.Report([]string{"OS: test"}, "tail")
	for _, want := range []string{"Install report: Pack", "Error: HTTP 500", "downloading", "OS: test", "tail"} {
		if !strings.Contains(rep, want) {
			t.Errorf("у звіті немає %q", want)
		}
	}
}

func TestRunningBecomesInterruptedAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j.json")
	Open(path, nil).Observe(Event{Kind: KindPack, Target: "p", State: Running, Stage: "downloading"})
	if got := Open(path, nil).List()[0].State; got != Interrupted {
		t.Fatal(got)
	}
}

func TestUpdateReceivesPackEvents(t *testing.T) {
	l := Open(filepath.Join(t.TempDir(), "j.json"), nil)
	l.Begin(Event{Kind: KindUpdate, Target: "p", Title: "P", Retry: &Retry{VersionID: "v2"}})
	l.Observe(Event{Kind: KindPack, Target: "p", State: Running, Stage: "downloading"})
	l.Observe(Event{Kind: KindPack, Target: "p", State: Failed, Err: "x"})
	l.MarkRolledBack("p")
	j := l.List()
	if len(j) != 1 || j[0].Kind != KindUpdate || !j[0].RolledBack || j[0].Retry.VersionID != "v2" {
		t.Fatalf("%+v", j)
	}
}

func TestNothingToDoIsNotLogged(t *testing.T) {
	l := Open(filepath.Join(t.TempDir(), "j.json"), nil)
	l.Observe(Event{Kind: KindPack, Target: "p", State: Running, Stage: "manifest_fetched"})
	l.Observe(Event{Kind: KindPack, Target: "p", State: Done, Stage: "complete"})
	if n := len(l.List()); n != 0 {
		t.Fatal(n)
	}
}

func TestLimitAndClear(t *testing.T) {
	l := Open(filepath.Join(t.TempDir(), "j.json"), nil)
	for i := 0; i < maxJobs+5; i++ {
		l.Observe(Event{Kind: KindPack, Target: "p", State: Running, Stage: "downloading"})
		l.Observe(Event{Kind: KindPack, Target: "p", State: Done})
	}
	l.Observe(Event{Kind: KindPack, Target: "q", State: Running})
	if n := len(l.List()); n != maxJobs {
		t.Fatal(n)
	}
	l.Clear()
	if j := l.List(); len(j) != 1 || j[0].Target != "q" {
		t.Fatalf("%+v", j)
	}
}
