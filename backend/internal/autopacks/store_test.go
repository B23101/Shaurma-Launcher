package autopacks

import (
	"path/filepath"
	"testing"
)

func TestStorePersistsAndForgets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "autopacks.json")
	s := NewStore(path)
	_ = s.Update(func(f *File) error {
		f.CreatedOnce = true
		*f.Record(Release) = Record{ID: "r1", Enabled: true}
		*f.Record(Snapshot) = Record{ID: "s1", Enabled: false}
		return nil
	})

	reloaded := NewStore(path)
	if k, ok := reloaded.KindOf("s1"); !ok || k != Snapshot {
		t.Fatalf("KindOf: %v %v", k, ok)
	}
	if !reloaded.Enabled(Release) || reloaded.Enabled(Snapshot) {
		t.Fatal("Enabled")
	}
	if d := reloaded.DisabledIDs(); !d["s1"] || d["r1"] {
		t.Fatalf("DisabledIDs: %v", d)
	}
	reloaded.Forget("r1")
	if _, ok := NewStore(path).KindOf("r1"); ok {
		t.Fatal("Forget not saved")
	}
}

func TestRefreshMarks(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "a.json"))
	if !s.BeginRefresh("p") || s.BeginRefresh("p") || !s.Refreshing("p") {
		t.Fatal("begin")
	}
	s.EndRefresh("p")
	if s.Refreshing("p") {
		t.Fatal("end")
	}
}

func TestCheckDue(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "a.json"))
	if !s.CheckDue() || s.CheckDue() {
		t.Fatal("retry delay not applied")
	}
}
