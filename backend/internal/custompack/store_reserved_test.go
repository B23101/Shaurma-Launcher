package custompack

import "testing"

func TestUniqueIDSkipsReservedIDs(t *testing.T) {
	s := NewStore(t.TempDir())
	s.SetReservedIDs(func() []string { return []string{"Mafia", "Mafia-2"} })
	if id := s.UniqueID("Mafia"); id != "Mafia-3" {
		t.Fatalf("UniqueID = %q", id)
	}
	if id, _ := s.UniqueIDAndName("Mafia"); id != "Mafia-3" {
		t.Fatalf("UniqueIDAndName = %q", id)
	}
}
